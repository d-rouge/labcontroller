// Command testdb prepares and manipulates a disposable schema for browser tests.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"time"

	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var schemaPattern = regexp.MustCompile(`^labcontroller_browser_[0-9_]+$`)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("browser test database", "error", err.Error())
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) != 1 || (args[0] != "seed" && args[0] != "expire" && args[0] != "drop") {
		return errors.New("expected seed, expire or drop")
	}
	schema := os.Getenv("TEST_POSTGRES_SCHEMA")
	if !schemaPattern.MatchString(schema) {
		return errors.New("expected a disposable browser schema name")
	}
	uri := os.Getenv("TEST_POSTGRES_URI")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		return errors.New("initialize test database")
	}
	defer pool.Close()
	switch args[0] {
	case "drop":
		_, err = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
		return err
	case "expire":
		_, err = pool.Exec(ctx, "UPDATE "+pgx.Identifier{schema, "lab_sessions"}.Sanitize()+" SET idle_expires_at = statement_timestamp() - interval '1 second'")
		return err
	default:
		if _, err = pool.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return err
		}
		u, err := url.Parse(uri)
		if err != nil {
			return errors.New("invalid test database URL")
		}
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		repo, err := store.Connect(ctx, u.String(), false)
		if err != nil {
			return err
		}
		defer repo.Close()
		if err = repo.Migrate(ctx); err != nil {
			return err
		}
		password := []byte(os.Getenv("BROWSER_TEST_PASSWORD"))
		defer clear(password)
		for _, username := range []string{"operator", "analyst"} {
			if _, err = auth.CreateAccount(ctx, repo, username, store.RoleUser, password); err != nil {
				return err
			}
		}
		return nil
	}
}
