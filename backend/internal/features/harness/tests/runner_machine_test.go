package tests

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// runnerPingProtocol writes "ping", keeps the CLI's answer, and closes the input.
type runnerPingProtocol struct {
	answer string
}

// Start writes the request.
func (p *runnerPingProtocol) Start() (adapter.Output, error) {
	return adapter.Output{Writes: [][]byte{[]byte("ping\n")}}, nil
}

// Decode keeps the answer and closes the input.
func (p *runnerPingProtocol) Decode(line []byte) (adapter.Output, error) {
	p.answer = string(line)
	return adapter.Output{CloseInput: true}, nil
}

// Send takes no input.
func (p *runnerPingProtocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// runnerNewHostMachine returns a Machine on the host whose CLI is sh, with a home
// holding a session file, a link to a file outside it, and a link to a
// folder outside it, and returns the home and the outside folder.
func runnerNewHostMachine(t *testing.T) (*runner.Machine, string, string) {
	t.Helper()
	home, outside := t.TempDir(), t.TempDir()
	write := func(name, content string) {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, "sessions", "a", "s1.jsonl"), "first\nsecond\n")
	write(filepath.Join(outside, "secret"), "do not read")
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, "linkdir")); err != nil {
		t.Fatal(err)
	}
	return runner.NewMachine(harnessruntime.Target{Dir: home}, "sh", home, home), home, outside
}

// TestMachineReadsOnlyInsideTheHome checks reading, globbing, and removing
// inside the home, and refusing every way out of it.
func TestRunnerMachineReadsOnlyInsideTheHome(t *testing.T) {
	machine, home, outside := runnerNewHostMachine(t)
	ctx := context.Background()

	content, err := machine.ReadFile(ctx, "sessions/a/s1.jsonl", 6)
	if err != nil || string(content) != "second\n" {
		t.Fatalf("ReadFile(offset 6) = %q, %v", content, err)
	}
	if content, err := machine.ReadFile(ctx, "sessions/a/s1.jsonl", 100); err != nil || len(content) != 0 {
		t.Fatalf("ReadFile(past the end) = %q, %v", content, err)
	}
	matches, err := machine.Glob(ctx, "sessions/*/s1.jsonl")
	if err != nil || !slices.Equal(matches, []string{"sessions/a/s1.jsonl"}) {
		t.Fatalf("Glob() = %q, %v", matches, err)
	}

	for _, name := range []string{"../escape", "link", "linkdir/secret", filepath.Join(outside, "secret")} {
		if _, err := machine.ReadFile(ctx, name, 0); !errors.Is(err, adapter.ErrOutsideHome) {
			t.Errorf("ReadFile(%q) = %v, want ErrOutsideHome", name, err)
		}
	}
	if _, err := machine.Glob(ctx, "../*"); !errors.Is(err, adapter.ErrOutsideHome) {
		t.Errorf("Glob(../*) = %v, want ErrOutsideHome", err)
	}
	for _, name := range []string{"linkdir/secret", filepath.Join(outside, "secret"), "../escape"} {
		if err := machine.Remove(ctx, name); !errors.Is(err, adapter.ErrOutsideHome) {
			t.Errorf("Remove(%q) = %v, want ErrOutsideHome", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "secret")); err != nil {
		t.Fatalf("the outside file was touched: %v", err)
	}

	if err := machine.Remove(ctx, "sessions/a/s1.jsonl"); err != nil {
		t.Fatalf("Remove() = %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "sessions", "a", "s1.jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the session file still exists: %v", err)
	}
	if err := machine.Remove(ctx, "sessions/a/missing.jsonl"); err != nil {
		t.Fatalf("Remove(missing) = %v, want nil", err)
	}
}

// TestMachinePrivateDir checks that a private folder can be read while open
// and is removed afterwards.
func TestRunnerMachinePrivateDir(t *testing.T) {
	machine, _, _ := runnerNewHostMachine(t)
	ctx := context.Background()
	dir, remove, err := machine.PrivateDir(ctx)
	if err != nil {
		t.Fatalf("PrivateDir() = %v", err)
	}
	receipt := filepath.Join(dir, "receipt.json")
	if err := os.WriteFile(receipt, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if content, err := machine.ReadFile(ctx, receipt, 0); err != nil || string(content) != `{"ok":true}` {
		t.Fatalf("ReadFile(receipt) = %q, %v", content, err)
	}
	remove()
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the private folder still exists: %v", err)
	}
	if _, err := machine.ReadFile(ctx, receipt, 0); err == nil {
		t.Fatal("ReadFile() succeeded after the private folder was removed")
	}
}

// TestMachineRunsTheCLI checks a one-shot command, its failure with stderr,
// and a two-way exchange driven by a protocol.
func TestRunnerMachineRunsTheCLI(t *testing.T) {
	machine, _, _ := runnerNewHostMachine(t)
	ctx := context.Background()
	if output, err := machine.Output(ctx, "-c", "echo hi"); err != nil || string(output) != "hi\n" {
		t.Fatalf("Output() = %q, %v", output, err)
	}
	if _, err := machine.Output(ctx, "-c", "echo boom >&2; exit 3"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Output(failing) = %v, want an error with its stderr", err)
	}
	protocol := &runnerPingProtocol{}
	if err := machine.Converse(ctx, protocol, "-c", `while read line; do echo "got:$line"; done`); err != nil {
		t.Fatalf("Converse() = %v", err)
	}
	if protocol.answer != "got:ping" {
		t.Fatalf("answer = %q", protocol.answer)
	}
}

// runnerPushProtocol is a two-way protocol whose caller writes on its own
// through Pushes: it reports every line on lines and asks for a token in
// its process's environment.
type runnerPushProtocol struct {
	pushes chan adapter.Output
	lines  chan string
	env    []string
}

// Start writes nothing; the caller pushes the first line.
func (p *runnerPushProtocol) Start() (adapter.Output, error) { return adapter.Output{}, nil }

// Decode reports the line.
func (p *runnerPushProtocol) Decode(line []byte) (adapter.Output, error) {
	p.lines <- string(line)
	return adapter.Output{}, nil
}

// Send takes no input.
func (p *runnerPushProtocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// Pushes returns what the caller writes.
func (p *runnerPushProtocol) Pushes() <-chan adapter.Output { return p.pushes }

// Environment returns the variables the process needs.
func (p *runnerPushProtocol) Environment() []string { return p.env }

// runnerNextLine returns the next line protocol reported.
func runnerNextLine(t *testing.T, protocol *runnerPushProtocol) string {
	t.Helper()
	select {
	case line := <-protocol.lines:
		return line
	case <-time.After(5 * time.Second):
		t.Fatal("the CLI said nothing")
		return ""
	}
}

// TestRunnerMachineConversePushes checks a conversation whose caller writes
// between lines, with a variable of its own, and closes the input to end
// it; and that a variable the platform owns is refused.
func TestRunnerMachineConversePushes(t *testing.T) {
	home := t.TempDir()
	machine := runner.NewMachine(harnessruntime.Target{Dir: home, Env: []string{"PATH=" + os.Getenv("PATH")}}, "sh", home, home)
	protocol := &runnerPushProtocol{pushes: make(chan adapter.Output), lines: make(chan string, 8), env: []string{"ACME_TOKEN=t0k"}}
	done := make(chan error, 1)
	go func() {
		done <- machine.Converse(context.Background(), protocol, "-c", `echo "token:$ACME_TOKEN"; while read line; do echo "got:$line"; done`)
	}()
	if line := runnerNextLine(t, protocol); line != "token:t0k" {
		t.Fatalf("first line = %q", line)
	}
	protocol.pushes <- adapter.Output{Writes: [][]byte{[]byte("ping\n")}}
	if line := runnerNextLine(t, protocol); line != "got:ping" {
		t.Fatalf("answer = %q", line)
	}
	protocol.pushes <- adapter.Output{CloseInput: true}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Converse() = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Converse kept going after the input closed")
	}

	refused := &runnerPushProtocol{lines: make(chan string, 1), env: []string{"HOME=/elsewhere"}}
	if err := machine.Converse(context.Background(), refused, "-c", "true"); !errors.Is(err, adapter.ErrInvalidManifest) {
		t.Fatalf("Converse(HOME) = %v, want ErrInvalidManifest", err)
	}
}

// TestRunnerMachineConverseStopsGently checks that ending the context asks
// the CLI to stop with SIGTERM before it is killed.
func TestRunnerMachineConverseStopsGently(t *testing.T) {
	home := t.TempDir()
	stopped := filepath.Join(home, "stopped")
	machine := runner.NewMachine(harnessruntime.Target{Dir: home}, "sh", home, home)
	protocol := &runnerPushProtocol{lines: make(chan string, 8)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- machine.Converse(ctx, protocol, "-c", `trap 'echo bye > "$0"; exit 0' TERM; echo ready; while :; do sleep 0.05; done`, stopped)
	}()
	if line := runnerNextLine(t, protocol); line != "ready" {
		t.Fatalf("first line = %q", line)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Converse() = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Converse kept going after its context ended")
	}
	if content, err := os.ReadFile(stopped); err != nil || string(content) != "bye\n" {
		t.Fatalf("the CLI was not asked to stop: %q, %v", content, err)
	}
}

// TestRunnerMachineFetch checks a GET from a local server with a header,
// a failing response, and the URLs and headers it refuses.
func TestRunnerMachineFetch(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl unavailable")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer t0k" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"path":"`+r.URL.RequestURI()+`"}`)
	}))
	defer server.Close()
	machine, _, _ := runnerNewHostMachine(t)
	ctx := context.Background()
	body, err := machine.Fetch(ctx, server.URL+"/api/view?agent=main", map[string]string{"Authorization": "Bearer t0k"})
	if err != nil || string(body) != `{"path":"/api/view?agent=main"}` {
		t.Fatalf("Fetch() = %q, %v", body, err)
	}
	if _, err := machine.Fetch(ctx, server.URL+"/api/view", nil); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("Fetch(no token) = %v, want the server's refusal", err)
	}
	for _, url := range []string{"http://example.com/", "https://127.0.0.1/", "http://user:pass@127.0.0.1/", "file:///etc/passwd"} {
		if _, err := machine.Fetch(ctx, url, nil); !errors.Is(err, adapter.ErrFetchNotLocal) {
			t.Errorf("Fetch(%s) = %v, want ErrFetchNotLocal", url, err)
		}
	}
	if _, err := machine.Fetch(ctx, server.URL, map[string]string{"Authorization": "Bearer x\r\nHost: evil"}); !errors.Is(err, runner.ErrInvalidHeader) {
		t.Fatalf("Fetch(split header) = %v, want ErrInvalidHeader", err)
	}
}

// TestRunnerMachineReadsFromAnOffset checks reading the end of a file.
func TestRunnerMachineReadsFromAnOffset(t *testing.T) {
	machine, _, _ := runnerNewHostMachine(t)
	ctx := context.Background()
	if content, err := machine.ReadFile(ctx, "sessions/a/s1.jsonl", 6); err != nil || string(content) != "second\n" {
		t.Fatalf("ReadFile(offset 6) = %q, %v", content, err)
	}
	if content, err := machine.ReadFile(ctx, "sessions/a/s1.jsonl", 100); err != nil || content != nil {
		t.Fatalf("ReadFile(past the end) = %q, %v", content, err)
	}
}

// TestRunnerMachineWritesOnlyInsidePrivateDirs checks that WriteFile writes
// a private file inside a folder from PrivateDir, and refuses the home, a
// closed private folder, a link, and the folder itself.
func TestRunnerMachineWritesOnlyInsidePrivateDirs(t *testing.T) {
	machine, home, outside := runnerNewHostMachine(t)
	ctx := context.Background()
	dir, remove, err := machine.PrivateDir(ctx)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "instructions.md")
	if err := machine.WriteFile(ctx, name, []byte("be brief")); err != nil {
		t.Fatalf("WriteFile() = %v", err)
	}
	info, err := os.Stat(name)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("written file = %v, %v", info, err)
	}
	if content, err := machine.ReadFile(ctx, name, 0); err != nil || string(content) != "be brief" {
		t.Fatalf("ReadFile() = %q, %v", content, err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	for _, refused := range []string{filepath.Join(home, "note"), "note", dir, filepath.Join(dir, "..", "escape")} {
		if err := machine.WriteFile(ctx, refused, []byte("x")); !errors.Is(err, adapter.ErrOutsideHome) {
			t.Errorf("WriteFile(%q) = %v, want ErrOutsideHome", refused, err)
		}
	}
	if err := machine.WriteFile(ctx, filepath.Join(dir, "link"), []byte("x")); err == nil {
		t.Error("WriteFile() followed a link")
	}
	if content, _ := os.ReadFile(filepath.Join(outside, "secret")); string(content) != "do not read" {
		t.Fatalf("the outside file was written: %q", content)
	}
	remove()
	if err := machine.WriteFile(ctx, name, []byte("late")); err == nil {
		t.Fatal("WriteFile() wrote into a removed private folder")
	}
}

// TestRunnerMachineConverseReportsACLIThatQuits checks that a CLI exiting
// with a failure before its protocol finished is an error carrying its
// stderr, while one exiting badly after the protocol closed its input is
// not.
func TestRunnerMachineConverseReportsACLIThatQuits(t *testing.T) {
	machine, _, _ := runnerNewHostMachine(t)
	ctx := context.Background()
	err := machine.Converse(ctx, &runnerPingProtocol{}, "-c", "echo 'not signed in' >&2; exit 3")
	if !errors.Is(err, runner.ErrConversationEnded) || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("Converse(quitting CLI) = %v, want ErrConversationEnded with its stderr", err)
	}
	if err := machine.Converse(ctx, &runnerPingProtocol{}, "-c", "read line; echo answer; cat >/dev/null; exit 3"); err != nil {
		t.Fatalf("Converse(CLI failing after the protocol finished) = %v", err)
	}
}

// runnerLateProtocol answers the CLI's first line with a write, which the
// CLI no longer reads, and keeps every line it prints.
type runnerLateProtocol struct {
	lines []string
}

// Start writes nothing.
func (p *runnerLateProtocol) Start() (adapter.Output, error) { return adapter.Output{}, nil }

// Decode keeps the line and answers the first one.
func (p *runnerLateProtocol) Decode(line []byte) (adapter.Output, error) {
	p.lines = append(p.lines, string(line))
	if len(p.lines) == 1 {
		return adapter.Output{Writes: [][]byte{[]byte("ignored\n")}}, nil
	}
	return adapter.Output{CloseInput: true}, nil
}

// Send takes no input.
func (p *runnerLateProtocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// TestRunnerMachineConverseKeepsReadingACLIThatStoppedReading checks that a
// CLI that closed its input still has what it prints afterwards decoded.
func TestRunnerMachineConverseKeepsReadingACLIThatStoppedReading(t *testing.T) {
	machine, _, _ := runnerNewHostMachine(t)
	protocol := &runnerLateProtocol{}
	if err := machine.Converse(context.Background(), protocol, "-c", "exec 0<&-; echo first; sleep 0.2; echo second"); err != nil {
		t.Fatalf("Converse() = %v", err)
	}
	if !slices.Equal(protocol.lines, []string{"first", "second"}) {
		t.Fatalf("lines = %q", protocol.lines)
	}
}
