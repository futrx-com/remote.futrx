package updatestatus

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// dirMode keeps the run-state directory private to root.
	dirMode = 0o700
	// fileMode keeps status files private to root.
	fileMode = 0o600
)

// writePrivateFile replaces path with data through a 0600 temporary file in a
// 0700 directory, so the backend never reads a partial file.
func writePrivateFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	if err := os.Chmod(dir, dirMode); err != nil {
		return err
	}
	temporary := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	if err := os.WriteFile(temporary, data, fileMode); err != nil {
		return err
	}
	if err := os.Chmod(temporary, fileMode); err != nil {
		os.Remove(temporary)
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		os.Remove(temporary)
		return err
	}
	return nil
}
