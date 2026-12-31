package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"app/internal/core/config"
	"app/internal/core/problem"
)

// NewServer puts the modules' addresses, the built screens and the security rules together.
func NewServer(config config.Config, routes *Routes) *http.Server {
	routes.Private("/api/app", func(*http.Request) (any, error) {
		build, err := os.ReadFile(filepath.Join(config.DistPath, "build.txt"))
		return map[string]string{"name": config.Name, "build": strings.TrimSpace(string(build))}, err
	})
	routes.Raw("GET /healthz", func(w http.ResponseWriter, _ *http.Request) error {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, err := w.Write([]byte("<!doctype html><link rel=\"icon\" href=\"data:,\"><title>ok</title>ok"))
		return err
	})
	routes.Raw("/api/", func(http.ResponseWriter, *http.Request) error {
		return problem.NotFound("The server doesn't know this address. Reload the app.")
	})
	routes.mux.Handle("/", newStatic(config.DistPath))
	handler := guard(config, routes.mux)
	if config.Watcher != "" {
		handler = untilPublished(config.Root, handler)
	}
	return &http.Server{
		Addr:              fmt.Sprintf("0.0.0.0:%d", config.Port),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}

// During a deployment only the readiness checks can reach the new server.
// ./app moves the pending symlink to bin/live after the last check succeeds.
func untilPublished(root string, next http.Handler) http.Handler {
	pending := filepath.Join(root, "pending")
	var ready atomic.Bool
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ready.Load() && r.URL.Path != "/healthz" && r.URL.Path != "/build.txt" {
			if _, err := os.Lstat(pending); !os.IsNotExist(err) {
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Retry-After", "1")
				http.Error(w, "The app is starting. Try again in a moment.", http.StatusServiceUnavailable)
				return
			}
			ready.Store(true)
		}
		next.ServeHTTP(w, r)
	})
}

// There is no login here: Remote's sign-in guards the address. This keeps other websites from using it through the browser.
func guard(config config.Config, next http.Handler) http.Handler {
	policy := strings.Join([]string{
		"default-src 'self'", "base-uri 'none'", "form-action 'self'", "object-src 'none'",
		"img-src 'self' data: blob:", "media-src 'self' blob:", "style-src 'self' 'unsafe-inline'", "script-src 'self'",
		"frame-ancestors " + strings.Join(append([]string{"'self'"}, config.FrameAncestors...), " "),
	}, "; ")
	otherSites := http.NewCrossOriginProtection()
	otherSites.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fail(w, r, &problem.Problem{Status: http.StatusForbidden, Code: "other_site", Message: "Requests from other sites are not allowed."})
	}))
	inner := otherSites.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", policy)
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Cross-Origin-Resource-Policy", "same-origin")
		defer func() {
			if reason := recover(); reason != nil {
				if reason == http.ErrAbortHandler {
					panic(reason)
				}
				slog.Error("request crashed", "path", r.URL.Path, "reason", reason, "stack", string(debug.Stack()))
				fail(w, r, fmt.Errorf("crashed: %v", reason))
			}
		}()
		inner.ServeHTTP(w, r)
	})
}
