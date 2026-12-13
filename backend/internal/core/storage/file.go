// Package storage is the file plumbing every feature's storage layer shares.
// It holds no feature's rules or file layout.
package storage

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ReplaceFile writes data to path with the given mode. See ReplaceFileWith.
func ReplaceFile(path string, data []byte, perm os.FileMode) error {
	return ReplaceFileWith(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// ReplaceFileWith replaces path with what write produces, such as a stream
// of JSON lines. It writes a temporary file in the same folder, flushes it to
// disk, and renames it over path, so readers and crashes only ever see the old
// file or the complete new one. The temporary file is removed if anything
// fails. The folder must exist. A crash can still undo the rename itself;
// call SyncDir on the folder afterwards when the new file must survive one.
func ReplaceFileWith(path string, perm os.FileMode, write func(io.Writer) error) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()

	if err = tmp.Chmod(perm); err != nil {
		return fmt.Errorf("set file mode: %w", err)
	}
	buffered := bufio.NewWriter(tmp)
	if err = write(buffered); err != nil {
		return err
	}
	if err = buffered.Flush(); err != nil {
		return fmt.Errorf("write temporary file: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("flush temporary file: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close temporary file: %w", err)
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	return nil
}

// SyncDir flushes the folder at path to disk, so files just created, renamed,
// or removed in it stay that way after a crash.
func SyncDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open folder to sync: %w", err)
	}
	if err := errors.Join(dir.Sync(), dir.Close()); err != nil {
		return fmt.Errorf("sync %s: %w", filepath.Base(path), err)
	}
	return nil
}
