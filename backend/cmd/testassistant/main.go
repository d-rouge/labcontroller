// Command testassistant serves the fake AI service for browser tests and prints its address.
package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant/assistanttest"
)

func main() {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		fmt.Printf("http://%s\n", listener.Addr())
		err = (&http.Server{Handler: assistanttest.New(), ReadHeaderTimeout: 3 * time.Second}).Serve(listener)
	}
	slog.Error("fake AI service", "error", err.Error())
	os.Exit(1)
}
