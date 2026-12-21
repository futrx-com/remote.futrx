package network

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// fakeIPTables models a firewall with or without Docker.
type fakeIPTables struct {
	policy      string
	dockerUser  bool
	insertFails bool
	rules       map[string]bool
}

// install scripts iptables on r against the fake state.
func (f *fakeIPTables) install(r *hosttest.Runner) {
	r.On("iptables").Do(func(c host.Command) (string, error) {
		fail := &host.ExitError{Command: c.String(), Code: 1}
		args := c.Args
		switch args[0] {
		case "-S":
			switch args[1] {
			case "FORWARD":
				return "-P FORWARD " + f.policy + "\n-A FORWARD -j DOCKER-USER\n", nil
			case "DOCKER-USER":
				if !f.dockerUser {
					return "", fail
				}
				return "-N DOCKER-USER\n", nil
			}
		case "-C":
			if f.rules[strings.Join(args[1:4], " ")] {
				return "", nil
			}
			return "", fail
		case "-I":
			if f.insertFails {
				return "", fail
			}
			f.rules[strings.Join(args[1:4], " ")] = true
			return "", nil
		}
		return "", fail
	})
}

// newForwarding returns a Forwarding on a fake firewall.
func newForwarding(t *testing.T, policy string, dockerUser bool) (Forwarding, *fakeIPTables) {
	t.Helper()
	runner := hosttest.New(t)
	state := &fakeIPTables{policy: policy, dockerUser: dockerUser, rules: map[string]bool{}}
	state.install(runner)
	return Forwarding{Runner: runner}, state
}

func TestForwardingWithDockerUsesDockerUserAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	forwarding, _ := newForwarding(t, "DROP", true)
	if !forwarding.Needed(ctx) {
		t.Fatal("expected work to be needed with FORWARD DROP")
	}
	if chain := forwarding.Chain(ctx); chain != "DOCKER-USER" {
		t.Fatalf("chain = %q, want DOCKER-USER", chain)
	}
	added, err := forwarding.Ensure(ctx, "lxdbr0")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"DOCKER-USER -i lxdbr0", "DOCKER-USER -o lxdbr0"}
	if !reflect.DeepEqual(added, want) {
		t.Fatalf("added = %q, want %q", added, want)
	}
	// Re-running must be silent and must not stack duplicate rules.
	added, err = forwarding.Ensure(ctx, "lxdbr0")
	if err != nil || len(added) != 0 {
		t.Fatalf("second ensure = %q, %v; want no changes", added, err)
	}
}

func TestForwardingUnrestrictedHostWithoutDocker(t *testing.T) {
	ctx := context.Background()
	forwarding, state := newForwarding(t, "ACCEPT", false)
	if forwarding.Needed(ctx) {
		t.Fatal("expected no work on an unrestricted host without Docker")
	}
	if chain := forwarding.Chain(ctx); chain != "FORWARD" {
		t.Fatalf("chain = %q, want FORWARD", chain)
	}
	if err := forwarding.Apply(ctx, "lxdbr0"); err != nil {
		t.Fatal(err)
	}
	if len(state.rules) != 0 {
		t.Fatalf("Apply added rules on an unrestricted host: %v", state.rules)
	}
}

func TestForwardingDropWithoutDockerUsesForward(t *testing.T) {
	ctx := context.Background()
	forwarding, _ := newForwarding(t, "DROP", false)
	if !forwarding.Needed(ctx) {
		t.Fatal("expected work with FORWARD DROP and no Docker")
	}
	added, err := forwarding.Ensure(ctx, "lxdbr0")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) == 0 || added[0] != "FORWARD -i lxdbr0" {
		t.Fatalf("added = %q, want the rule in FORWARD", added)
	}
}

func TestForwardingRefusedInsertFails(t *testing.T) {
	forwarding, state := newForwarding(t, "DROP", true)
	state.insertFails = true
	if _, err := forwarding.Ensure(context.Background(), "lxdbr0"); err == nil {
		t.Fatal("expected an error when the rule could not be added")
	}
	if err := forwarding.Apply(context.Background(), "lxdbr0"); err == nil {
		t.Fatal("expected Apply to surface the refused insert")
	}
}

func TestForwardingEmptyBridgeFails(t *testing.T) {
	forwarding, _ := newForwarding(t, "DROP", true)
	if _, err := forwarding.Ensure(context.Background(), ""); err == nil {
		t.Fatal("expected an error for an empty bridge name")
	}
}
