package hostfs

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"unicode/utf8"
)

const workspaceInstructionsFile = "AGENTS.md"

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

// ReadWorkspaceInstructions reads the editable rules for one project turn.
func ReadWorkspaceInstructions(path string) (string, error) {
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
	file, _, err := workspace.openRegular(workspaceInstructionsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	const maxBytes = 1 << 20
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxBytes {
		return "", fmt.Errorf("file exceeds %d bytes", maxBytes)
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", fmt.Errorf("expected UTF-8 Markdown without NUL bytes")
	}
	return string(data), nil
}
