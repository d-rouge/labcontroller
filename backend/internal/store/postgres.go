// Package store provides the PostgreSQL persistence adapter.
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("record not found")
var ErrAccountExists = errors.New("local account already exists")

type Store struct{ pool *pgxpool.Pool }
type PasswordHash struct {
	Version   int
	Salt, Key []byte
}

// Role decides what an account may do. The zero value grants nothing.
type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

type Account struct {
	ID, Username string
	Role         Role
	Active       bool
	Password     PasswordHash
}
type Session struct {
	Digest                           []byte
	AccountID, Scope                 string
	IdleExpiresAt, AbsoluteExpiresAt time.Time
}

// Connect opens a bounded pool. Production connections must verify the server identity.
func Connect(ctx context.Context, uri string, secure bool) (*Store, error) {
	u, err := url.Parse(uri)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" || u.User == nil || u.User.Username() == "" || strings.TrimPrefix(u.Path, "/") == "" {
		return nil, errors.New("invalid PostgreSQL connection configuration")
	}
	if secure && u.Query().Get("sslmode") != "verify-full" {
		return nil, errors.New("production PostgreSQL requires sslmode=verify-full")
	}
	cfg, err := pgxpool.ParseConfig(uri)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL connection configuration")
	}
	cfg.MaxConns = 8
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 30 * time.Second
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("initialize PostgreSQL pool")
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, errors.New("PostgreSQL unavailable")
	}
	return &Store{pool: pool}, nil
}
func (s *Store) Close() { s.pool.Close() }

// SameTarget ensures startup migrations use the same configured endpoint,
// database and effective schema as the runtime connection.
func (s *Store) SameTarget(ctx context.Context, other *Store) error {
	a, b := s.pool.Config().ConnConfig, other.pool.Config().ConnConfig
	if a.Host != b.Host || a.Port != b.Port {
		return errors.New("migration and runtime PostgreSQL endpoints differ")
	}
	var database, schema, otherDatabase, otherSchema string
	if err := s.pool.QueryRow(ctx, `SELECT current_database(), current_schema()`).Scan(&database, &schema); err != nil {
		return errors.New("cannot determine runtime PostgreSQL schema")
	}
	if err := other.pool.QueryRow(ctx, `SELECT current_database(), current_schema()`).Scan(&otherDatabase, &otherSchema); err != nil {
		return errors.New("cannot determine migration PostgreSQL schema")
	}
	if database != otherDatabase || schema != otherSchema {
		return errors.New("migration and runtime PostgreSQL databases or schemas differ")
	}
	return nil
}

func NewAccountID() (string, error) { return newID() }

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

const accountColumns = `id,username,role,active`

func scanAccount(row pgx.Row) (Account, error) {
	var a Account
	err := row.Scan(&a.ID, &a.Username, &a.Role, &a.Active)
	return a, classify(err)
}

// CreateAccount stores an active account and returns it without the password hash.
func (s *Store) CreateAccount(ctx context.Context, username string, role Role, p PasswordHash) (Account, error) {
	id, err := newID()
	if err != nil {
		return Account{}, fmt.Errorf("generate account ID: %w", err)
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO lab_accounts(id,username,role,password_version,password_salt,password_hash) VALUES ($1,$2,$3,$4,$5,$6)`, id, username, role, p.Version, p.Salt, p.Key)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" && pgerr.ConstraintName == "lab_accounts_username_key" {
		return Account{}, ErrAccountExists
	}
	if err != nil {
		return Account{}, err
	}
	return Account{ID: id, Username: username, Role: role, Active: true}, nil
}

// AccountByUsername is the only account query that reads the password hash.
func (s *Store) AccountByUsername(ctx context.Context, username string) (Account, error) {
	var a Account
	err := s.pool.QueryRow(ctx, `SELECT `+accountColumns+`,password_version,password_salt,password_hash FROM lab_accounts WHERE username=$1`, username).Scan(&a.ID, &a.Username, &a.Role, &a.Active, &a.Password.Version, &a.Password.Salt, &a.Password.Key)
	return a, classify(err)
}
func (s *Store) AccountByID(ctx context.Context, id string) (Account, error) {
	return scanAccount(s.pool.QueryRow(ctx, `SELECT `+accountColumns+` FROM lab_accounts WHERE id=$1`, id))
}

// ListAccounts returns up to limit accounts that follow the account named by after, or the first ones when it is empty.
func (s *Store) ListAccounts(ctx context.Context, after string, limit int) ([]Account, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+accountColumns+` FROM lab_accounts
		WHERE $1='' OR username > (SELECT username FROM lab_accounts WHERE id=$1)
		ORDER BY username LIMIT $2`, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Account, error) { return scanAccount(row) })
}

// SetAccountActive suspends or reactivates an account. Suspending removes its sessions.
func (s *Store) SetAccountActive(ctx context.Context, id string, active bool) (Account, error) {
	return s.changeAccount(ctx, !active, `UPDATE lab_accounts SET active=$2 WHERE id=$1 RETURNING `+accountColumns, id, active)
}

// SetAccountRole changes the role and removes the sessions of the account.
func (s *Store) SetAccountRole(ctx context.Context, username string, role Role) error {
	_, err := s.changeAccount(ctx, true, `UPDATE lab_accounts SET role=$2 WHERE username=$1 RETURNING `+accountColumns, username, role)
	return err
}

// changeAccount deletes the sessions in a statement of its own. The update waits for logins that hold the
// account row, and only a later statement sees the sessions they committed meanwhile.
func (s *Store) changeAccount(ctx context.Context, revoke bool, update string, args ...any) (Account, error) {
	var account Account
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if account, err = scanAccount(tx.QueryRow(ctx, update, args...)); err != nil || !revoke {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM lab_sessions WHERE account_id=$1`, account.ID)
		return err
	})
	return account, err
}

// RotateActiveSession is RotateSession for a stored account. It returns ErrNotFound unless the account is active,
// and holds the account row so that a concurrent suspension also removes the new session.
func (s *Store) RotateActiveSession(ctx context.Context, previous []byte, session Session) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM lab_accounts WHERE id=$1 AND active FOR SHARE`, session.AccountID).Scan(&id); err != nil {
			return classify(err)
		}
		return rotateSession(ctx, tx, previous, session)
	})
}

// RotateSession does not check the account, for identities that are not stored.
func (s *Store) RotateSession(ctx context.Context, previous []byte, session Session) error {
	return rotateSession(ctx, s.pool, previous, session)
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func rotateSession(ctx context.Context, db execer, previous []byte, session Session) error {
	// UPDATE or INSERT is one statement; the previous bearer disappears atomically.
	_, err := db.Exec(ctx, `WITH replaced AS (UPDATE lab_sessions SET digest=$2, account_id=$3, scope=$4, idle_expires_at=$5, absolute_expires_at=$6 WHERE digest=$1 RETURNING digest) INSERT INTO lab_sessions(digest,account_id,scope,idle_expires_at,absolute_expires_at) SELECT $2,$3,$4,$5,$6 WHERE NOT EXISTS (SELECT 1 FROM replaced)`, previous, session.Digest, session.AccountID, session.Scope, session.IdleExpiresAt, session.AbsoluteExpiresAt)
	return err
}
func (s *Store) TouchSession(ctx context.Context, digest []byte, idle time.Duration) (Session, error) {
	var row Session
	err := s.pool.QueryRow(ctx, `UPDATE lab_sessions SET idle_expires_at=LEAST(absolute_expires_at, statement_timestamp() + $2 * interval '1 millisecond') WHERE digest=$1 AND idle_expires_at > statement_timestamp() AND absolute_expires_at > statement_timestamp() RETURNING digest,account_id,scope,idle_expires_at,absolute_expires_at`, digest, idle.Milliseconds()).Scan(&row.Digest, &row.AccountID, &row.Scope, &row.IdleExpiresAt, &row.AbsoluteExpiresAt)
	return row, classify(err)
}
func (s *Store) DeleteSession(ctx context.Context, digest []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM lab_sessions WHERE digest=$1`, digest)
	return err
}

// CleanupExpired deletes at most limit expired rows; expiration is also enforced on every read.
func (s *Store) CleanupExpired(ctx context.Context, limit int) (int64, error) {
	if limit < 1 || limit > 1000 {
		return 0, errors.New("invalid cleanup limit")
	}
	result, err := s.pool.Exec(ctx, `DELETE FROM lab_sessions WHERE digest IN (SELECT digest FROM lab_sessions WHERE idle_expires_at <= statement_timestamp() OR absolute_expires_at <= statement_timestamp() LIMIT $1)`, limit)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}
func classify(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
