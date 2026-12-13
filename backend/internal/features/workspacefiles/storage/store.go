// Package storage is the workspace files feature's host filesystem: reading a
// file inside a workspace without leaving it, and the folder unfinished
// uploads are kept in until they move into a chat.
package storage

import (
	"errors"
	"io"
	"os"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
)

// Store reads workspace files from the host filesystem. It never follows a
// path or symlink out of the workspace and never opens anything but a
// regular file, so a named pipe or device cannot block or leak a read.
type Store struct{}

// New returns a Store.
func New() *Store {
	return &Store{}
}

// OpenFile opens relative, a slash path, under the workspace root. It
// returns the open file, its name, and when it was last modified. A path
// outside the workspace wraps workspacefiles.ErrPathEscapesWorkspace, and
// anything but a regular file is os.ErrNotExist.
func (s *Store) OpenFile(root, relative string) (io.ReadSeekCloser, string, time.Time, error) {
	workspace, err := OpenWorkspace(root)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	defer workspace.Close()
	resolved, err := workspace.Resolve(relative)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	file, info, err := workspace.OpenRegular(resolved)
	if err != nil {
		if errors.Is(err, workspacefiles.ErrNotRegularFile) {
			return nil, "", time.Time{}, os.ErrNotExist
		}
		return nil, "", time.Time{}, err
	}
	return file, info.Name(), info.ModTime(), nil
}
