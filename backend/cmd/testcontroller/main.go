// Command testcontroller serves the fake bot controller for browser tests and prints its address.
package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/d-rouge/labcontroller/internal/controller/controllertest"
)

func main() {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		fmt.Printf("http://%s\n", listener.Addr())
		err = (&http.Server{Handler: controllertest.New(), ReadHeaderTimeout: 3 * time.Second}).Serve(listener)
	}
	slog.Error("fake bot controller", "error", err.Error())
	os.Exit(1)
}
