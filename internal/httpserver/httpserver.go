// Package httpserver runs an HTTP handler with the port and timeout settings
// that all functions share.
package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

const (
	// DefaultPort is the port that the server uses when PORT is not set.
	DefaultPort = 8080

	maxPort           = 65535
	readHeaderTimeout = 10 * time.Second
	requestTimeout    = 30 * time.Second
)

// ErrInvalidPort is returned for a PORT value that is not a TCP port number.
var ErrInvalidPort = errors.New("invalid port")

// ParsePort returns the TCP port in value, or DefaultPort when value is empty.
func ParsePort(value string) (int, error) {
	if value == "" {
		return DefaultPort, nil
	}

	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > maxPort {
		return 0, fmt.Errorf("%w: %q", ErrInvalidPort, value)
	}

	return port, nil
}

// New returns a server for handler on port, with timeouts for slow clients.
func New(port int, handler http.Handler) *http.Server {
	// Only the fields below need a value. The zero value of the other
	// fields keeps the net/http defaults.
	var server http.Server

	server.Addr = net.JoinHostPort("", strconv.Itoa(port))
	server.Handler = handler
	server.ReadHeaderTimeout = readHeaderTimeout
	server.ReadTimeout = requestTimeout
	server.WriteTimeout = requestTimeout
	server.IdleTimeout = requestTimeout

	return &server
}

// ListenAndServe serves handler on the port in the PORT environment variable.
// ctx applies to opening the listener.
func ListenAndServe(ctx context.Context, handler http.Handler) error {
	value := os.Getenv("PORT")

	port, err := ParsePort(value)
	if err != nil {
		return err
	}

	if value == "" {
		log.Printf("No port specified, defaulting to %d", DefaultPort)
	}

	server := New(port, handler)

	var listenConfig net.ListenConfig

	listener, err := listenConfig.Listen(ctx, "tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	log.Printf("Listening on %s", listener.Addr())

	err = server.Serve(listener)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}
