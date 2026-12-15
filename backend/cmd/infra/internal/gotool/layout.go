package gotool

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// layout is where a toolchain lives under one root (/usr/local in
// production): the tree in <root>/go, and go and gofmt symlinks in
// <root>/bin, which precedes /usr/bin on PATH and so shadows a distro Go.
// A new tree is staged and verified first; the previous tree is kept as a
// backup until the new one verifies, so an update never leaves a server
// without a working Go.
type layout struct {
	// root holds go/ and bin/.
	root string
	// version reports the Go release a go binary runs, or "".
	version func(binary string) string
	// rename moves a file or directory; tests make it fail.
	rename func(oldPath, newPath string) error
}

const (
	// stagePattern names the staging directory under the root.
	stagePattern = ".go-stage."
	// backupPattern names the directory that keeps the previous tree.
	backupPattern = ".go-backup."
)

// dir is the installed tree.
func (l layout) dir() string {
	return filepath.Join(l.root, "go")
}

// binDir holds the go and gofmt symlinks.
func (l layout) binDir() string {
	return filepath.Join(l.root, "bin")
}

// prepare creates the root and bin directories and an empty staging
// directory on the same file system as the tree.
func (l layout) prepare() (string, error) {
	if err := os.MkdirAll(l.binDir(), 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(l.root, stagePattern)
}

// stage extracts the archive downloaded from source into stage/ready and
// checks it runs release want. Official archives hold go/bin/go; GitHub
// archives hold bin/go at their root. A failure removes stage.
func (l layout) stage(downloaded archive, stage, source, want string) error {
	unpack := filepath.Join(stage, "unpack")
	err := os.MkdirAll(unpack, 0o755)
	if err == nil {
		err = downloaded.extract(unpack)
	}
	os.Remove(downloaded.path)
	if err != nil {
		os.RemoveAll(stage)
		return fmt.Errorf("Could not extract Go archive downloaded from %s: %w", source, err)
	}
	payload := ""
	switch {
	case executable(filepath.Join(unpack, "go", "bin", "go")):
		payload = filepath.Join(unpack, "go")
	case executable(filepath.Join(unpack, "bin", "go")):
		payload = unpack
	default:
		os.RemoveAll(stage)
		return errors.New("Downloaded archive does not contain a Go toolchain.")
	}
	ready := filepath.Join(stage, "ready")
	if err := l.rename(payload, ready); err != nil {
		os.RemoveAll(stage)
		return errors.New("Could not stage the downloaded Go toolchain.")
	}
	os.Remove(unpack)
	if got := l.version(filepath.Join(ready, "bin", "go")); got != want {
		os.RemoveAll(stage)
		if got == "" {
			got = "unknown"
		}
		return fmt.Errorf("Downloaded Go version %s; expected %s", got, want)
	}
	return nil
}

// install replaces the tree with stage/ready and verifies it runs release
// want, restoring the previous tree when either step fails.
func (l layout) install(stage, want string) error {
	backup := ""
	if exists(l.dir()) {
		var err error
		if backup, err = os.MkdirTemp(l.root, backupPattern); err != nil {
			os.RemoveAll(stage)
			return err
		}
		if err := l.rename(l.dir(), filepath.Join(backup, "go")); err != nil {
			os.RemoveAll(backup)
			os.RemoveAll(stage)
			return errors.New("Could not stage the existing Go installation for replacement.")
		}
	}

	if err := l.rename(filepath.Join(stage, "ready"), l.dir()); err != nil {
		var failures []error
		if backup != "" {
			if err := l.restore(backup); err != nil {
				failures = append(failures, err, fmt.Errorf("Could not install Go into %s and could not restore the previous toolchain.", l.dir()))
			}
		}
		os.RemoveAll(stage)
		return errors.Join(append(failures, fmt.Errorf("Could not install Go into %s", l.dir()))...)
	}
	if os.Remove(stage) != nil {
		os.RemoveAll(stage)
	}

	if l.version(filepath.Join(l.dir(), "bin", "go")) != want {
		if err := os.RemoveAll(l.dir()); err != nil {
			if backup != "" {
				return fmt.Errorf("Go verification failed and the invalid installation could not be removed; backup preserved at %s", filepath.Join(backup, "go"))
			}
			return errors.New("Go verification failed and the invalid installation could not be removed.")
		}
		if backup == "" {
			return errors.New("Go verification failed after install.")
		}
		if err := l.restore(backup); err != nil {
			return errors.Join(err, errors.New("Go verification failed after install and the previous toolchain could not be restored."))
		}
		return errors.New("Go verification failed after install; restored the previous toolchain.")
	}
	if backup != "" {
		os.RemoveAll(backup)
	}
	return nil
}

// link points <root>/bin/go and gofmt at the installed tree.
func (l layout) link() error {
	for _, name := range []string{"go", "gofmt"} {
		link := filepath.Join(l.binDir(), name)
		if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.Symlink(filepath.Join(l.dir(), "bin", name), link); err != nil {
			return err
		}
	}
	return nil
}

// restore moves the previous tree back from backup. It refuses to overwrite
// a tree that is still in place, and always names where the backup is.
func (l layout) restore(backup string) error {
	saved := filepath.Join(backup, "go")
	if !exists(saved) {
		return fmt.Errorf("Could not restore the previous Go toolchain; expected backup at %s", saved)
	}
	if exists(l.dir()) {
		return fmt.Errorf("Could not restore the previous Go toolchain because %s still exists; backup preserved at %s", l.dir(), saved)
	}
	if err := l.rename(saved, l.dir()); err != nil {
		return fmt.Errorf("Could not restore the previous Go toolchain; backup preserved at %s", saved)
	}
	os.Remove(backup)
	return nil
}

// exists reports whether path exists, counting a dangling symlink.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// executable reports whether path is a regular file with an execute bit.
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
