package runtime

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Target runs native tools in the same workspace and account as the agent.
type Target struct {
	Dir       string
	Env       []string
	Container *ContainerCommandSpec
	Wrap      func(string, []string) (string, []string)
}

// Command builds, but does not start, a command running binary with args on
// the target. Wrap, when set, rewrites the command first; a container target
// then runs it through lxc exec, while a host target runs it in Dir with Env.
func (t Target) Command(ctx context.Context, binary string, args ...string) *exec.Cmd {
	if t.Wrap != nil {
		binary, args = t.Wrap(binary, args)
	}
	if t.Container != nil {
		spec := *t.Container
		spec.Binary, spec.Arguments = binary, args
		return BuildContainerCommand(ctx, spec)
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir, cmd.Env = t.Dir, t.Env
	return cmd
}

// Read returns the whole file at path on the target, using cat inside a
// container.
func (t Target) Read(ctx context.Context, path string) ([]byte, error) {
	if t.Container == nil {
		return os.ReadFile(path)
	}
	return t.Command(ctx, "cat", "--", path).Output()
}

// Size returns the size in bytes of the file at path on the target, using
// stat inside a container.
func (t Target) Size(ctx context.Context, path string) (int64, error) {
	if t.Container == nil {
		s, err := os.Stat(path)
		if err != nil {
			return 0, err
		}
		return s.Size(), nil
	}
	b, err := t.Command(ctx, "stat", "-c", "%s", "--", path).Output()
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
}

// Resolve returns path on the target with every symlink resolved. The path
// must exist.
func (t Target) Resolve(ctx context.Context, path string) (string, error) {
	if t.Container == nil {
		return filepath.EvalSymlinks(path)
	}
	b, err := t.Command(ctx, "realpath", "-e", "--", path).Output()
	return strings.TrimSuffix(string(b), "\n"), err
}

// Matches expands relative patterns under a known session root. Native session
// identifiers are validated by the adapter before they are used in patterns.
func (t Target) Matches(ctx context.Context, root, pattern string) ([]string, error) {
	if t.Container == nil {
		return filepath.Glob(filepath.Join(root, pattern))
	}
	depth := strconv.Itoa(1 + strings.Count(pattern, "/"))
	// Optional archive directories may not exist. find -print0 preserves paths
	// containing spaces and newlines.
	cmd := t.Command(ctx, "sh", "-c", `if [ -d "$1" ]; then exec find "$1" -mindepth "$2" -maxdepth "$2" -path "$1/$3" -print0; fi`, "find-session", root, depth, pattern)
	b, err := cmd.Output()
	if err != nil || len(b) == 0 {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00"), nil
}

// SessionFile resolves root and path on the target and returns the resolved
// path only when it lies strictly inside root, so a symlink cannot lead a
// native session file outside its session directory.
func (t Target) SessionFile(ctx context.Context, root, path string) (string, error) {
	root, err := t.Resolve(ctx, root)
	if err != nil {
		return "", err
	}
	path, err = t.Resolve(ctx, path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", errors.New("native session file outside its session directory")
	}
	return path, nil
}

// PrivateDir creates a new remote-handoff-* scratch directory on the target
// (in /tmp inside a container) and returns its path. Callers remove it with
// RemovePrivateDir.
func (t Target) PrivateDir(ctx context.Context) (string, error) {
	if t.Container == nil {
		return os.MkdirTemp("", "remote-handoff-")
	}
	b, err := t.Command(ctx, "mktemp", "-d", "/tmp/remote-handoff-XXXXXXXXXX").Output()
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(string(b))
	if filepath.Dir(path) != "/tmp" || !strings.HasPrefix(filepath.Base(path), "remote-handoff-") {
		return "", errors.New("unexpected handoff temporary directory")
	}
	return path, nil
}

// RemovePrivateDir removes scratch space even when the request was cancelled.
func (t Target) RemovePrivateDir(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	return t.Command(ctx, "rm", "-rf", "--", path).Run()
}

// Lines visits native JSONL records without buffering the whole transcript.
// A nonnegative end is an immutable byte boundary recorded in a native fork.
func (t Target) Lines(ctx context.Context, path string, end int64, visit func([]byte) (bool, error)) error {
	if t.Container == nil {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		var reader io.Reader = f
		if end >= 0 {
			reader = io.LimitReader(f, end)
		}
		_, err = visitLines(ctx, reader, end, visit)
		return err
	}
	if end >= 0 {
		return t.commandLines(ctx, end, visit, "head", "-c", strconv.FormatInt(end, 10), "--", path)
	}
	return t.commandLines(ctx, end, visit, "cat", "--", path)
}

// Follow uses a single tail process in the writer's workspace. In particular a
// long-running native compaction needs only one LXD connection to its journal.
func (t Target) Follow(ctx context.Context, path string, offset int64, visit func([]byte) (bool, error)) error {
	var found bool
	err := t.commandLines(ctx, -1, func(line []byte) (bool, error) {
		if line[len(line)-1] != '\n' {
			return false, io.ErrUnexpectedEOF
		}
		var err error
		found, err = visit(line)
		return found, err
	}, "tail", "-f", "-c", "+"+strconv.FormatInt(offset+1, 10), path)
	if err == nil && !found {
		return io.ErrUnexpectedEOF
	}
	return err
}

// commandLines runs binary on the target and passes its stdout to visitLines,
// stopping the command once visit is done or reading fails. It returns the
// context's error after cancellation, the read error after an early stop, and
// the command's exit error otherwise.
func (t Target) commandLines(ctx context.Context, end int64, visit func([]byte) (bool, error), binary string, args ...string) error {
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := t.Command(streamCtx, binary, args...)
	TerminateOnCancel(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	stopped, readErr := visitLines(ctx, out, end, visit)
	if stopped || readErr != nil {
		cancel()
		out.Close()
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if stopped || readErr != nil {
		return readErr
	}
	return waitErr
}

// visitLines passes each line of stream, newline included, to visit until
// visit reports done or fails, and returns that result. With a nonnegative
// end the stream must stop exactly at byte end after a complete line;
// otherwise a final unterminated line is visited too. ctx is checked before
// every line.
func visitLines(ctx context.Context, stream io.Reader, end int64, visit func([]byte) (bool, error)) (bool, error) {
	reader := bufio.NewReader(stream)
	var offset int64
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		line, err := reader.ReadBytes('\n')
		offset += int64(len(line))
		if err != nil && err != io.EOF {
			return false, err
		}
		if err == io.EOF && end >= 0 && (len(line) > 0 || offset != end) {
			return false, errors.New("invalid native record byte boundary")
		}
		if len(line) > 0 {
			done, e := visit(line)
			if done || e != nil {
				return done, e
			}
		}
		if err == io.EOF {
			return false, nil
		}
	}
}

// ContainerName returns the project container the target runs in, or "" for
// the host.
func (t Target) ContainerName() string {
	if t.Container == nil {
		return ""
	}
	return t.Container.ContainerName
}

// TerminateOnCancel lets the native process exit on SIGTERM, including when
// LXD forwards the signal into a workspace.
func TerminateOnCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
}
