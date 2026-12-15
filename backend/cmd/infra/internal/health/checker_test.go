package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeClock is a manual clock the fake requests and sleeps advance.
type fakeClock struct{ now time.Time }

func TestWaitClampsEveryRequestToTheDeadline(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	requests := 0
	var lastTimeout time.Duration
	checker := fakeChecker(clock, func(timeout time.Duration) error {
		requests++
		lastTimeout = timeout
		clock.now = clock.now.Add(timeout)
		return errors.New("down")
	})
	if err := checker.Wait(context.Background(), "http://127.0.0.1:7682/", 30*time.Second, ""); !errors.Is(err, ErrTimeout) {
		t.Fatalf("unhealthy endpoint: err = %v, want ErrTimeout", err)
	}
	if elapsed := clock.now.Sub(time.Unix(0, 0)); elapsed != 30*time.Second {
		t.Fatalf("deadline ended at %v, want 30s", elapsed)
	}
	if requests != 8 {
		t.Fatalf("request count = %d, want 8", requests)
	}
	if lastTimeout != 2*time.Second {
		t.Fatalf("last request timeout = %v, want 2s", lastTimeout)
	}
}

func TestWaitExtendsTheDeadlinePerRegisteredProject(t *testing.T) {
	projects := filepath.Join(t.TempDir(), "projects")
	failing := func(clock *fakeClock) Checker {
		return fakeChecker(clock, func(timeout time.Duration) error {
			clock.now = clock.now.Add(timeout)
			return errors.New("down")
		})
	}

	clock := &fakeClock{now: time.Unix(0, 0)}
	var log strings.Builder
	checker := failing(clock)
	checker.Log = &log
	if err := checker.Wait(context.Background(), "http://127.0.0.1:7682/", 30*time.Second, projects); !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if elapsed := clock.now.Sub(time.Unix(0, 0)); elapsed != 30*time.Second {
		t.Fatalf("missing projects dir: deadline %v, want 30s", elapsed)
	}
	if got := log.String(); got != "Waiting up to 30s for backend HTTP (0 registered projects)\n" {
		t.Fatalf("log = %q", got)
	}

	if err := os.MkdirAll(filepath.Join(projects, "incomplete"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 21; i++ {
		dir := filepath.Join(projects, "project-"+strconv.Itoa(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "meta.json"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(projects, "project-1"), filepath.Join(projects, "link")); err != nil {
		t.Fatal(err)
	}
	clock = &fakeClock{now: time.Unix(0, 0)}
	if err := failing(clock).Wait(context.Background(), "http://127.0.0.1:7682/", 30*time.Second, projects); !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if elapsed := clock.now.Sub(time.Unix(0, 0)); elapsed != 72*time.Second {
		t.Fatalf("21 projects: deadline %v, want 72s", elapsed)
	}

	// A slow startup within the extended deadline succeeds and stops polling.
	clock = &fakeClock{now: time.Unix(0, 0)}
	checker = fakeChecker(clock, func(time.Duration) error {
		if clock.now.Sub(time.Unix(0, 0)) >= 32*time.Second {
			return nil
		}
		return errors.New("down")
	})
	if err := checker.Wait(context.Background(), "http://127.0.0.1:7682/", 30*time.Second, projects); err != nil {
		t.Fatalf("slow startup timed out: %v", err)
	}
	if elapsed := clock.now.Sub(time.Unix(0, 0)); elapsed != 32*time.Second {
		t.Fatalf("polling continued after the backend was ready: %v", elapsed)
	}
}

func TestWaitSucceedsOnceHealthy(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	requests := 0
	checker := fakeChecker(clock, func(time.Duration) error {
		requests++
		if requests >= 3 {
			return nil
		}
		return errors.New("down")
	})
	if err := checker.Wait(context.Background(), "http://127.0.0.1:7682/", 30*time.Second, ""); err != nil {
		t.Fatalf("healthy endpoint did not succeed: %v", err)
	}
	if requests != 3 {
		t.Fatalf("request count = %d, want 3", requests)
	}
}

func TestWaitRejectsANonPositiveTimeout(t *testing.T) {
	checker := fakeChecker(&fakeClock{}, func(time.Duration) error { return nil })
	if err := checker.Wait(context.Background(), "http://x/", 0, ""); !errors.Is(err, ErrInvalidTimeout) {
		t.Fatalf("err = %v, want ErrInvalidTimeout", err)
	}
}

func TestNewTreatsErrorStatusesAsUnhealthy(t *testing.T) {
	status := http.StatusServiceUnavailable
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	defer server.Close()
	get := New(nil).Get
	if err := get(context.Background(), server.URL, time.Second); err == nil {
		t.Fatal("503 was treated as healthy")
	}
	status = http.StatusFound
	if err := get(context.Background(), server.URL, time.Second); err != nil {
		t.Fatalf("302 was treated as unhealthy: %v", err)
	}
	status = http.StatusOK
	if err := get(context.Background(), server.URL, time.Second); err != nil {
		t.Fatalf("200 was treated as unhealthy: %v", err)
	}
}

func fakeChecker(clock *fakeClock, request func(time.Duration) error) Checker {
	return Checker{
		Get:   func(_ context.Context, _ string, timeout time.Duration) error { return request(timeout) },
		Now:   func() time.Time { return clock.now },
		Sleep: func(d time.Duration) { clock.now = clock.now.Add(d) },
	}
}
