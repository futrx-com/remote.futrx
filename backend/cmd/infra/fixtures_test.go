package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// gitRunner runs git for real against temporary repositories and sends every
// other command to the scripted fake.
type gitRunner struct {
	*hosttest.Runner
}

// fakeStore is a scripted conversationStore.
type fakeStore struct {
	migrateErr  error
	rollbackErr error
	calls       []string
}

// fakeHealth is a scripted healthWaiter.
type fakeHealth struct {
	err   error
	calls int
}

// Run runs git for real and scripts the rest.
func (r gitRunner) Run(ctx context.Context, c host.Command) error {
	if c.Name == "git" {
		return host.Exec{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}.Run(ctx, c)
	}
	return r.Runner.Run(ctx, c)
}

// Output runs git for real and scripts the rest.
func (r gitRunner) Output(ctx context.Context, c host.Command) (string, error) {
	if c.Name == "git" {
		return host.Exec{}.Output(ctx, c)
	}
	return r.Runner.Output(ctx, c)
}

func (s *fakeStore) CheckCompatibility(context.Context, string, string) error {
	s.calls = append(s.calls, "check")
	return nil
}

func (s *fakeStore) Migrate(context.Context, string, string, string, string, string) error {
	s.calls = append(s.calls, "migrate")
	return s.migrateErr
}

func (s *fakeStore) RollbackSafe(context.Context, string, string, string) error {
	s.calls = append(s.calls, "rollback-safe")
	return s.rollbackErr
}

func (s *fakeStore) ClearUpgradePage() error {
	s.calls = append(s.calls, "clear")
	return nil
}

func (h *fakeHealth) Wait(context.Context, string, time.Duration, string) error {
	h.calls++
	return h.err
}

// runGit runs git in dir and returns its trimmed output.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes content to source.txt in repo, commits it, and returns the
// commit.
func commit(t *testing.T, repo, content string, tags ...string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "source.txt")
	runGit(t, repo, "commit", "--quiet", "-m", content)
	for _, tag := range tags {
		runGit(t, repo, "tag", tag)
	}
	return runGit(t, repo, "rev-parse", "HEAD")
}

// releaseCheckout creates an origin repository and an installed clone of it.
// The origin gets the commits; the clone starts at the first one.
func releaseCheckout(t *testing.T) (origin, install string) {
	t.Helper()
	root := t.TempDir()
	origin = filepath.Join(root, "origin")
	install = filepath.Join(root, "install")
	runGit(t, root, "init", "--quiet", origin)
	runGit(t, origin, "checkout", "--quiet", "-b", "main")
	return origin, install
}

// writeFile creates a file and its parents.
func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// readFile returns a file's content.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// buildOutput makes `go build ... -o <path>` create path with content.
func buildOutput(content string) func(host.Command) (string, error) {
	return func(c host.Command) (string, error) {
		for i, arg := range c.Args {
			if arg == "-o" && i+1 < len(c.Args) {
				return "", os.WriteFile(c.Args[i+1], []byte(content), 0o755)
			}
		}
		return "", nil
	}
}

// indexOf returns the position of the first call starting with prefix, or -1.
func indexOf(calls []string, prefix string) int {
	for i, call := range calls {
		if strings.HasPrefix(call, prefix) {
			return i
		}
	}
	return -1
}

// text returns what a test console buffer received.
func text(w interface{ Write([]byte) (int, error) }) string {
	return w.(*bytes.Buffer).String()
}

// testConsole returns a console writing to buffers.
func testConsole() (host.Console, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	return host.Console{Out: &out, Err: &errOut}, &out, &errOut
}
