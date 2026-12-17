package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/d-rouge/labcontroller/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("MongoDB migration failed", "error", err.Error())
		os.Exit(1)
	}
}

func run() (err error) {
	mode := os.Getenv("APP_MODE")
	if mode != "development" && mode != "production" {
		return errors.New("APP_MODE must be development or production")
	}
	name := os.Getenv("MONGODB_DATABASE")
	if !store.ValidDatabaseName(name) {
		return errors.New("an application MONGODB_DATABASE is required")
	}
	uri := os.Getenv("MONGODB_MIGRATION_URI")
	if uri == "" {
		return errors.New("MONGODB_MIGRATION_URI is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := store.Connect(ctx, uri, mode == "production")
	if err != nil {
		return err
	}
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = errors.Join(err, store.Close(shutdown, client))
	}()
	repository := store.New(client.Database(name))
	if err := repository.Migrate(ctx); err != nil {
		return errors.New("create MongoDB authentication indexes")
	}
	return repository.CheckSchema(ctx)
}
