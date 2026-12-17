package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestGracefulShutdown(t *testing.T) {
	ctx, shutdown := context.WithCancel(t.Context())
	defer shutdown()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		select {
		case <-ctx.Done():
			w.WriteHeader(http.StatusNoContent)
		case <-release:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})}
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, server, listener)
	}()
	client := &http.Client{Timeout: 5 * time.Second}
	requestDone := make(chan error, 1)
	go func() {
		res, err := client.Get("http://" + listener.Addr().String())
		if err != nil {
			requestDone <- err
			return
		}
		_, readErr := io.Copy(io.Discard, res.Body)
		closeErr := res.Body.Close()
		if res.StatusCode != http.StatusNoContent {
			err = fmt.Errorf("request completed with status %d", res.StatusCode)
		}
		requestDone <- errors.Join(err, readErr, closeErr)
	}()

	select {
	case <-entered:
		shutdown()
	case err := <-requestDone:
		t.Fatalf("request failed before shutdown: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not start")
	}
	if err := <-requestDone; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
