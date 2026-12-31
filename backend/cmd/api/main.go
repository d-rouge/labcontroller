package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/store"
	"github.com/d-rouge/labcontroller/internal/web"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("API stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client, err := store.Connect(startup, cfg.postgresURI, cfg.mode == "production")
	if err != nil {
		return err
	}
	defer client.Close()
	repository := client
	if cfg.migrationURI != "" {
		if err := migrateOnStartup(startup, repository, cfg.migrationURI, cfg.mode == "production"); err != nil {
			return err
		}
		cfg.migrationURI = ""
		log.Info("PostgreSQL schema migration complete")
	}
	if err := repository.CheckSchema(startup); err != nil {
		return errors.New("PostgreSQL schema unavailable; set DATABASE_MIGRATION_URL or run make migrate")
	}
	service, err := auth.NewService(repository, cfg.idle, cfg.absolute, cfg.environment)
	if err != nil {
		return err
	}
	api, err := web.NewAPI(startup, service, repository, cfg.controller, cfg.assistant, log, cfg.origin)
	if err != nil {
		return errors.New("initialize API contract")
	}
	site, err := web.Site(api, cfg.spaDir)
	if err != nil {
		return err
	}
	cancel()

	srv := &http.Server{
		Handler: site, MaxHeaderBytes: 16 << 10,
		ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second,
		BaseContext: func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	listener, err := net.Listen("tcp", cfg.listen)
	if err != nil {
		return errors.New("listen on API address")
	}
	cleanupCtx, stopCleanup := context.WithCancel(ctx)
	cleanupDone := make(chan struct{})
	go func() {
		defer close(cleanupDone)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-cleanupCtx.Done():
				return
			case <-ticker.C:
				operation, cancel := context.WithTimeout(cleanupCtx, 3*time.Second)
				_, err := repository.CleanupExpired(operation, 1000)
				cancel()
				if err != nil && cleanupCtx.Err() == nil {
					log.Error("expired session cleanup failed")
				}
			}
		}
	}()
	defer func() { stopCleanup(); <-cleanupDone }()
	log.Info("API listening", "address", listener.Addr().String(), "environmentLogin", cfg.environment != nil, "botController", cfg.controller != nil, "assistantEncryption", cfg.assistant.Vault != nil)
	return serve(ctx, srv, listener)
}

func migrateOnStartup(ctx context.Context, runtime *store.Store, uri string, secure bool) error {
	migrator, err := store.Connect(ctx, uri, secure)
	if err != nil {
		return errors.New("connect PostgreSQL migration role")
	}
	defer migrator.Close()
	if err := runtime.SameTarget(ctx, migrator); err != nil {
		return err
	}
	if err := migrator.Migrate(ctx); err != nil {
		return errors.New("PostgreSQL startup migration failed")
	}
	return nil
}

func serve(ctx context.Context, srv *http.Server, listener net.Listener) error {
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.Serve(listener) }()
	var err error
	select {
	case err = <-serverErr:
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = srv.Shutdown(shutdown)
		cancel()
		if err != nil {
			err = errors.Join(err, srv.Close())
		}
		if exit := <-serverErr; !errors.Is(exit, http.ErrServerClosed) {
			err = errors.Join(err, exit)
		}
	}
	return err
}
