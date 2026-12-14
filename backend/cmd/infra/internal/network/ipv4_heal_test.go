package network

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

func TestIPv4HealReconfiguresOnlyStrandedContainers(t *testing.T) {
	now := time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC)
	proc := t.TempDir()
	for pid, started := range map[string]time.Time{"100": now.Add(-10 * time.Minute), "200": now.Add(-30 * time.Second)} {
		dir := filepath.Join(proc, pid)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, started, started); err != nil {
			t.Fatal(err)
		}
	}

	runner := hosttest.New(t)
	runner.On("lxc list -c ns4 --format csv").Return(strings.Join([]string{
		"healthy,RUNNING,10.8.0.5 (eth0)",
		"stranded,RUNNING,",
		"booting,RUNNING,",
		"stopped,STOPPED,",
		"nopid,RUNNING,",
		"broken,RUNNING,",
		"",
	}, "\n"))
	runner.On("lxc info stranded").Return("Name: stranded\nPID: 100\n")
	runner.On("lxc info booting").Return("Name: booting\nPID: 200\n")
	runner.On("lxc info nopid").Fail(1, "error")
	runner.On("lxc info broken").Return("PID: 999\n")
	runner.On("lxc exec stranded -- networkctl reconfigure eth0")
	runner.On("lxc exec nopid -- networkctl reconfigure eth0")
	runner.On("lxc exec broken -- networkctl reconfigure eth0").Fail(1, "exec failed")

	var out bytes.Buffer
	heal := IPv4Heal{Runner: runner, Now: func() time.Time { return now }, ProcDir: proc, Grace: 90 * time.Second, Out: &out}
	err := heal.Sweep(context.Background())
	if err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("Sweep error = %v; want the broken container reported", err)
	}
	for _, name := range []string{"stranded", "nopid", "broken"} {
		if !runner.Ran("lxc exec " + name + " ") {
			t.Errorf("%s was not reconfigured", name)
		}
		if !strings.Contains(out.String(), "container "+name+" RUNNING with no IPv4 — reconfiguring eth0\n") {
			t.Errorf("no log line for %s:\n%s", name, out.String())
		}
	}
	for _, name := range []string{"healthy", "booting", "stopped"} {
		if runner.Ran("lxc exec " + name + " ") {
			t.Errorf("%s was reconfigured", name)
		}
	}
}

func TestIPv4HealListFailure(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("lxc list").Fail(1, "lxd unavailable")
	if err := NewIPv4Heal(runner, &bytes.Buffer{}).Sweep(context.Background()); err == nil {
		t.Fatal("expected the listing failure")
	}
}
