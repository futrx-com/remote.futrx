package runner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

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
	// reserved are the variables only the platform sets, which a
	// conversation may not add; HOME always is.
	reserved []string
	// homeVariable is the manifest's home variable, which a conversation
	// may set only to one of its private folders.
	homeVariable string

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
// ends: Start, then Decode for every line and, for an adapter.Pusher, every
// pushed Output, writing what each returns and closing the input when one
// asks. An adapter.ProtocolEnvironment's variables are added to the
// command's; one the platform owns is refused. When ctx ends, the CLI is
// asked to stop with SIGTERM, which lxc forwards into a container, and its
// process group is killed after a short grace; Converse then returns ctx's
// error. After the output ends the CLI gets a short grace to exit before
// its process group is stopped. A CLI that stops reading its input gets no
// more writes, but what it prints still reaches the protocol. A CLI that
// exits with a failure before the protocol closed its input returns
// ErrConversationEnded with the tail of its standard error.
func (m *Machine) Converse(ctx context.Context, protocol adapter.Protocol, args ...string) error {
	target := m.target
	if environmental, ok := protocol.(adapter.ProtocolEnvironment); ok {
		extra := environmental.Environment()
		if err := m.checkEnvironment(extra); err != nil {
			return err
		}
		target = withEnvironment(target, extra)
	}
	// The command outlives ctx by the grace, so the CLI can stop cleanly.
	running, kill := context.WithCancel(context.WithoutCancel(ctx))
	defer kill()
	cmd := target.Command(running, m.binary, args...)
	started := make(chan int, 1)
	stopWatching := context.AfterFunc(ctx, func() {
		select {
		case pid := <-started:
			_ = syscall.Kill(-pid, syscall.SIGTERM)
			time.AfterFunc(converseGrace, kill)
		default:
			kill()
		}
	})
	defer stopWatching()
	inputClosed := false
	stderr, err := harnessruntime.Converse(running, cmd, converseGrace, func(stdin io.Writer, stdout io.Reader) error {
		started <- cmd.Process.Pid
		var talkErr error
		inputClosed, talkErr = converse(protocol, stdin, stdout)
		return talkErr
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if state := cmd.ProcessState; err == nil && !inputClosed && state != nil && state.Exited() && !state.Success() {
		err = fmt.Errorf("%w: %s", ErrConversationEnded, state)
	}
	if err != nil && stderr != "" {
		return fmt.Errorf("%w: %s", err, tail([]byte(stderr)))
	}
	return err
}

// ReadFile returns the file at name from byte offset on, reading only that
// part of it.
func (m *Machine) ReadFile(ctx context.Context, name string, offset int64) ([]byte, error) {
	resolved, err := m.locate(ctx, name, false)
	if err != nil {
		return nil, err
	}
	if offset <= 0 {
		return m.target.Read(ctx, resolved)
	}
	var content []byte
	if m.target.Container == nil {
		content, err = readFrom(resolved, offset)
	} else {
		content, err = m.target.Command(ctx, "tail", "-c", "+"+strconv.FormatInt(offset+1, 10), "--", resolved).Output()
	}
	if err != nil || len(content) == 0 {
		return nil, err
	}
	return content, nil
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

// Link creates a symbolic link at link, inside a private folder still open,
// to target, an existing path inside the home, and creates link's missing
// parent folders. The folders are created only below an existing one that
// lies inside the private folder, so nothing is made elsewhere. A link
// elsewhere, or a target that resolves outside the home, returns
// adapter.ErrOutsideHome; an existing link is an error.
func (m *Machine) Link(ctx context.Context, target, link string) error {
	resolvedTarget, err := m.locate(ctx, target, false)
	if err != nil {
		return err
	}
	if !m.inHome(ctx, resolvedTarget) || !filepath.IsAbs(link) {
		return adapter.ErrOutsideHome
	}
	full := filepath.Clean(link)
	parent := filepath.Dir(full)
	existing := parent
	for {
		resolved, err := m.target.Resolve(ctx, existing)
		if err == nil {
			if !m.inPrivateDir(ctx, filepath.Join(existing, "entry"), resolved) {
				return adapter.ErrOutsideHome
			}
			break
		}
		if up := filepath.Dir(existing); up != existing {
			existing = up
			continue
		}
		return adapter.ErrOutsideHome
	}
	if m.target.Container == nil {
		err = os.MkdirAll(parent, 0o700)
	} else {
		err = m.target.Command(ctx, "sh", "-c", `umask 077 && mkdir -p -- "$1"`, "make-private-folder", parent).Run()
	}
	if err != nil {
		return err
	}
	resolvedParent, err := m.target.Resolve(ctx, parent)
	if err != nil {
		return err
	}
	if !m.inPrivateDir(ctx, full, resolvedParent) {
		return adapter.ErrOutsideHome
	}
	at := filepath.Join(resolvedParent, filepath.Base(full))
	if m.target.Container == nil {
		return os.Symlink(resolvedTarget, at)
	}
	return m.target.Command(ctx, "sh", "-c", `[ ! -e "$2" ] && [ ! -L "$2" ] && ln -s -- "$1" "$2"`, "link-into-private-folder", resolvedTarget, at).Run()
}

// WriteFile writes data, readable by its owner only, to the file at name
// inside a folder from PrivateDir. A name anywhere else, or one that is a
// link, returns adapter.ErrOutsideHome.
func (m *Machine) WriteFile(ctx context.Context, name string, data []byte) error {
	if !filepath.IsAbs(name) {
		return adapter.ErrOutsideHome
	}
	full := filepath.Clean(name)
	parent, err := m.target.Resolve(ctx, filepath.Dir(full))
	if err != nil {
		return err
	}
	if !m.inPrivateDir(ctx, full, parent) {
		return adapter.ErrOutsideHome
	}
	target := filepath.Join(parent, filepath.Base(full))
	if m.target.Container == nil {
		file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			return err
		}
		if _, err := file.Write(data); err != nil {
			_ = file.Close()
			return err
		}
		return file.Close()
	}
	write := m.target.Command(ctx, "sh", "-c", `umask 077 && [ ! -L "$1" ] && cat > "$1"`, "write-private-file", target)
	write.Stdin = bytes.NewReader(data)
	return write.Run()
}

// Fetch GETs rawURL from inside the machine with curl, which reads headers
// from its input so they never reach a command line, and returns the body.
// The URL must be http on the machine's loopback; a response other than 2xx
// fails with the tail of curl's message.
func (m *Machine) Fetch(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	if !loopbackHTTP(rawURL) {
		return nil, fmt.Errorf("%w: %s", adapter.ErrFetchNotLocal, rawURL)
	}
	var lines strings.Builder
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		value := headers[name]
		if name == "" || strings.ContainsAny(name, ": \r\n") || strings.ContainsAny(value, "\r\n") {
			return nil, fmt.Errorf("%w: %q", ErrInvalidHeader, name)
		}
		lines.WriteString(name + ": " + value + "\n")
	}
	cmd := m.target.Command(ctx, "curl", "--disable", "--noproxy", "*", "--proto", "=http",
		"--fail", "--silent", "--show-error", "--header", "@-", rawURL)
	cmd.Stdin = strings.NewReader(lines.String())
	output, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return nil, fmt.Errorf("%w: %s", err, tail(exit.Stderr))
	}
	return output, err
}

// checkEnvironment returns adapter.ErrInvalidManifest when entries hold one
// that is not NAME=value or sets a variable the platform owns, except the
// home variable set to a private folder still open.
func (m *Machine) checkEnvironment(entries []string) error {
	for _, entry := range entries {
		name, value, ok := strings.Cut(entry, "=")
		if ok && name != "" && name == m.homeVariable && m.isPrivateDir(value) {
			continue
		}
		if !ok || name == "" || strings.ContainsAny(name, " \t\x00") || name == "HOME" || slices.Contains(m.reserved, name) {
			return fmt.Errorf("%w: a conversation may not set %q", adapter.ErrInvalidManifest, name)
		}
	}
	return nil
}

// reserve records the variables only the platform sets for method's
// commands, and the manifest's home variable.
func (m *Machine) reserve(manifest adapter.Manifest, method adapter.SignInMethod) {
	m.reserved = reservedVariables(manifest, method)
	m.homeVariable = manifest.Home.EnvVar
}

// isPrivateDir reports whether dir is exactly a private folder still open.
func (m *Machine) isPrivateDir(dir string) bool {
	if !filepath.IsAbs(dir) {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Contains(m.private, filepath.Clean(dir))
}

// inHome reports whether the resolved path lies inside the resolved home,
// not the home itself.
func (m *Machine) inHome(ctx context.Context, resolved string) bool {
	home, err := m.target.Resolve(ctx, m.home)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(home, resolved)
	return err == nil && rel != "." && filepath.IsLocal(rel)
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

// inPrivateDir reports whether full, unresolved, and its resolved parent
// both lie inside a private folder still open.
func (m *Machine) inPrivateDir(ctx context.Context, full, parent string) bool {
	m.mu.Lock()
	private := slices.Clone(m.private)
	m.mu.Unlock()
	for _, root := range private {
		rel, err := filepath.Rel(root, full)
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			continue
		}
		rootResolved, err := m.target.Resolve(ctx, root)
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(rootResolved, parent); err == nil && (rel == "." || filepath.IsLocal(rel)) {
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

// withEnvironment returns target with extra added to the environment of
// every command it builds, in place of any earlier value of the same names.
func withEnvironment(target harnessruntime.Target, extra []string) harnessruntime.Target {
	var names []string
	for _, entry := range extra {
		name, _, _ := strings.Cut(entry, "=")
		names = append(names, name)
	}
	if target.Container != nil {
		spec := *target.Container
		spec.PrefixEnvironment = withoutVariables(spec.PrefixEnvironment, names)
		spec.SuffixEnvironment = append(withoutVariables(spec.SuffixEnvironment, names), extra...)
		target.Container = &spec
		return target
	}
	target.Env = append(withoutVariables(target.Env, names), extra...)
	return target
}

// readFrom returns the host file at path from byte offset on.
func readFrom(path string, offset int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(file)
}

// loopbackHTTP reports whether rawURL is an http URL, without credentials,
// on a loopback address or localhost.
func loopbackHTTP(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "http" || parsed.User != nil {
		return false
	}
	host := parsed.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// converse drives protocol over one CLI's stdin and stdout until the output
// ends: Start, then Decode for every line and, for an adapter.Pusher, every
// pushed Output, writing what each returns and closing the input when one
// asks. Lines the protocol cannot decode are skipped. A CLI that stops
// reading its input, usually because it is exiting, gets no more writes,
// but what it prints still reaches the protocol. It reports whether the
// protocol closed the input.
func converse(protocol adapter.Protocol, stdin io.Writer, stdout io.Reader) (closed bool, err error) {
	unread := false
	write := func(output adapter.Output) error {
		if closed {
			return nil
		}
		for _, data := range output.Writes {
			if unread {
				break
			}
			if _, err := stdin.Write(data); err != nil {
				unread = true
			}
		}
		if output.CloseInput {
			closed = true
			if closer, ok := stdin.(io.Closer); ok && !unread {
				return closer.Close()
			}
		}
		return nil
	}
	output, err := protocol.Start()
	if err != nil {
		return closed, err
	}
	if err := write(output); err != nil {
		return closed, err
	}
	var pushes <-chan adapter.Output
	if pusher, ok := protocol.(adapter.Pusher); ok {
		pushes = pusher.Pushes()
	}
	lines, done := make(chan []byte), make(chan struct{})
	defer close(done)
	var readErr error
	go func() {
		defer close(lines)
		reader := bufio.NewReader(stdout)
		for {
			line, err := reader.ReadBytes('\n')
			if len(line) > 0 && len(line) <= maxLineBytes {
				select {
				case lines <- trimNewline(line):
				case <-done:
					return
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					readErr = err
				}
				return
			}
		}
	}()
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				return closed, readErr
			}
			if output, err := protocol.Decode(line); err == nil {
				if err := write(output); err != nil {
					return closed, err
				}
			}
		case output, ok := <-pushes:
			if !ok {
				pushes = nil
				continue
			}
			if err := write(output); err != nil {
				return closed, err
			}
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
