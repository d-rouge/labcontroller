package main

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant"
	"github.com/d-rouge/labcontroller/internal/assistant/claude"
	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/controller"
)

type config struct {
	mode, listen, origin, postgresURI, migrationURI, spaDir string
	idle, absolute                                          time.Duration
	environment                                             *auth.EnvironmentAccount
	controller                                              *controller.Client
	assistant                                               *assistant.Assistant
}

func loadConfig() (config, error) {
	cfg := config{
		mode: os.Getenv("APP_MODE"), listen: os.Getenv("LISTEN_ADDR"),
		origin: os.Getenv("PUBLIC_ORIGIN"), postgresURI: os.Getenv("DATABASE_URL"),
		migrationURI: os.Getenv("DATABASE_MIGRATION_URL"), spaDir: os.Getenv("SPA_DIR"),
	}
	if cfg.mode != "development" && cfg.mode != "production" {
		return cfg, errors.New("APP_MODE must be development or production")
	}
	if cfg.listen == "" {
		cfg.listen = "127.0.0.1:8080"
	}
	if _, _, err := net.SplitHostPort(cfg.listen); err != nil {
		return cfg, errors.New("invalid LISTEN_ADDR")
	}
	u, err := url.Parse(cfg.origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Scheme+"://"+u.Host != cfg.origin {
		return cfg, errors.New("PUBLIC_ORIGIN must be an origin with scheme and host")
	}
	allowedScheme := u.Scheme == "https" || (cfg.mode == "development" && u.Scheme == "http" && loopback(u.Hostname()))
	if !allowedScheme {
		return cfg, errors.New("PUBLIC_ORIGIN must use HTTPS or loopback HTTP in development")
	}
	if cfg.postgresURI == "" {
		return cfg, errors.New("DATABASE_URL is required")
	}
	if cfg.migrationURI != "" {
		if err := os.Unsetenv("DATABASE_MIGRATION_URL"); err != nil {
			return cfg, errors.New("clear migration credentials from the process environment")
		}
	}
	if cfg.mode == "production" && cfg.spaDir == "" {
		return cfg, errors.New("production requires SPA_DIR")
	}
	if cfg.mode == "development" {
		host, _, err := net.SplitHostPort(cfg.listen)
		if err != nil || !loopback(host) {
			return cfg, errors.New("development listener must use a loopback address")
		}
	}
	cfg.idle, err = duration("SESSION_IDLE", 30*time.Minute)
	if err != nil {
		return cfg, err
	}
	cfg.absolute, err = duration("SESSION_ABSOLUTE", 8*time.Hour)
	if err != nil {
		return cfg, err
	}
	if cfg.idle > cfg.absolute {
		return cfg, errors.New("SESSION_IDLE exceeds SESSION_ABSOLUTE")
	}
	cfg.controller, err = loadController()
	if err != nil {
		return cfg, err
	}
	cfg.assistant, err = loadAssistant()
	if err != nil {
		return cfg, err
	}
	cfg.environment, err = loadEnvironmentAccount(cfg.mode)
	return cfg, err
}

// loadController returns nil when neither variable is set: the panel then works without starting bots.
func loadController() (*controller.Client, error) {
	address, token := os.Getenv("CONTROLLER_URL"), os.Getenv("CONTROLLER_TOKEN")
	if address == "" && token == "" {
		return nil, nil
	}
	if address == "" || token == "" {
		return nil, errors.New("CONTROLLER_URL and CONTROLLER_TOKEN must be set together")
	}
	if err := os.Unsetenv("CONTROLLER_TOKEN"); err != nil {
		return nil, errors.New("clear controller token from the process environment")
	}
	return controller.New(address, token)
}

const defaultDailyQuestions = 30

// loadAssistant returns nil without a key: the panel then sends nothing to an AI service.
// To use another service, build its provider here.
func loadAssistant() (*assistant.Assistant, error) {
	key := os.Getenv("ASSISTANT_API_KEY")
	if key == "" {
		return nil, nil
	}
	if err := os.Unsetenv("ASSISTANT_API_KEY"); err != nil {
		return nil, errors.New("clear the assistant key from the process environment")
	}
	address, model := os.Getenv("ASSISTANT_URL"), os.Getenv("ASSISTANT_MODEL")
	if address == "" {
		address = claude.DefaultURL
	}
	if model == "" {
		model = claude.DefaultModel
	}
	provider, err := claude.New(address, key, model)
	if err != nil {
		return nil, err
	}
	daily := defaultDailyQuestions
	if value := os.Getenv("ASSISTANT_DAILY_QUESTIONS"); value != "" {
		if daily, err = strconv.Atoi(value); err != nil {
			return nil, errors.New("ASSISTANT_DAILY_QUESTIONS must be a whole number")
		}
	}
	return assistant.New(provider, daily)
}

func loadEnvironmentAccount(mode string) (*auth.EnvironmentAccount, error) {
	username, hasUsername := os.LookupEnv("LABCONTROLLER_USERNAME")
	password, hasPassword := os.LookupEnv("LABCONTROLLER_PASSWORD")
	if !hasUsername && !hasPassword {
		return nil, nil
	}
	if mode != "development" {
		return nil, errors.New("environment login requires APP_MODE=development")
	}
	if username == "" || password == "" {
		return nil, errors.New("LABCONTROLLER_USERNAME and LABCONTROLLER_PASSWORD must be set together")
	}
	secret := []byte(password)
	defer clear(secret)
	if err := os.Unsetenv("LABCONTROLLER_PASSWORD"); err != nil {
		return nil, errors.New("clear login password from the process environment")
	}
	return auth.NewEnvironmentAccount(username, secret)
}

func duration(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d < time.Second || d > 24*time.Hour || d%time.Second != 0 {
		return 0, errors.New(name + " must be a whole-second duration within 1s and 24h")
	}
	return d, nil
}

func loopback(host string) bool {
	return host == "127.0.0.1" || host == "::1"
}
