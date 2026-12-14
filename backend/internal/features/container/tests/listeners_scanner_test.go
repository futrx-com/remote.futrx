package tests

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/integration/listeners"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service"
)

// listenersRunner records LXD calls and answers every one with out and err.
type listenersRunner struct {
	unavailable bool
	out         string
	err         error
	calls       [][]string
}

func (r *listenersRunner) Available() bool { return !r.unavailable }

func (r *listenersRunner) Run(_ context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, append([]string(nil), args...))
	return r.out, r.err
}

func (r *listenersRunner) RunStdin(ctx context.Context, _ io.Reader, args ...string) (string, error) {
	return r.Run(ctx, args...)
}

func TestListenersListReportsExternallyReachablePortsOncePerPort(t *testing.T) {
	runner := &listenersRunner{out: strings.Join([]string{
		`LISTEN 0      511          0.0.0.0:3000      0.0.0.0:*    users:(("node",pid=1234,fd=20))`,
		`LISTEN 0      511             [::]:3000         [::]:*    users:(("node",pid=1234,fd=21))`,
		`LISTEN 0      128             [::]:8000         [::]:*    users:(("ipv6-first",pid=7,fd=3))`,
		`LISTEN 0      128          0.0.0.0:8000      0.0.0.0:*    users:(("ipv4-second",pid=8,fd=3))`,
		`LISTEN 0      128             [::]:8080         [::]:*    users:(("python3",pid=42,fd=3),("python3",pid=43,fd=3))`,
		`LISTEN 0      4096       127.0.0.1:5432      0.0.0.0:*    users:(("postgres",pid=88,fd=5))`,
		`LISTEN 0      4096           [::1]:6379         [::]:*    users:(("redis",pid=99,fd=6))`,
		`LISTEN 0      4096   127.0.0.53%lo:53        0.0.0.0:*    users:(("systemd-resolve",pid=6,fd=14))`,
		`LISTEN 0      128                *:9000            *:*`,
		`garbage`,
		``,
	}, "\n")}

	got, err := listeners.NewScanner(runner).List(context.Background(), "project-container")
	if err != nil {
		t.Fatal(err)
	}

	wantCall := []string{"exec", "project-container", "--", "ss", "-tlnHp"}
	if len(runner.calls) != 1 || !slices.Equal(runner.calls[0], wantCall) {
		t.Fatalf("calls = %q, want one %q", runner.calls, wantCall)
	}
	want := []service.ContainerApp{
		{Port: 3000, Address: "0.0.0.0", Process: "node", PID: 1234},
		{Port: 8000, Address: "0.0.0.0", Process: "ipv4-second", PID: 8},
		{Port: 8080, Address: "::", Process: "python3", PID: 42},
		{Port: 9000, Address: "0.0.0.0"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("apps:\n got: %+v\nwant: %+v", got, want)
	}
}

func TestListenersListReportsRunnerFailures(t *testing.T) {
	runner := &listenersRunner{out: "ss: command not found", err: errors.New("exit status 127")}
	if _, err := listeners.NewScanner(runner).List(context.Background(), "project-container"); err == nil ||
		!strings.Contains(err.Error(), "ss: command not found") {
		t.Fatalf("List error = %v, want the ss failure with its output", err)
	}

	unavailable := &listenersRunner{unavailable: true}
	if _, err := listeners.NewScanner(unavailable).List(context.Background(), "project-container"); !errors.Is(err, corelxd.ErrUnavailable) {
		t.Fatalf("List error = %v, want corelxd.ErrUnavailable", err)
	}
	if len(unavailable.calls) != 0 {
		t.Fatalf("unavailable runner was called: %q", unavailable.calls)
	}
}
