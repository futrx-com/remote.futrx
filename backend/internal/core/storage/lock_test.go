package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestLockFileAdmitsOneHolderAtATime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.lock")
	var holders, most atomic.Int32
	done := make(chan error)
	for range 20 {
		go func() {
			release, err := LockFile(context.Background(), path)
			if err == nil {
				most.Store(max(most.Load(), holders.Add(1)))
				time.Sleep(time.Millisecond)
				holders.Add(-1)
				release()
			}
			done <- err
		}()
	}
	for range 20 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if most.Load() != 1 {
		t.Fatalf("%d holders at once", most.Load())
	}
}

func TestLockFileStopsWaitingAndSkipsARemovedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.lock")
	release, err := LockFile(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := LockFile(short, path); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("while it is held = %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	again, err := LockFile(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	release()
	defer again()
	if _, err := LockFile(context.Background(), filepath.Join(path, "missing", "folder")); err == nil {
		t.Fatal("locked a file in a missing folder")
	}
}
