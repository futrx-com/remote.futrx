package process

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

func TestInstalledLooksOnThePath(t *testing.T) {
	launcher := New(func() []string { return nil })
	if !launcher.Installed("sh") {
		t.Fatal("sh should be installed")
	}
	if launcher.Installed("remote-agent-cli-that-does-not-exist") {
		t.Fatal("a missing command reported as installed")
	}
}

// Start gives the command the server's environment as rewritten by
// Command.Env, without changing the environment it was built from.
func TestStartRunsWithTheRewrittenEnvironment(t *testing.T) {
	base := []string{"PATH=/usr/bin:/bin", "GREETING=server"}
	launcher := New(func() []string { return base })
	var output bytes.Buffer
	process, err := launcher.Start(context.Background(), auth.Command{
		Name: "sh",
		Args: []string{"-c", `echo "$GREETING $LOGIN_HOME"`},
		Env: func(env []string) []string {
			env[1] = "GREETING=login"
			return append(env, "LOGIN_HOME=/tmp/agent")
		},
	}, &output)
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Wait(); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(output.String()); got != "login /tmp/agent" {
		t.Fatalf("output = %q, want the rewritten environment", got)
	}
	if base[1] != "GREETING=server" || len(base) != 2 {
		t.Fatalf("the server's environment changed: %q", base)
	}
}

// StartTerminal runs the command on a pseudo-terminal: what it prints can be
// read, and what is written reaches its input.
func TestStartTerminalReadsAndWrites(t *testing.T) {
	launcher := New(func() []string { return []string{"PATH=/usr/bin:/bin"} })
	terminal, err := launcher.StartTerminal(context.Background(), auth.Command{
		Name: "sh",
		Args: []string{"-c", `echo ready; read code; echo "got $code"`},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()
	output := make(chan string, 1)
	go func() {
		data, _ := io.ReadAll(terminal)
		output <- string(data)
	}()
	if _, err := io.WriteString(terminal, "pasted\r"); err != nil {
		t.Fatal(err)
	}
	if err := terminal.Wait(); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-output:
		if !strings.Contains(got, "ready") || !strings.Contains(got, "got pasted") {
			t.Fatalf("terminal output = %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("terminal output never ended")
	}
}

// Ending the context stops the command.
func TestStartStopsWhenTheContextEnds(t *testing.T) {
	launcher := New(func() []string { return []string{"PATH=/usr/bin:/bin"} })
	ctx, cancel := context.WithCancel(context.Background())
	process, err := launcher.Start(ctx, auth.Command{Name: "sleep", Args: []string{"30"}}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	done := make(chan error, 1)
	go func() { done <- process.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a stopped command reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the command kept running after the context ended")
	}
}
