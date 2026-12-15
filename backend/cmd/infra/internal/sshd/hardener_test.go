package sshd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// newTestHardener returns a Hardener writing into a temporary sshd_config.d.
func newTestHardener(t *testing.T, runner *hosttest.Runner) (Hardener, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	h := NewHardener(runner, host.Console{Out: &out, Err: &out})
	dir := t.TempDir()
	h.DropIn = filepath.Join(dir, "sshd_config.d", "10-futrx-hardening.conf")
	h.PrivsepDir = filepath.Join(dir, "run", "sshd")
	return h, &out
}

func TestApplyWritesDropInAndReloads(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("sshd -t")
	runner.On("sshd -T").Return("port 22\npasswordauthentication no\nkbdinteractiveauthentication no\n")
	runner.On("systemctl reload ssh")
	h, out := newTestHardener(t, runner)

	if err := h.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(h.DropIn)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != dropInBody || !strings.Contains(string(data), "PasswordAuthentication no\nKbdInteractiveAuthentication no\n") {
		t.Errorf("drop-in = %q", data)
	}
	if info, _ := os.Stat(h.DropIn); info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v", info.Mode())
	}
	if runner.Ran("systemctl reload sshd") || runner.Ran("systemctl reload-or-restart") {
		t.Errorf("fell back needlessly: %v", runner.Calls())
	}
	if !strings.Contains(out.String(), "sshd: password auth disabled (public-key only)") {
		t.Errorf("output = %q", out.String())
	}
}

func TestApplyCreatesThePrivilegeSeparationDirectoryBeforeValidating(t *testing.T) {
	runner := hosttest.New(t)
	h, _ := newTestHardener(t, runner)
	runner.On("sshd -t").Do(func(host.Command) (string, error) {
		info, err := os.Stat(h.PrivsepDir)
		if err != nil || !info.IsDir() {
			t.Errorf("sshd -t ran without %s: %v", h.PrivsepDir, err)
		}
		return "", nil
	})
	runner.On("sshd -T").Return("passwordauthentication no\n")
	runner.On("systemctl reload ssh")
	if err := h.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestApplyFallsBackThroughReloadCommands(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("sshd -t")
	runner.On("sshd -T").Return("passwordauthentication no\n")
	runner.On("systemctl reload ssh").Fail(5, "Unit ssh.service not found.")
	runner.On("systemctl reload sshd").Fail(5, "Unit sshd.service not found.")
	runner.On("systemctl reload-or-restart ssh")
	h, _ := newTestHardener(t, runner)
	if err := h.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !runner.Ran("systemctl reload-or-restart ssh") {
		t.Errorf("calls = %v", runner.Calls())
	}
}

func TestApplyRevertsInvalidConfig(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("sshd -t").Fail(255, "/etc/ssh/sshd_config line 3: Bad configuration option")
	h, _ := newTestHardener(t, runner)
	err := h.Apply(context.Background())
	if err == nil || !strings.Contains(err.Error(), "sshd config invalid after writing") ||
		!strings.Contains(err.Error(), "Bad configuration option") {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(h.DropIn); statErr == nil {
		t.Error("invalid drop-in was left in place")
	}
	if runner.Ran("systemctl") {
		t.Errorf("reloaded an invalid config: %v", runner.Calls())
	}
}

func TestApplyFailsWhenDropInIsIgnored(t *testing.T) {
	for output, want := range map[string]string{
		"passwordauthentication yes\n": "still 'yes'",
		"port 22\n":                    "still 'unset'",
	} {
		runner := hosttest.New(t)
		runner.On("sshd -t")
		runner.On("sshd -T").Return(output)
		h, _ := newTestHardener(t, runner)
		err := h.Apply(context.Background())
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "may not Include") {
			t.Errorf("sshd -T %q: err = %v", output, err)
		}
		if runner.Ran("systemctl") {
			t.Errorf("reloaded with passwords still enabled: %v", runner.Calls())
		}
	}
}
