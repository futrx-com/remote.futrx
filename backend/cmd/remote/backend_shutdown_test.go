package main

import (
	"sync/atomic"
	"testing"
	"time"
)

// fakeBackends records Shutdown and blocks until release is closed.
type fakeBackends struct {
	calls   atomic.Int32
	release chan struct{}
}

func (f *fakeBackends) Shutdown() {
	f.calls.Add(1)
	<-f.release
}

func TestStopBackendsWaitsForShutdown(t *testing.T) {
	backends := &fakeBackends{release: make(chan struct{})}
	close(backends.release)

	if !stopBackends(backends, time.Second) {
		t.Fatal("stopBackends reported a timeout for a shutdown that finished")
	}
	if got := backends.calls.Load(); got != 1 {
		t.Fatalf("Shutdown called %d times, want 1", got)
	}
}

func TestStopBackendsGivesUpAfterTimeout(t *testing.T) {
	backends := &fakeBackends{release: make(chan struct{})}
	defer close(backends.release)

	started := time.Now()
	if stopBackends(backends, 50*time.Millisecond) {
		t.Fatal("stopBackends reported success for a shutdown that never finished")
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("stopBackends waited %s, want about the 50ms timeout", elapsed)
	}
	if got := backends.calls.Load(); got != 1 {
		t.Fatalf("Shutdown called %d times, want 1", got)
	}
}
