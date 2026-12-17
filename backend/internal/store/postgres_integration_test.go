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
	for range 2 {
		if err = db.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.CheckSchema(ctx); err != nil {
		t.Fatal(err)
	}
	return db, admin
}
func TestAuthenticationPersistence(t *testing.T) {
	s, _ := setup(t)
	ctx := t.Context()
	hash := PasswordHash{Version: 1, Salt: []byte("salt"), Key: []byte("hash")}
	if err := s.CreateAccount(ctx, "operator", hash); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateAccount(ctx, "operator", hash); !errors.Is(err, ErrAccountExists) {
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
