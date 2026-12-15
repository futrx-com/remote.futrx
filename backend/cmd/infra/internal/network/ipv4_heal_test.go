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
	if err := heal.Sweep(context.Background()); err != nil {
		t.Fatalf("Sweep failed on one container's error: %v", err)
	}
	if !strings.Contains(out.String(), "container broken: could not reconfigure eth0: ") {
		t.Errorf("the broken container's failure was not logged:\n%s", out.String())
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

// TestIPv4HealListFailureSkipsTheSweep pins the shell sweep's behaviour: an
// lxc list that fails while LXD restarts or refreshes ends the run cleanly,
// so the minutely unit does not flap to failed.
func TestIPv4HealListFailureSkipsTheSweep(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("lxc list").Fail(1, "lxd unavailable")
	var out bytes.Buffer
	if err := NewIPv4Heal(runner, &out).Sweep(context.Background()); err != nil {
		t.Fatalf("a listing failure failed the sweep: %v", err)
	}
	if !strings.Contains(out.String(), "could not list containers; skipping this sweep") {
		t.Fatalf("listing failure not logged:\n%s", out.String())
	}
	if runner.Ran("lxc exec") || runner.Ran("lxc info") {
		t.Fatalf("swept without a listing: %v", runner.Calls())
	}
}

func TestIPv4HealRunReappliesForwardingBeforeTheSweep(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("iptables -S FORWARD").Return("-P FORWARD DROP\n")
	runner.On("iptables -S DOCKER-USER").Return("-N DOCKER-USER\n")
	// The inbound rule survived; Docker's restart dropped the outbound one.
	runner.On("iptables -C DOCKER-USER -i lxdbr0 -j ACCEPT")
	runner.On("iptables -C DOCKER-USER -o lxdbr0 -j ACCEPT").Fail(1, "Bad rule")
	runner.On("iptables -I DOCKER-USER -o lxdbr0 -j ACCEPT")
	runner.On("lxc list -c ns4 --format csv").Return("healthy,RUNNING,10.8.0.5 (eth0)\n")

	heal := NewIPv4Heal(runner, &bytes.Buffer{})
	heal.Bridge = "lxdbr0"
	if err := heal.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	calls := runner.Calls()
	if runner.Ran("iptables -I DOCKER-USER -i") {
		t.Errorf("duplicated an existing rule: %v", calls)
	}
	if !runner.Ran("iptables -I DOCKER-USER -o lxdbr0 -j ACCEPT") {
		t.Errorf("the missing rule was not re-added: %v", calls)
	}
	if calls[len(calls)-1] != "lxc list -c ns4 --format csv" {
		t.Errorf("forwarding was not re-applied before the sweep: %v", calls)
	}
}

func TestIPv4HealRunSweepsWhenForwardingFails(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("iptables -S FORWARD").Return("-P FORWARD DROP\n")
	runner.On("iptables -S DOCKER-USER").Fail(1, "No chain")
	runner.On("iptables -C FORWARD").Fail(1, "Bad rule")
	runner.On("iptables -I FORWARD").Fail(4, "Permission denied")
	runner.On("lxc list -c ns4 --format csv").Return("")

	var out bytes.Buffer
	heal := NewIPv4Heal(runner, &out)
	heal.Bridge = "lxdbr0"
	if err := heal.Run(context.Background()); err == nil {
		t.Fatal("a forwarding failure was not reported")
	}
	if !runner.Ran("lxc list") {
		t.Fatal("the sweep did not run after the forwarding failure")
	}
	if !strings.Contains(out.String(), "could not re-apply container forwarding for lxdbr0") {
		t.Fatalf("forwarding failure not logged:\n%s", out.String())
	}
}
