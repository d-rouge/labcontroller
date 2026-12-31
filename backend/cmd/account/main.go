package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/store"
	"golang.org/x/term"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("local account command failed", "error", err.Error())
		os.Exit(1)
	}
}

const usage = "usage: account create <username> [admin|user] | account set-role <username> <admin|user>"

func run(args []string) (err error) {
	var role store.Role
	switch {
	case len(args) == 2 && args[0] == "create":
		role = store.RoleUser
	case len(args) == 3 && (args[0] == "create" || args[0] == "set-role"):
		role = store.Role(args[2])
	default:
		return errors.New(usage)
	}
	if role != store.RoleAdmin && role != store.RoleUser {
		return errors.New(usage)
	}
	mode := os.Getenv("APP_MODE")
	if mode != "development" && mode != "production" {
		return errors.New("APP_MODE must be development or production")
	}
	var password []byte
	if args[0] == "create" {
		if password, err = readPassword(); err != nil {
			return err
		}
		defer clear(password)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	repo, err := store.Connect(ctx, os.Getenv("DATABASE_ACCOUNT_URL"), mode == "production")
	if err != nil {
		return err
	}
	defer repo.Close()
	if err := repo.CheckSchema(ctx); err != nil {
		return errors.New("PostgreSQL schema unavailable; run make migrate")
	}
	if args[0] == "set-role" {
		if err := repo.SetAccountRole(ctx, strings.ToLower(args[1]), role); err != nil {
			return err
		}
		_, err = fmt.Fprintf(os.Stdout, "Role set to %s. The account must sign in again.\n", role)
		return err
	}
	if _, err := auth.CreateAccount(ctx, repo, args[1], role, password); err != nil {
		return err
	}
	_, err = fmt.Fprintf(os.Stdout, "Local account created with role %s.\n", role)
	return err
}

func readPassword() ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		const maxInput = 128*4 + 2
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, maxInput+1))
		if err != nil || len(raw) > maxInput {
			clear(raw)
			return nil, errors.New("could not read password from standard input")
		}
		value := bytes.TrimSuffix(bytes.TrimSuffix(raw, []byte("\n")), []byte("\r"))
		if bytes.ContainsAny(value, "\r\n") {
			clear(raw)
			return nil, errors.New("standard input must contain one password")
		}
		return value, nil
	}
	password, err := prompt(fd, "Password: ")
	if err != nil {
		return nil, err
	}
	confirmation, err := prompt(fd, "Confirm password: ")
	defer clear(confirmation)
	if err != nil || !bytes.Equal(password, confirmation) {
		clear(password)
		return nil, errors.New("password confirmation did not match")
	}
	return password, nil
}

func prompt(fd int, message string) ([]byte, error) {
	if _, err := fmt.Fprint(os.Stderr, message); err != nil {
		return nil, err
	}
	value, readErr := term.ReadPassword(fd)
	_, writeErr := fmt.Fprintln(os.Stderr)
	if err := errors.Join(readErr, writeErr); err != nil {
		clear(value)
		return nil, err
	}
	return value, nil
}
