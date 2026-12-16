package caddy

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

// newTestSite returns a Site writing to a temporary live Caddyfile.
func newTestSite(t *testing.T, runner *hosttest.Runner) (Site, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	site := NewSite(runner, host.Console{Out: &out, Err: &out})
	site.LivePath = filepath.Join(t.TempDir(), "Caddyfile")
	return site, &out
}

func TestApplyInstallsAndStartsInactiveCaddy(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("caddy validate --config ")
	runner.On("systemctl enable caddy")
	runner.On("systemctl is-active --quiet caddy").Fail(3, "")
	runner.On("systemctl restart caddy")
	site, out := newTestSite(t, runner)

	if err := site.Apply(context.Background(), []byte("example.com {\n}\n")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(site.LivePath)
	if err != nil || string(data) != "example.com {\n}\n" {
		t.Fatalf("live = %q, %v", data, err)
	}
	if info, _ := os.Stat(site.LivePath); info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v", info.Mode())
	}
	if !strings.Contains(out.String(), "Caddy started") {
		t.Errorf("output = %q", out.String())
	}
}

func TestApplyReloadsOnlyWhenChanged(t *testing.T) {
	for name, tc := range map[string]struct {
		live, want string
		reload     bool
	}{
		"changed":   {live: "old\n", want: "Caddy reloaded (config changed)", reload: true},
		"unchanged": {live: "new\n", want: "Caddy already running with current config"},
	} {
		t.Run(name, func(t *testing.T) {
			runner := hosttest.New(t)
			runner.On("caddy validate --config ")
			runner.On("systemctl enable caddy").Fail(1, "ignored")
			runner.On("systemctl is-active --quiet caddy")
			runner.On("systemctl reload caddy")
			site, out := newTestSite(t, runner)
			if err := os.WriteFile(site.LivePath, []byte(tc.live), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := site.Apply(context.Background(), []byte("new\n")); err != nil {
				t.Fatal(err)
			}
			if runner.Ran("systemctl reload caddy") != tc.reload {
				t.Errorf("reload = %v, calls %v", !tc.reload, runner.Calls())
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Errorf("output = %q", out.String())
			}
		})
	}
}

func TestApplyKeepsLiveConfigWhenRenderIsInvalid(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("caddy validate --config ").Fail(1, "Error: adapting config: bad directive")
	site, _ := newTestSite(t, runner)
	if err := os.WriteFile(site.LivePath, []byte("working\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := site.Apply(context.Background(), []byte("broken\n"))
	if err == nil {
		t.Fatal("an invalid Caddyfile was accepted")
	}
	message := err.Error()
	for _, want := range []string{"Rendered Caddyfile is invalid — leaving live config untouched.", "bad directive", "(rendered preview at: "} {
		if !strings.Contains(message, want) {
			t.Errorf("error %q lacks %q", message, want)
		}
	}
	preview := strings.TrimSuffix(message[strings.LastIndex(message, "at: ")+4:], ")")
	defer os.Remove(preview)
	if data, err := os.ReadFile(preview); err != nil || string(data) != "broken\n" {
		t.Errorf("preview = %q, %v", data, err)
	}
	if data, _ := os.ReadFile(site.LivePath); string(data) != "working\n" {
		t.Errorf("live config changed to %q", data)
	}
	if runner.Ran("systemctl") {
		t.Errorf("touched the service: %v", runner.Calls())
	}
}
