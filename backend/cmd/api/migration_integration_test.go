//go:build integration

package main

import (
	"context"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/d-rouge/labcontroller/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStartupMigration(t *testing.T) {
	uri := os.Getenv("TEST_POSTGRES_URI")
	if uri == "" {
		t.Fatal("TEST_POSTGRES_URI is required")
	}
	ctx := t.Context()
	admin, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	id, err := store.NewAccountID()
	if err != nil {
		t.Fatal(err)
	}
	schema := "startup_test_" + id
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		pool, err := pgxpool.New(ctx, uri)
		if err != nil {
			t.Error(err)
			return
		}
		defer pool.Close()
		if _, err = pool.Exec(ctx, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	scoped := u.String()
	runtime, err := store.Connect(ctx, scoped, false)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	if err = runtime.CheckSchema(ctx); err == nil {
		t.Fatal("unmigrated schema accepted")
	}
	t.Setenv("APP_MODE", "development")
	t.Setenv("LISTEN_ADDR", "127.0.0.1:0")
	t.Setenv("PUBLIC_ORIGIN", "http://127.0.0.1:8080")
	t.Setenv("DATABASE_URL", scoped)
	t.Setenv("DATABASE_MIGRATION_URL", scoped)
	for _, key := range []string{"LABCONTROLLER_USERNAME", "LABCONTROLLER_PASSWORD"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	serverCtx, cancel := context.WithCancel(ctx)
	serverDone := make(chan error, 1)
	// Stopping before the API listens would interrupt its startup, so wait for the message that follows it.
	listening := make(listenSignal, 1)
	go func() { serverDone <- run(serverCtx, slog.New(slog.NewTextHandler(listening, nil))) }()
	select {
	case err := <-serverDone:
		cancel()
		t.Fatalf("API stopped before listening: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatalf("API did not start: %v", <-serverDone)
	case <-listening:
	}
	if err = runtime.CheckSchema(ctx); err != nil {
		cancel()
		t.Fatalf("API started without migrating the schema: %v", err)
	}
	cancel()
	if err := <-serverDone; err != nil {
		t.Fatalf("stop API: %v", err)
	}
	for range 2 {
		if err = migrateOnStartup(ctx, runtime, scoped, false); err != nil {
			t.Fatal(err)
		}
	}
	if err = runtime.CheckSchema(ctx); err != nil {
		t.Fatalf("schema after migration: %v", err)
	}
	// A migration connection targeting another schema must not mutate it.
	if err = migrateOnStartup(ctx, runtime, uri, false); err == nil || !strings.Contains(err.Error(), "differ") {
		t.Fatalf("different schema accepted: %v", err)
	}
	if err = migrateOnStartup(ctx, runtime, "postgres://invalid:invalid@127.0.0.1:1/test?sslmode=disable", false); err == nil {
		t.Fatal("unavailable migration database accepted")
	}
}

type listenSignal chan struct{}

func (s listenSignal) Write(line []byte) (int, error) {
	if strings.Contains(string(line), "API listening") {
		s <- struct{}{}
	}
	return len(line), nil
}
