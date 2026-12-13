package storage

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
)

// Uploads is the folder unfinished uploads are kept in, DATA_DIR/uploads/tmp:
// tus writes each upload's chunks there as its ID, with an ID.info sidecar.
// It moves a finished upload into a chat's uploads folder, owned by root
// inside the container.
type Uploads struct {
	dir string
}

// NewUploads creates the upload folder under dataDir if it is missing.
func NewUploads(dataDir string) (*Uploads, error) {
	dir := filepath.Join(dataDir, filepath.FromSlash(workspacefiles.ChunkDir))
	if err := os.MkdirAll(dir, workspacefiles.ChunkDirMode); err != nil {
		return nil, fmt.Errorf("create upload tmp: %w", err)
	}
	return &Uploads{dir: dir}, nil
}

// Dir is the upload folder.
func (u *Uploads) Dir() string {
	return u.dir
}

// Move puts finished upload id into dir as name and returns its path. It
// creates dir, owned by root inside the container and holding a
// self-ignoring .gitignore so uploads never pollute the workspace repository.
// It never overwrites: an existing name wraps workspacefiles.ErrUploadExists.
// The file is renamed when the upload folder and dir share a filesystem and
// copied otherwise, then made world-readable and handed to root inside the
// container; a failed ownership change is only logged.
func (u *Uploads) Move(id, dir, name string) (string, error) {
	if err := os.MkdirAll(dir, workspacefiles.UploadDirMode); err != nil {
		return "", fmt.Errorf("create uploads dir %s: %w", dir, err)
	}
	_ = os.Chown(dir, workspacefiles.ContainerRootUID, workspacefiles.ContainerRootUID)
	ensureUploadsGitignore(dir)

	src := filepath.Join(u.dir, id)
	dest := filepath.Join(dir, name)

	// The browser disables uploading a name the workspace already has, but
	// races are possible.
	if _, err := os.Stat(dest); err == nil {
		return "", fmt.Errorf("%w: %s", workspacefiles.ErrUploadExists, dest)
	}

	if err := os.Rename(src, dest); err != nil {
		if err := copyAndRemove(src, dest); err != nil {
			return "", fmt.Errorf("move upload: %w", err)
		}
	}

	if err := os.Chmod(dest, workspacefiles.UploadFileMode); err != nil {
		return "", fmt.Errorf("chmod: %w", err)
	}
	if err := os.Chown(dest, workspacefiles.ContainerRootUID, workspacefiles.ContainerRootUID); err != nil {
		// The file is there, owned by host root; the container's root may
		// still read it depending on the idmap mode.
		log.Printf("upload[%s] chown %s: %v", id, dest, err)
	}

	_ = os.Remove(src + workspacefiles.InfoSuffix)
	return dest, nil
}

// Write puts data into dir as name, the way Move puts an upload there, and
// returns its path. A file already there under name is kept and its path
// returned: callers name files after their content.
func (u *Uploads) Write(dir, name string, data []byte) (string, error) {
	if name == "" || filepath.Base(name) != name {
		return "", fmt.Errorf("invalid file name %q", name)
	}
	if err := os.MkdirAll(dir, workspacefiles.UploadDirMode); err != nil {
		return "", fmt.Errorf("create uploads dir %s: %w", dir, err)
	}
	_ = os.Chown(dir, workspacefiles.ContainerRootUID, workspacefiles.ContainerRootUID)
	ensureUploadsGitignore(dir)
	dest := filepath.Join(dir, name)
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, workspacefiles.UploadFileMode)
	if errors.Is(err, os.ErrExist) {
		return dest, nil
	}
	if err != nil {
		return "", err
	}
	if _, err := out.Write(data); err != nil {
		out.Close()
		os.Remove(dest)
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	if err := os.Chown(dest, workspacefiles.ContainerRootUID, workspacefiles.ContainerRootUID); err != nil {
		log.Printf("uploads write %s chown: %v", dest, err)
	}
	return dest, nil
}

// Discard removes upload id's chunks and sidecar. An ID that is not a plain
// name is ignored, so it cannot reach outside the upload folder.
func (u *Uploads) Discard(id string) {
	if id == "" || filepath.Base(id) != id {
		return
	}
	src := filepath.Join(u.dir, id)
	for _, path := range []string{src, src + workspacefiles.InfoSuffix} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("upload[%s] discard %s: %v", id, path, err)
		}
	}
}

// ensureUploadsGitignore writes the self-ignoring .gitignore into dir unless
// one is there, owned by root inside the container.
func ensureUploadsGitignore(dir string) {
	p := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(p); err == nil {
		return
	}
	if err := os.WriteFile(p, []byte(workspacefiles.UploadsGitignore), workspacefiles.UploadFileMode); err != nil {
		log.Printf("uploads gitignore %s: %v", p, err)
		return
	}
	_ = os.Chown(p, workspacefiles.ContainerRootUID, workspacefiles.ContainerRootUID)
}

// copyAndRemove copies src to a new file dest and removes src. A failed copy
// removes the partial dest.
func copyAndRemove(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, workspacefiles.UploadFileMode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dest)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Remove(src)
}
