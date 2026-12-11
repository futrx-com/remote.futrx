package tests

import (
	"context"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
