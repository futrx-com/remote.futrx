package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

//go:embed migration_screen.html
var migrationScreen string

const migrationBuild = "conversation-migration"

// serveMigrationScreen serves the maintenance page while the installer migrates chats.
func serveMigrationScreen(address, root string) error {
	dir := filepath.Join(root, migrationBuild)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	// The installer waits for this acknowledgement before opening the store.
	if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0600); err != nil {
		return err
	}
	server := http.Server{Handler: migrationHandler(dir), ReadHeaderTimeout: 5 * time.Second}
	return server.Serve(listener)
}

// migrationHandler reports migration progress and serves the embedded page.
func migrationHandler(dir string) http.HandlerFunc {
	// A tab remembers the last build it reloaded for. Use a distinct stamp
	// each time the service enters maintenance, including a retry.
	build := migrationBuild + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodGet && r.URL.Path == "/build.json" {
			progress, _ := os.ReadFile(filepath.Join(dir, "progress"))
			value, err := strconv.Atoi(string(progress))
			if err != nil || value < 0 || value > 100 {
				value = -1
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"build": build, "maintenance": true, "percent": value, "failed": string(progress) == "failed"})
			return
		}
		// In particular, forward_auth, TLS admission, WebSockets and API
		// clients must never interpret maintenance as a successful response.
		w.Header().Set("Retry-After", "3")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(migrationScreen))
		}
	}
}
