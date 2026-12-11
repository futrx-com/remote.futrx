package storage

import (
	"os"
	"path/filepath"
	"syscall"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
)

// Workspace is a workspace root opened for one file operation. It owns the
// containment boundary: the os.Root handle makes the final filesystem
// operation relative to an opened directory, so a concurrent symlink swap
// cannot redirect it outside the workspace after the path was checked.
type Workspace struct {
	root     *os.Root
	realRoot string
}

// OpenWorkspace opens the workspace at root, following symlinks in root
// itself.
func OpenWorkspace(root string) (Workspace, error) {
	cleanRoot := filepath.Clean(root)
	realRoot, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		return Workspace{}, err
	}
	rootHandle, err := os.OpenRoot(realRoot)
	if err != nil {
		return Workspace{}, err
	}
	return Workspace{root: rootHandle, realRoot: realRoot}, nil
}

// Close releases the workspace handle.
func (w Workspace) Close() {
	_ = w.root.Close()
}

// Resolve joins relative under the workspace, collapses traversal, then
// resolves symlinks and returns the result as a name relative to the
// workspace. The final open still goes through the os.Root, which enforces
// containment if the path changes after this resolution. Resolving here keeps
// absolute symlinks whose targets stay inside the workspace working, which
// os.Root refuses to follow directly. A path that leaves the workspace wraps
// workspacefiles.ErrPathEscapesWorkspace.
func (w Workspace) Resolve(relative string) (string, error) {
	rel := filepath.Join(string(filepath.Separator), filepath.FromSlash(relative))
	target := filepath.Join(w.realRoot, rel)
	if !service.Contains(target, w.realRoot) {
		return "", workspacefiles.ErrPathEscapesWorkspace
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	if !service.Contains(resolved, w.realRoot) {
		return "", workspacefiles.ErrPathEscapesWorkspace
	}
	resolvedRelative, err := filepath.Rel(w.realRoot, resolved)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(resolvedRelative), nil
}

// OpenRegular opens name, as Resolve returned it, for reading. It checks
// before opening so it never touches a known special file, then opens
// nonblocking and checks the opened descriptor, which closes the race where a
// regular file is swapped for a FIFO or device in between. Anything but a
// regular file is workspacefiles.ErrNotRegularFile.
func (w Workspace) OpenRegular(name string) (*os.File, os.FileInfo, error) {
	info, err := w.root.Stat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, workspacefiles.ErrNotRegularFile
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
		return nil, nil, workspacefiles.ErrNotRegularFile
	}
	return file, openedInfo, nil
}
