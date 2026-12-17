// Package store provides the PostgreSQL authentication persistence adapter.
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

var ErrNotFound = errors.New("authentication record not found")
var ErrAccountExists = errors.New("local account already exists")

type Store struct{ pool *pgxpool.Pool }
type PasswordHash struct {
	Version   int
	Salt, Key []byte
}
type Account struct {
	ID, Username string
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

// Migrate applies version 1 atomically. Call with a dedicated migration role.
func (s *Store) Migrate(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(735112037)`); err != nil {
		return fmt.Errorf("lock migration: %w", err)
	}
	if _, err = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS lab_schema_migrations (version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("create migration table: %w", err)
	}
	var version int
	if err = tx.QueryRow(ctx, `SELECT COALESCE(max(version),0) FROM lab_schema_migrations`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version > 1 {
		return errors.New("database schema is newer than this application")
	}
	if version == 0 {
		_, err = tx.Exec(ctx, `CREATE TABLE lab_accounts (id text PRIMARY KEY, username text NOT NULL UNIQUE, password_version integer NOT NULL, password_salt bytea NOT NULL, password_hash bytea NOT NULL);
CREATE TABLE lab_sessions (digest bytea PRIMARY KEY, account_id text NOT NULL, scope text NOT NULL, idle_expires_at timestamptz NOT NULL, absolute_expires_at timestamptz NOT NULL);
CREATE INDEX lab_sessions_expiry ON lab_sessions (idle_expires_at);
INSERT INTO lab_schema_migrations(version) VALUES (1)`)
		if err != nil {
			return fmt.Errorf("apply authentication migration: %w", err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migration: %w", err)
	}
	return nil
}
func (s *Store) CheckSchema(ctx context.Context) error {
	var version int
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(max(version),0) FROM lab_schema_migrations`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version != 1 {
		return errors.New("unsupported authentication schema version")
	}
	var complete bool
	err := s.pool.QueryRow(ctx, `SELECT
		to_regclass('lab_accounts') IS NOT NULL AND
		to_regclass('lab_sessions') IS NOT NULL AND
		to_regclass('lab_sessions_expiry') IS NOT NULL`).Scan(&complete)
	if err != nil {
		return fmt.Errorf("check authentication tables: %w", err)
	}
	if !complete {
		return errors.New("authentication schema is incomplete")
	}
	return nil
}
func NewAccountID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
func (s *Store) CreateAccount(ctx context.Context, username string, p PasswordHash) error {
	id, err := NewAccountID()
	if err != nil {
		return fmt.Errorf("generate account ID: %w", err)
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO lab_accounts(id,username,password_version,password_salt,password_hash) VALUES ($1,$2,$3,$4,$5)`, id, username, p.Version, p.Salt, p.Key)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" && pgerr.ConstraintName == "lab_accounts_username_key" {
		return ErrAccountExists
	}
	return err
}
func (s *Store) AccountByUsername(ctx context.Context, username string) (Account, error) {
	var a Account
	err := s.pool.QueryRow(ctx, `SELECT id,username,password_version,password_salt,password_hash FROM lab_accounts WHERE username=$1`, username).Scan(&a.ID, &a.Username, &a.Password.Version, &a.Password.Salt, &a.Password.Key)
	return a, classify(err)
}
func (s *Store) AccountUsername(ctx context.Context, id string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `SELECT username FROM lab_accounts WHERE id=$1`, id).Scan(&name)
	return name, classify(err)
}
func (s *Store) RotateSession(ctx context.Context, previous []byte, session Session) error {
	// UPDATE or INSERT is one statement; the previous bearer disappears atomically.
	_, err := s.pool.Exec(ctx, `WITH replaced AS (UPDATE lab_sessions SET digest=$2, account_id=$3, scope=$4, idle_expires_at=$5, absolute_expires_at=$6 WHERE digest=$1 RETURNING digest) INSERT INTO lab_sessions(digest,account_id,scope,idle_expires_at,absolute_expires_at) SELECT $2,$3,$4,$5,$6 WHERE NOT EXISTS (SELECT 1 FROM replaced)`, previous, session.Digest, session.AccountID, session.Scope, session.IdleExpiresAt, session.AbsoluteExpiresAt)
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
