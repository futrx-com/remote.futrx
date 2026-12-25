package hostfs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	workspaceInstructionsFile = "AGENTS.md"
	workspaceSetupFile        = "setup.sh"
	// workspaceSetupLimit is far above the size of any real setup script.
	workspaceSetupLimit = 1 << 20
)

var errNotRegularFile = errors.New("not a regular file")

// secureWorkspace owns the workspace containment boundary for one read. The
// os.Root handle makes the final filesystem operation relative to an opened
// directory, so a concurrent symlink swap cannot redirect it outside the
// workspace.
type secureWorkspace struct {
	root     *os.Root
	realRoot string
}

// ReadWorkspaceInstructions reads the editable rules for one project turn.
func ReadWorkspaceInstructions(path string) (string, error) {
	return readWorkspaceFile(path, workspaceInstructionsFile, math.MaxInt64)
}

// ReadWorkspaceSetup reads a project's setup script. One of an unusual size is
// an error, because an agent can make it as large as the disk.
func ReadWorkspaceSetup(path string) (string, error) {
	return readWorkspaceFile(path, workspaceSetupFile, workspaceSetupLimit)
}

// readWorkspaceFile reads name in the workspace at path, or nothing when it is
// absent. A file larger than limit bytes is an error.
func readWorkspaceFile(path, name string, limit int64) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("invalid workspace root %q", path)
	}
	workspace, err := newSecureWorkspace(path)
	if err != nil {
		return "", err
	}
	defer workspace.close()
	// Resolve relative to the project root even if the user replaces the file
	// with a symlink during the read.
	file, _, err := workspace.openRegular(name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	var contents strings.Builder
	if _, err := io.CopyN(&contents, file, limit); err != nil {
		if errors.Is(err, io.EOF) {
			return contents.String(), nil
		}
		return "", err
	}
	return "", fmt.Errorf("%s has %d bytes or more", name, limit)
}

func newSecureWorkspace(root string) (secureWorkspace, error) {
	cleanRoot := filepath.Clean(root)
	realRoot, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		return secureWorkspace{}, err
	}
	rootHandle, err := os.OpenRoot(realRoot)
	if err != nil {
		return secureWorkspace{}, err
	}
	return secureWorkspace{root: rootHandle, realRoot: realRoot}, nil
}

func (w secureWorkspace) close() {
	_ = w.root.Close()
}

// openRegular checks before opening to avoid touching known special files, then
// opens nonblocking and verifies the resulting descriptor. The second check
// closes the race where a regular path is swapped for a FIFO or device between
// Stat and OpenFile.
func (w secureWorkspace) openRegular(name string) (*os.File, os.FileInfo, error) {
	info, err := w.root.Stat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errNotRegularFile
	}

	file, err := w.root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	openedInfo, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	if !openedInfo.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, errNotRegularFile
	}
	return file, openedInfo, nil
}
