// Package hostfs prepares the host directories a project container bind-mounts.
package hostfs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// WorkspacePreparer creates and remaps host directories for unprivileged
// container bind mounts, and stages the state copied out of a container when a
// directory first becomes a mount.
type WorkspacePreparer struct {
	uid int
	gid int
}

// NewWorkspacePreparer returns a preparer that hands directories to the
// container's mapped uid and gid.
func NewWorkspacePreparer(uid, gid int) *WorkspacePreparer {
	return &WorkspacePreparer{uid: uid, gid: gid}
}

// Prepare creates path when missing and gives the whole tree to the container
// user.
func (p *WorkspacePreparer) Prepare(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return fmt.Errorf("create workspace dir: %w", err)
	}
	if err := chownRecursively(path, p.uid, p.gid); err != nil {
		return fmt.Errorf("chown workspace: %w", err)
	}
	return nil
}

// PrepareProject seeds the project root before Prepare assigns container
// ownership. Provider homes use Prepare directly.
func (p *WorkspacePreparer) PrepareProject(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(path, workspaceInstructionsFile), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err == nil {
		err = file.Close()
	}
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create workspace AGENTS.md: %w", err)
	}
	return p.Prepare(path)
}

// PreparePrivate prepares path like Prepare and then limits it to its owner,
// for directories that hold an agent's credentials and history.
func (p *WorkspacePreparer) PreparePrivate(path string) error {
	if err := p.Prepare(path); err != nil {
		return err
	}
	return os.Chmod(path, privateDirMode)
}

// Empty reports whether path is missing or holds no entries.
func (p *WorkspacePreparer) Empty(path string) (bool, error) {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

// Stage creates an empty staging directory beside path, on the same
// filesystem, so a later Install can rename into place.
func (p *WorkspacePreparer) Stage(path string) (string, error) {
	return os.MkdirTemp(filepath.Dir(path), migrationStagePattern)
}

// Install replaces the empty directory at path with the entry name inside
// staging.
func (p *WorkspacePreparer) Install(staging, name, path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("replace empty %s: %w", path, err)
	}
	if err := os.Rename(filepath.Join(staging, name), path); err != nil {
		return err
	}
	return nil
}

// Discard removes a staging directory and anything left in it.
func (p *WorkspacePreparer) Discard(staging string) error {
	return os.RemoveAll(staging)
}

// chownRecursively gives every entry under path to uid and gid without
// following symlinks out of the tree.
func chownRecursively(path string, uid, gid int) error {
	root, err := os.OpenRoot(filepath.Clean(path))
	if err != nil {
		return err
	}
	walkErr := fs.WalkDir(root.FS(), ".", func(current string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			// Browser profiles contain short-lived lock entries. A concurrent
			// browser shutdown may remove one between reading the directory and
			// visiting it; that must not prevent the workspace from launching.
			if current != "." && errors.Is(walkErr, fs.ErrNotExist) {
				return nil
			}
			return walkErr
		}

		// Root.Lchown changes the final symlink itself and resolves every parent
		// relative to the opened workspace descriptor. A concurrent directory to
		// symlink swap therefore cannot redirect ownership changes outside it.
		if err := root.Lchown(current, uid, gid); err != nil {
			if current != "." && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		return nil
	})
	return errors.Join(walkErr, root.Close())
}
