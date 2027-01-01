package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// lockPollInterval is how often LockFile asks for a lock somebody else holds.
const lockPollInterval = 20 * time.Millisecond

// LockFile takes an exclusive lock on the file at path, which it creates when
// it is missing, and returns the function that releases it. It waits until
// ctx ends while anybody else holds the lock, in this process or another one
// of the server. A crash releases it. The folder must exist.
func LockFile(ctx context.Context, path string) (release func(), err error) {
	for {
		file, err := tryLock(path)
		if err != nil {
			return nil, err
		}
		if file != nil {
			return func() { _ = file.Close() }, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(lockPollInterval):
		}
	}
}

// tryLock returns the locked file, or nil while another holds the lock.
func tryLock(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, FileMode)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil && isFile(file, path) {
		return file, nil
	}
	_ = file.Close()
	if err == nil || errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
		return nil, nil
	}
	return nil, fmt.Errorf("lock file: %w", err)
}

// isFile reports whether path still names file. Whoever held the lock before
// may have removed it, and a lock on a removed file excludes nobody.
func isFile(file *os.File, path string) bool {
	opened, err := file.Stat()
	if err != nil {
		return false
	}
	current, err := os.Stat(path)
	return err == nil && os.SameFile(opened, current)
}
