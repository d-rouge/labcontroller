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
		slog.Error("PostgreSQL migration failed", "error", err.Error())
		os.Exit(1)
	}
}

func run() (err error) {
	mode := os.Getenv("APP_MODE")
	if mode != "development" && mode != "production" {
		return errors.New("APP_MODE must be development or production")
	}
	uri := os.Getenv("DATABASE_MIGRATION_URL")
	if uri == "" {
		return errors.New("DATABASE_MIGRATION_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := store.Connect(ctx, uri, mode == "production")
	if err != nil {
		return err
	}
	defer client.Close()
	repository := client
	if err := repository.Migrate(ctx); err != nil {
		return errors.New("migrate PostgreSQL authentication schema")
	}
	return repository.CheckSchema(ctx)
}
