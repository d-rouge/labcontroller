//go:build integration

package store

import (
	"context"
	"errors"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setup(t *testing.T) (*Store, *pgxpool.Pool) {
	t.Helper()
	db, admin := emptySchema(t)
	for range 2 {
		if err := db.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.CheckSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	return db, admin
}

func emptySchema(t *testing.T) (*Store, *pgxpool.Pool) {
	t.Helper()
	uri := os.Getenv("TEST_POSTGRES_URI")
	if uri == "" {
		t.Fatal("TEST_POSTGRES_URI is required")
	}
	ctx := t.Context()
	admin, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	if err = admin.Ping(ctx); err != nil {
		admin.Close()
		t.Fatalf("connect test database: %v", err)
	}
	id, err := NewAccountID()
	if err != nil {
		t.Fatal(err)
	}
	schema := "labtest_" + id
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
		admin.Close()
	})
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	db, err := Connect(ctx, u.String(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err = db.CheckSchema(ctx); err == nil {
		t.Fatal("empty schema accepted")
	}
	return db, admin
}
func TestAuthenticationPersistence(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	hash := PasswordHash{Version: 1, Salt: []byte("salt"), Key: []byte("hash")}
	if _, err := s.CreateAccount(ctx, "operator", RoleUser, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(ctx, "operator", RoleUser, hash); !errors.Is(err, ErrAccountExists) {
		t.Fatalf("duplicate: %v", err)
	}
	account, err := s.AccountByUsername(ctx, "operator")
	if err != nil || account.ID == "" {
		t.Fatalf("account: %+v %v", account, err)
	}
	now := time.Now().UTC()
	original := Session{Digest: []byte("first"), AccountID: account.ID, Scope: "scope", IdleExpiresAt: now.Add(time.Minute), AbsoluteExpiresAt: now.Add(2 * time.Minute)}
	if err = s.RotateSession(ctx, nil, original); err != nil {
		t.Fatal(err)
	}
	replacement := original
	replacement.Digest = []byte("second")
	replacement.Scope = "new"
	if err = s.RotateSession(ctx, original.Digest, replacement); err != nil {
		t.Fatal(err)
	}
	if _, err = s.TouchSession(ctx, original.Digest, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old session: %v", err)
	}
	row, err := s.TouchSession(ctx, replacement.Digest, 5*time.Minute)
	if err != nil || row.Scope != "new" || row.IdleExpiresAt.After(row.AbsoluteExpiresAt) {
		t.Fatalf("session: %+v %v", row, err)
	}
	if _, err = s.pool.Exec(ctx, `UPDATE lab_sessions SET absolute_expires_at = statement_timestamp() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.TouchSession(ctx, replacement.Digest, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session: %v", err)
	}
	if n, err := s.CleanupExpired(ctx, 10); err != nil || n != 1 {
		t.Fatalf("cleanup: %d %v", n, err)
	}
}
func TestConcurrentSessionRevocation(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	now := time.Now()
	row := Session{Digest: []byte("digest"), AccountID: "account", Scope: "scope", IdleExpiresAt: now.Add(time.Minute), AbsoluteExpiresAt: now.Add(time.Hour)}
	if err := s.RotateSession(ctx, nil, row); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.TouchSession(ctx, row.Digest, time.Minute)
			if err != nil && !errors.Is(err, ErrNotFound) {
				t.Errorf("touch: %v", err)
			}
		}()
	}
	if err := s.DeleteSession(ctx, row.Digest); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if _, err := s.TouchSession(ctx, row.Digest, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked session: %v", err)
	}
}

func TestMigrationFromVersionOne(t *testing.T) {
	s, _ := emptySchema(t)
	ctx := t.Context()
	if err := s.migrate(ctx, migrations[:1]); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckSchema(ctx); err == nil {
		t.Fatal("previous schema version accepted")
	}
	now := time.Now()
	if _, err := s.pool.Exec(ctx, `INSERT INTO lab_accounts(id,username,password_version,password_salt,password_hash) VALUES ('existing','operator',1,'salt','hash')`); err != nil {
		t.Fatal(err)
	}
	session := Session{Digest: []byte("digest"), AccountID: "existing", Scope: "scope", IdleExpiresAt: now.Add(time.Minute), AbsoluteExpiresAt: now.Add(time.Hour)}
	if err := s.RotateSession(ctx, nil, session); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckSchema(ctx); err != nil {
		t.Fatal(err)
	}
	account, err := s.AccountByUsername(ctx, "operator")
	if err != nil || account.ID != "existing" || account.Role != RoleUser || !account.Active || string(account.Password.Key) != "hash" {
		t.Fatalf("migrated account: %+v %v", account, err)
	}
	if _, err := s.TouchSession(ctx, session.Digest, time.Minute); err != nil {
		t.Fatalf("migrated session: %v", err)
	}
	if err := s.migrate(ctx, migrations[:1]); err == nil {
		t.Fatal("an older application accepted a newer schema")
	}
}

func TestSetAccountRole(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	account, err := s.CreateAccount(ctx, "operator", RoleUser, PasswordHash{Version: 1, Salt: []byte("salt"), Key: []byte("hash")})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	session := Session{Digest: []byte("digest"), AccountID: account.ID, Scope: "scope", IdleExpiresAt: now.Add(time.Minute), AbsoluteExpiresAt: now.Add(time.Hour)}
	if err := s.RotateSession(ctx, nil, session); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAccountRole(ctx, "operator", RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if updated, err := s.AccountByID(ctx, account.ID); err != nil || updated.Role != RoleAdmin {
		t.Fatalf("role: %+v %v", updated, err)
	}
	if _, err := s.TouchSession(ctx, session.Digest, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session survived the role change: %v", err)
	}
	if err := s.SetAccountRole(ctx, "missing", RoleAdmin); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing account: %v", err)
	}
}

func TestSuspensionRevokesConcurrentLogin(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	account, err := s.CreateAccount(ctx, "operator", RoleUser, PasswordHash{Version: 1, Salt: []byte("salt"), Key: []byte("hash")})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	session := Session{Digest: []byte("digest"), AccountID: account.ID, Scope: "scope", IdleExpiresAt: now.Add(time.Minute), AbsoluteExpiresAt: now.Add(time.Hour)}

	// Hold a login open after it wrote its session, until the suspension waits for it.
	login, err := s.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = login.Rollback(context.WithoutCancel(ctx)) }()
	var pid int
	if err := login.QueryRow(ctx, `SELECT pg_backend_pid() FROM lab_accounts WHERE id=$1 AND active FOR SHARE`, account.ID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if err := rotateSession(ctx, login, nil, session); err != nil {
		t.Fatal(err)
	}
	suspended := make(chan error, 1)
	go func() {
		_, err := s.SetAccountActive(ctx, account.ID, false)
		suspended <- err
	}()
	for blocked := false; !blocked; {
		select {
		case err := <-suspended:
			t.Fatalf("suspension did not wait for the login: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
	}
	if err := login.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-suspended; err != nil {
		t.Fatal(err)
	}
	if err := s.RotateActiveSession(ctx, nil, session); !errors.Is(err, ErrNotFound) {
		t.Fatalf("suspended account received a session: %v", err)
	}
	if _, err := s.SetAccountActive(ctx, account.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TouchSession(ctx, session.Digest, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session survived the suspension: %v", err)
	}
}

func TestMigrationGivesExistingBotsRiskLimits(t *testing.T) {
	s, _ := emptySchema(t)
	ctx := t.Context()
	if err := s.migrate(ctx, migrations[:2]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO lab_accounts(id,username,password_version,password_salt,password_hash) VALUES ('owner','operator',1,'salt','hash');
		INSERT INTO lab_bots(id,owner_id,name,mode,market,capital_usd,strategy) VALUES ('bot','owner','Existing','paper','BTC',1000,'{}')`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	bot, err := s.Bot(ctx, "owner", "bot")
	if err != nil || bot.Settings.Name != "Existing" || bot.Revision != 1 {
		t.Fatalf("migrated bot: %+v %v", bot, err)
	}
	if r := bot.Settings.Risk; r.RiskPerTrade <= 0 || r.MaxDrawdown <= 0 || r.MaxDailyTrades < 1 || r.Leverage < 1 || r.Validate() != nil {
		t.Fatalf("migrated risk limits: %+v", r)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO lab_bots(id,owner_id,name,mode,market,capital_usd,strategy) VALUES ('new','owner','New','paper','BTC',1000,'{}')`); err == nil {
		t.Fatal("a bot without risk limits was saved")
	}
}
