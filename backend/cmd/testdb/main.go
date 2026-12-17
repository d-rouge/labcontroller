// Command testdb prepares and manipulates a disposable database for browser tests.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("browser test database", "error", err.Error())
		os.Exit(1)
	}
}

func run(args []string) (err error) {
	if len(args) != 1 || (args[0] != "seed" && args[0] != "expire" && args[0] != "drop") {
		return errors.New("expected seed, expire or drop")
	}
	name := os.Getenv("TEST_MONGODB_DATABASE")
	if !store.ValidDatabaseName(name) || !strings.HasPrefix(name, "labcontroller_browser_") {
		return errors.New("expected a disposable browser database name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := store.Connect(ctx, os.Getenv("TEST_MONGODB_URI"), false)
	if err != nil {
		return err
	}
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = errors.Join(err, store.Close(shutdown, client))
	}()

	db := client.Database(name)
	switch args[0] {
	case "seed":
		repo := store.New(db)
		if err := repo.Migrate(ctx); err != nil {
			return err
		}
		password := []byte(os.Getenv("BROWSER_TEST_PASSWORD"))
		defer clear(password)
		for _, username := range []string{"operator", "analyst"} {
			if err := auth.CreateAccount(ctx, repo, username, password); err != nil {
				return err
			}
		}
		return nil
	case "expire":
		_, err := db.Collection(store.Sessions).UpdateMany(ctx, bson.M{}, bson.M{
			"$set": bson.M{"idleExpiresAt": time.Now().Add(-time.Second)},
		})
		return err
	default:
		return db.Drop(ctx)
	}
}
