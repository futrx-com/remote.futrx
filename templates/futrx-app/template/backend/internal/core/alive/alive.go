// Package alive tells the system that the app works, so one that hangs is restarted like one that crashed.
package alive

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const limit = 10 * time.Second

// Signal reports to systemd. Without a socket, such as in a test, it does nothing.
type Signal struct {
	socket, url string
	db          *sql.DB
}

// New makes one that checks the app at this port and its database.
func New(socket string, port int, db *sql.DB) *Signal {
	return &Signal{socket: socket, url: fmt.Sprintf("http://127.0.0.1:%d/healthz", port), db: db}
}

// Beat has to be called every minute. It stays silent when the app does not answer, and systemd then restarts it.
func (s *Signal) Beat(ctx context.Context) {
	if s.socket == "" {
		return
	}
	if err := s.check(ctx); err != nil {
		slog.Error("the app does not answer itself", "error", err)
		return
	}
	if err := s.tell("READY=1\nWATCHDOG=1"); err != nil {
		slog.Error("systemd could not be told that the app works", "error", err)
	}
}

func (s *Signal) check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var one int
	if err := s.db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %d", response.StatusCode)
	}
	return nil
}

func (s *Signal) tell(text string) error {
	connection, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: s.socket, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer connection.Close()
	_, err = connection.Write([]byte(text))
	return err
}
