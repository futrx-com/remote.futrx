package runner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// Machine is the adapter.Machine of one place a CLI runs: a runtime.Target,
// the host or a project container, built with the login's environment, and
// the login's CLI home. It adds the path rule adapters rely on: relative
// paths are inside the home, and nothing outside the home or a folder from
// PrivateDir is read or removed, after resolving links.
type Machine struct {
	target  harnessruntime.Target
	binary  string
	home    string
	workDir string

	mu      sync.Mutex
	private []string
}

var _ adapter.Machine = (*Machine)(nil)

// NewMachine returns the Machine that runs binary on target with the CLI
// home home, starting commands in workDir, both as the CLI sees them.
func NewMachine(target harnessruntime.Target, binary, home, workDir string) *Machine {
	return &Machine{target: target, binary: binary, home: home, workDir: workDir}
}

// Home returns the CLI home as the CLI sees it.
func (m *Machine) Home() string {
	return m.home
}

// WorkDir returns the folder commands start in.
func (m *Machine) WorkDir() string {
	return m.workDir
}

// Output runs the CLI with args and closed input, and returns its standard
// output. A failure carries the tail of its standard error.
func (m *Machine) Output(ctx context.Context, args ...string) ([]byte, error) {
	output, err := m.target.Command(ctx, m.binary, args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return output, fmt.Errorf("%w: %s", err, tail(exit.Stderr))
	}
	return output, err
}

// CombinedOutput runs the CLI with args and closed input, and returns its
// standard output and error together.
func (m *Machine) CombinedOutput(ctx context.Context, args ...string) ([]byte, error) {
	return m.target.Command(ctx, m.binary, args...).CombinedOutput()
}

// Converse runs the CLI with args and drives protocol until the CLI's output
// ends: Start, then Decode for every line, writing what each returns and
// closing the input when one asks. After the output ends the CLI gets a
// short grace to exit before its process group is stopped.
func (m *Machine) Converse(ctx context.Context, protocol adapter.Protocol, args ...string) error {
	cmd := m.target.Command(ctx, m.binary, args...)
	stderr, err := harnessruntime.Converse(ctx, cmd, converseGrace, func(stdin io.Writer, stdout io.Reader) error {
		return converse(protocol, stdin, stdout)
	})
	if err != nil && stderr != "" {
		return fmt.Errorf("%w: %s", err, tail([]byte(stderr)))
	}
	return err
}

// ReadFile returns the file at name from byte offset on.
func (m *Machine) ReadFile(ctx context.Context, name string, offset int64) ([]byte, error) {
	resolved, err := m.locate(ctx, name, false)
	if err != nil {
		return nil, err
	}
	content, err := m.target.Read(ctx, resolved)
	if err != nil {
		return nil, err
	}
	if offset >= int64(len(content)) {
		return nil, nil
	}
	return content[max(offset, 0):], nil
}

// Glob returns the files under the CLI home matching pattern, relative to
// the home and sorted. A pattern leaving the home returns
// adapter.ErrOutsideHome.
func (m *Machine) Glob(ctx context.Context, pattern string) ([]string, error) {
	if !filepath.IsLocal(pattern) {
		return nil, adapter.ErrOutsideHome
	}
	matches, err := m.target.Matches(ctx, m.home, pattern)
	if err != nil {
		return nil, err
	}
	relative := make([]string, 0, len(matches))
	for _, match := range matches {
		name, err := filepath.Rel(m.home, match)
		if err != nil || !filepath.IsLocal(name) {
			continue
		}
		relative = append(relative, name)
	}
	slices.Sort(relative)
	return relative, nil
}

// Remove deletes the file at name. A missing file or folder is not an error;
// a file outside the home and private folders returns
// adapter.ErrOutsideHome.
func (m *Machine) Remove(ctx context.Context, name string) error {
	full, err := m.full(name)
	if err != nil {
		return err
	}
	base := filepath.Base(full)
	if base == "." || base == ".." || base == string(filepath.Separator) {
		return adapter.ErrOutsideHome
	}
	if !m.allowed(full) {
		return adapter.ErrOutsideHome
	}
	parent, err := m.target.Resolve(ctx, filepath.Dir(full))
	if err != nil {
		return nil
	}
	if !m.contains(ctx, parent, true) {
		return adapter.ErrOutsideHome
	}
	target := filepath.Join(parent, base)
	if m.target.Container == nil {
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return m.target.Command(ctx, "rm", "-f", "--", target).Run()
}

// PrivateDir creates a folder for the caller alone and returns its path and
// a function that removes it.
func (m *Machine) PrivateDir(ctx context.Context) (string, func(), error) {
	dir, err := m.target.PrivateDir(ctx)
	if err != nil {
		return "", nil, err
	}
	m.mu.Lock()
	m.private = append(m.private, dir)
	m.mu.Unlock()
	remove := func() {
		_ = m.target.RemovePrivateDir(context.Background(), dir)
		m.mu.Lock()
		m.private = slices.DeleteFunc(m.private, func(kept string) bool { return kept == dir })
		m.mu.Unlock()
	}
	return dir, remove, nil
}

// locate resolves name, which must exist, and returns it when it lies inside
// the home or a private folder; with allowRoot, the root itself counts.
func (m *Machine) locate(ctx context.Context, name string, allowRoot bool) (string, error) {
	full, err := m.full(name)
	if err != nil {
		return "", err
	}
	if !m.allowed(full) {
		return "", adapter.ErrOutsideHome
	}
	resolved, err := m.target.Resolve(ctx, full)
	if err != nil {
		return "", err
	}
	if !m.contains(ctx, resolved, allowRoot) {
		return "", adapter.ErrOutsideHome
	}
	return resolved, nil
}

// full returns name as an absolute path: relative names join the home, and
// may not climb out of it.
func (m *Machine) full(name string) (string, error) {
	if filepath.IsAbs(name) {
		return filepath.Clean(name), nil
	}
	if !filepath.IsLocal(name) {
		return "", adapter.ErrOutsideHome
	}
	return filepath.Join(m.home, name), nil
}

// allowed reports whether the unresolved path full names something under
// the home or a private folder, before links are followed.
func (m *Machine) allowed(full string) bool {
	for _, root := range m.roots() {
		if rel, err := filepath.Rel(root, full); err == nil && (rel == "." || filepath.IsLocal(rel)) {
			return true
		}
	}
	return false
}

// contains reports whether the resolved path lies inside a resolved root;
// with allowRoot, a root itself counts.
func (m *Machine) contains(ctx context.Context, resolved string, allowRoot bool) bool {
	for _, root := range m.roots() {
		rootResolved, err := m.target.Resolve(ctx, root)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(rootResolved, resolved)
		if err == nil && ((rel == "." && allowRoot) || (rel != "." && filepath.IsLocal(rel))) {
			return true
		}
	}
	return false
}

// roots returns the home and the private folders still open.
func (m *Machine) roots() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string{m.home}, m.private...)
}

// converse drives protocol over one CLI's stdin and stdout until the output
// ends: Start, then Decode for every line, writing what each returns and
// closing the input when one asks. Lines the protocol cannot decode are
// skipped.
func converse(protocol adapter.Protocol, stdin io.Writer, stdout io.Reader) error {
	closed := false
	write := func(output adapter.Output) error {
		if closed {
			return nil
		}
		for _, data := range output.Writes {
			if _, err := stdin.Write(data); err != nil {
				return err
			}
		}
		if output.CloseInput {
			closed = true
			if closer, ok := stdin.(io.Closer); ok {
				return closer.Close()
			}
		}
		return nil
	}
	output, err := protocol.Start()
	if err != nil {
		return err
	}
	if err := write(output); err != nil {
		return err
	}
	reader := bufio.NewReader(stdout)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 && len(line) <= maxLineBytes {
			if output, err := protocol.Decode(trimNewline(line)); err == nil {
				if err := write(output); err != nil {
					return err
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

// trimNewline returns line without its trailing newline and carriage
// return.
func trimNewline(line []byte) []byte {
	return bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
}

// tail returns the last stderrTailBytes of data, trimmed.
func tail(data []byte) string {
	if len(data) > stderrTailBytes {
		data = data[len(data)-stderrTailBytes:]
	}
	return strings.TrimSpace(string(data))
}
