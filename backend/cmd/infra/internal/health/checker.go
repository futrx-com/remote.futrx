// Package health waits for the backend's HTTP endpoint after a restart,
// without letting a single request or retry sleep run past the deadline.
package health

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Checker polls an HTTP endpoint without letting one request or retry sleep
// run past the overall deadline.
type Checker struct {
	// Get requests url once, giving up after timeout. A nil error is healthy.
	Get func(ctx context.Context, url string, timeout time.Duration) error
	// Now reads the clock.
	Now func() time.Time
	// Sleep waits between attempts.
	Sleep func(time.Duration)
	// Log receives the startup-deadline line; nil discards it.
	Log io.Writer
}

const (
	// requestTimeout bounds one health request.
	requestTimeout = 3 * time.Second
	// retryDelay separates failed health requests.
	retryDelay = time.Second
	// perProjectGrace extends the deadline for each registered project, which
	// the backend reconciles sequentially at startup.
	perProjectGrace = 2 * time.Second
)

var (
	// ErrTimeout means the endpoint did not answer before the deadline.
	ErrTimeout = errors.New("backend did not respond before the startup deadline")
	// ErrInvalidTimeout means the requested deadline is not positive.
	ErrInvalidTimeout = errors.New("health-check timeout must be positive")
)

// New returns a Checker that issues real HTTP GETs. Like `curl -f` without
// -L, a response is healthy unless its status is 400 or higher; redirects are
// not followed.
func New(log io.Writer) Checker {
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return Checker{
		Get: func(ctx context.Context, url string, timeout time.Duration) error {
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return err
			}
			response, err := client.Do(request)
			if err != nil {
				return err
			}
			defer response.Body.Close()
			_, _ = io.Copy(io.Discard, response.Body)
			if response.StatusCode >= http.StatusBadRequest {
				return fmt.Errorf("%s answered %s", url, response.Status)
			}
			return nil
		},
		Now:   time.Now,
		Sleep: time.Sleep,
		Log:   log,
	}
}

// Wait polls url until it answers or timeout passes. When projectsDir is set,
// each registered project (a non-symlink entry holding a regular meta.json)
// adds two seconds, because backend startup reconciles their containers one
// by one.
func (c Checker) Wait(ctx context.Context, url string, timeout time.Duration, projectsDir string) error {
	if timeout <= 0 {
		return ErrInvalidTimeout
	}
	if projectsDir != "" {
		count := countProjects(projectsDir)
		timeout += time.Duration(count) * perProjectGrace
		if c.Log != nil {
			fmt.Fprintf(c.Log, "Waiting up to %ds for backend HTTP (%d registered projects)\n", int(timeout/time.Second), count)
		}
	}

	deadline := c.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		remaining := deadline.Sub(c.Now())
		if remaining <= 0 {
			return ErrTimeout
		}
		if c.Get(ctx, url, min(requestTimeout, remaining)) == nil {
			return nil
		}

		remaining = deadline.Sub(c.Now())
		if remaining <= 0 {
			return ErrTimeout
		}
		c.Sleep(min(retryDelay, remaining))
	}
}

// countProjects counts the registered projects under dir.
func countProjects(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if entry.Name()[0] == '.' || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		meta, err := os.Stat(filepath.Join(dir, entry.Name(), "meta.json"))
		if err == nil && meta.Mode().IsRegular() {
			count++
		}
	}
	return count
}
