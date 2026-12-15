// Package installation handles the installed checkout's location: moving a
// pre-rename installation (/opt/remote.futrx.dev) to its canonical directory
// and reading the public hostname back from the installed systemd unit. The
// legacy service hand-off during the restart lives in the systemd package.
package installation

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Migration moves a pre-rename installation to its canonical directory
// without copying or overwriting data. A compatibility symlink at the legacy
// path keeps the legacy systemd unit runnable until the new unit has passed
// its health check.
type Migration struct {
	// Canonical is the installation directory, /opt/remote.futrx.
	Canonical string
	// Legacy is the pre-rename directory, /opt/remote.futrx.dev.
	Legacy string
	// Out receives the progress line.
	Out io.Writer
	// rename moves the installation; tests make it fail.
	rename func(oldPath, newPath string) error
	// symlink creates the compatibility link; tests make it fail.
	symlink func(target, link string) error
}

// NewMigration returns the migration of legacy to canonical, reporting to out.
func NewMigration(canonical, legacy string, out io.Writer) Migration {
	return Migration{Canonical: canonical, Legacy: legacy, Out: out, rename: os.Rename, symlink: os.Symlink}
}

// Run moves the legacy installation when there is one and reports whether it
// did. A legacy path that already links to the canonical directory, or does
// not exist, is left alone. It refuses to replace an unexpected symlink, to
// move a directory that is not a checkout, and to overwrite a canonical
// directory that is not empty; a failed link rolls the move back.
func (m Migration) Run() (bool, error) {
	info, err := os.Lstat(m.Legacy)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		canonical, canonicalErr := filepath.EvalSymlinks(m.Canonical)
		legacy, legacyErr := filepath.EvalSymlinks(m.Legacy)
		if canonicalErr == nil && legacyErr == nil && canonical == legacy {
			return false, nil
		}
		return false, fmt.Errorf("%s is a symlink to an unexpected target; refusing to replace it", m.Legacy)
	}
	if git, err := os.Stat(filepath.Join(m.Legacy, ".git")); err != nil || !git.IsDir() {
		return false, fmt.Errorf("%s exists but is not an installed git checkout; refusing to move it", m.Legacy)
	}
	if _, err := os.Lstat(m.Canonical); err == nil {
		entries, readErr := os.ReadDir(m.Canonical)
		if readErr != nil || len(entries) > 0 {
			return false, fmt.Errorf("both %s and %s exist; refusing to overwrite either install", m.Legacy, m.Canonical)
		}
		if err := os.Remove(m.Canonical); err != nil {
			return false, err
		}
	}

	fmt.Fprintf(m.Out, "==> Migrating installation from %s to %s\n", m.Legacy, m.Canonical)
	if err := m.rename(m.Legacy, m.Canonical); err != nil {
		return false, fmt.Errorf("could not move the legacy installation to %s", m.Canonical)
	}
	if err := m.symlink(m.Canonical, m.Legacy); err != nil {
		if err := m.rename(m.Canonical, m.Legacy); err != nil {
			return false, fmt.Errorf("could not create the compatibility link; rollback failed; installation remains at %s", m.Canonical)
		}
		return false, errors.New("could not create the compatibility link; rolled the installation back")
	}
	return true, nil
}
