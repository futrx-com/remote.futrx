package network

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// fakeBridge models an LXD bridge's raw.dnsmasq and its dnsmasq answers.
type fakeBridge struct {
	t          *testing.T
	state      string
	sets       int
	getFail    bool
	setFail    bool
	digFail    bool
	status     string
	aAnswer    string
	aaaaAnswer string
}

const customDNSMasq = "# operator configuration\nserver=/private.example/10.8.0.2\nhost-record=other.example,10.8.0.3"

// newFakeBridge returns a healthy bridge whose resolver answers correctly.
func newFakeBridge(t *testing.T) *fakeBridge {
	return &fakeBridge{
		t:       t,
		status:  "NOERROR",
		aAnswer: "remote.example.com. 0 IN A 10.8.0.1",
	}
}

// dns returns a BridgeDNS wired to the fake bridge without real sleeps.
func (f *fakeBridge) dns() BridgeDNS {
	runner := hosttest.New(f.t)
	runner.On("lxc").Do(func(c host.Command) (string, error) {
		fail := &host.ExitError{Command: c.String(), Code: 1}
		if len(c.Args) < 4 || c.Args[0] != "network" || c.Args[2] != "lxdbr0" || c.Args[3] != "raw.dnsmasq" {
			f.t.Errorf("unexpected lxc call: %s", c)
			return "", fail
		}
		switch c.Args[1] {
		case "get":
			if f.getFail {
				return "", fail
			}
			return f.state + "\n", nil
		case "set":
			if f.setFail {
				return "", fail
			}
			f.state = c.Args[4]
			f.sets++
			return "", nil
		}
		return "", fail
	})
	runner.On("dig").Do(func(c host.Command) (string, error) {
		if c.Args[0] != "@10.8.0.1" || c.Args[1] != "remote.example.com." {
			f.t.Errorf("wrong DNS server or hostname: %s", c)
		}
		if f.digFail {
			return "", &host.ExitError{Command: c.String(), Code: 9}
		}
		header := fmt.Sprintf(";; ->>HEADER<<- opcode: QUERY, status: %s, id: 1\n", f.status)
		switch c.Args[2] {
		case "A":
			return header + f.aAnswer + "\n", nil
		case "AAAA":
			return header + f.aaaaAnswer + "\n", nil
		}
		f.t.Errorf("unexpected query type %s", c.Args[2])
		return "", nil
	})
	return BridgeDNS{Runner: runner, Sleep: func(time.Duration) {}, Attempts: 5}
}

func TestBridgeDNSPreservesCustomSettingsAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	bridge := newFakeBridge(t)
	bridge.state = customDNSMasq
	dns := bridge.dns()
	if err := dns.Ensure(ctx, "lxdbr0", "remote.example.com", "10.8.0.1"); err != nil {
		t.Fatalf("happy path: %v", err)
	}
	expected := customDNSMasq + "\n# BEGIN remote.futrx container API DNS\nno-hosts\nhost-record=remote.example.com,10.8.0.1\n# END remote.futrx container API DNS"
	if bridge.state != expected {
		t.Fatalf("custom settings changed:\n%s", bridge.state)
	}
	if err := dns.Ensure(ctx, "lxdbr0", "remote.example.com", "10.8.0.1"); err != nil {
		t.Fatalf("idempotent run: %v", err)
	}
	if bridge.sets != 1 {
		t.Fatalf("unchanged config was reapplied (%d sets)", bridge.sets)
	}

	// A renamed host or changed bridge address replaces the old managed block.
	bridge.state = strings.Replace(bridge.state, "remote.example.com,10.8.0.1", "old.example.com,10.9.0.1", 1)
	if err := dns.Ensure(ctx, "lxdbr0", "remote.example.com", "10.8.0.1"); err != nil {
		t.Fatalf("replace old pin: %v", err)
	}
	if bridge.state != expected {
		t.Fatalf("old managed record survived:\n%s", bridge.state)
	}
}

func TestBridgeDNSEmptyConfig(t *testing.T) {
	bridge := newFakeBridge(t)
	if err := bridge.dns().Ensure(context.Background(), "lxdbr0", "remote.example.com", "10.8.0.1"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(bridge.state, "# BEGIN remote.futrx container API DNS\n") {
		t.Fatalf("managed block is not first in an empty config:\n%q", bridge.state)
	}
}

func TestBridgeDNSWrongAnswersRestorePreviousConfig(t *testing.T) {
	modes := map[string]func(*fakeBridge){
		"loopback": func(f *fakeBridge) { f.aAnswer = "remote.example.com. 0 IN A 127.0.1.1" },
		"mixed":    func(f *fakeBridge) { f.aAnswer += "\nremote.example.com. 0 IN A 127.0.1.1" },
		"public":   func(f *fakeBridge) { f.aAnswer = "remote.example.com. 0 IN A 203.0.113.1" },
		"empty":    func(f *fakeBridge) { f.aAnswer = "" },
		"ipv6":     func(f *fakeBridge) { f.aaaaAnswer = "remote.example.com. 0 IN AAAA ::1" },
		"servfail": func(f *fakeBridge) { f.status = "SERVFAIL" },
		"timeout":  func(f *fakeBridge) { f.digFail = true },
	}
	for mode, configure := range modes {
		t.Run(mode, func(t *testing.T) {
			bridge := newFakeBridge(t)
			bridge.state = customDNSMasq
			configure(bridge)
			err := bridge.dns().Ensure(context.Background(), "lxdbr0", "remote.example.com", "10.8.0.1")
			if err == nil {
				t.Fatalf("accepted %s DNS", mode)
			}
			if bridge.state != customDNSMasq {
				t.Fatalf("%s did not restore custom config:\n%s", mode, bridge.state)
			}
			if !strings.Contains(err.Error(), "Bridge DNS verification failed") {
				t.Fatalf("unclear %s error: %v", mode, err)
			}
		})
	}
}

func TestBridgeDNSRefusesBadInputAndFailures(t *testing.T) {
	cases := map[string]struct {
		configure func(*fakeBridge)
		hostname  string
		address   string
	}{
		"read":             {configure: func(f *fakeBridge) { f.getFail = true }},
		"write":            {configure: func(f *fakeBridge) { f.setFail = true }},
		"marker":           {configure: func(f *fakeBridge) { f.state = "# BEGIN remote.futrx container API DNS\nserver=10.8.0.2" }},
		"unopened-marker":  {configure: func(f *fakeBridge) { f.state = "server=10.8.0.2\n# END remote.futrx container API DNS" }},
		"address":          {address: "none"},
		"loopback-address": {address: "127.0.1.1"},
		"invalid-address":  {address: "10.8.0.999"},
		"multicast":        {address: "224.0.0.1"},
		"hostname":         {hostname: "remote.example.com\nserver=evil"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			bridge := newFakeBridge(t)
			if test.configure != nil {
				test.configure(bridge)
			}
			original := bridge.state
			hostname, address := "remote.example.com", "10.8.0.1"
			if test.hostname != "" {
				hostname = test.hostname
			}
			if test.address != "" {
				address = test.address
			}
			if err := bridge.dns().Ensure(context.Background(), "lxdbr0", hostname, address); err == nil {
				t.Fatalf("accepted %s failure", name)
			}
			if bridge.state != original {
				t.Fatalf("%s modified config", name)
			}
		})
	}
}

func TestBridgeIPv4StripsPrefix(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("lxc network get lxdbr0 ipv4.address").Return("10.8.0.1/24\n")
	if got := BridgeIPv4(context.Background(), runner, "lxdbr0"); got != "10.8.0.1" {
		t.Fatalf("BridgeIPv4 = %q", got)
	}
	failing := hosttest.New(t)
	failing.On("lxc network get").Fail(1, "not found")
	if got := BridgeIPv4(context.Background(), failing, "lxdbr0"); got != "" {
		t.Fatalf("BridgeIPv4 on failure = %q", got)
	}
}

func TestBridgeDNSWildcardIsLocalOnly(t *testing.T) {
	bridge := newFakeBridge(t)
	bridge.state = customDNSMasq
	dns := bridge.dns()
	for _, wildcard := range []bool{true, true, false} {
		dns.Wildcard = wildcard
		if err := dns.Ensure(t.Context(), "lxdbr0", "remote.example.com", "10.8.0.1"); err != nil {
			t.Fatal(err)
		}
		block := "local=/remote.example.com/\naddress=/remote.example.com/10.8.0.1\n"
		if strings.Contains(bridge.state, block) != wildcard || !strings.HasPrefix(bridge.state, customDNSMasq) {
			t.Fatalf("wildcard=%v: %s", wildcard, bridge.state)
		}
	}
	if bridge.sets != 2 {
		t.Fatalf("expected two config changes, got %d", bridge.sets)
	}
}
