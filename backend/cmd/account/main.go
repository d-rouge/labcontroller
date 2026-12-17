package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/store"
	"golang.org/x/term"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("local account creation failed", "error", err.Error())
		os.Exit(1)
	}
}

func run(args []string) (err error) {
	if len(args) != 2 || args[0] != "create" {
		return errors.New("usage: account create <username>")
	}
	mode := os.Getenv("APP_MODE")
	if mode != "development" && mode != "production" {
		return errors.New("APP_MODE must be development or production")
	}
	name := os.Getenv("MONGODB_DATABASE")
	if !store.ValidDatabaseName(name) {
		return errors.New("an application MONGODB_DATABASE is required")
	}
	password, err := readPassword()
	if err != nil {
		return err
	}
	defer clear(password)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := store.Connect(ctx, os.Getenv("MONGODB_ACCOUNT_URI"), mode == "production")
	if err != nil {
		return err
	}
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = errors.Join(err, store.Close(shutdown, client))
	}()
	repo := store.New(client.Database(name))
	if err := repo.CheckSchema(ctx); err != nil {
		return errors.New("MongoDB authentication indexes unavailable; run make migrate")
	}
	if err := auth.CreateAccount(ctx, repo, args[1], password); err != nil {
		return err
	}
	_, err = fmt.Fprintln(os.Stdout, "Local account created.")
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
