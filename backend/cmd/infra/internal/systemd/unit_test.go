package systemd

import (
	"context"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// recordingRunner records whether each command was streamed or captured.
type recordingRunner struct {
	*hosttest.Runner
	streamed []string
}

// Run records a streamed command.
func (r *recordingRunner) Run(ctx context.Context, c host.Command) error {
	r.streamed = append(r.streamed, c.String())
	return r.Runner.Run(ctx, c)
}

func TestUnitVerbs(t *testing.T) {
	runner := &recordingRunner{Runner: hosttest.New(t)}
	runner.On("systemctl")
	ctx := context.Background()
	unit := NewUnit(runner, "caddy")
	for _, verb := range []func(context.Context) error{
		unit.Start, unit.Stop, unit.Restart, unit.Reload, unit.ReloadOrRestart,
		unit.Enable, unit.EnableNow, unit.Disable, unit.DisableNow,
	} {
		if err := verb(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := DaemonReload(ctx, runner); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"systemctl start caddy", "systemctl stop caddy", "systemctl restart caddy",
		"systemctl reload caddy", "systemctl reload-or-restart caddy",
		"systemctl enable caddy", "systemctl enable --now caddy",
		"systemctl disable caddy", "systemctl disable --now caddy",
		"systemctl daemon-reload",
	}
	if !slices.Equal(runner.Calls(), want) {
		t.Fatalf("calls = %q, want %q", runner.Calls(), want)
	}
	if !slices.Equal(runner.streamed, want) {
		t.Fatalf("streamed = %q, want every verb streamed", runner.streamed)
	}
}

func TestQuietUnitCapturesOutput(t *testing.T) {
	runner := &recordingRunner{Runner: hosttest.New(t)}
	runner.On("systemctl")
	if err := NewUnit(runner, "ssh").Quietly().Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.streamed) != 0 || !runner.Ran("systemctl reload ssh") {
		t.Fatalf("calls = %q, streamed = %q", runner.Calls(), runner.streamed)
	}
}

func TestUnitPredicates(t *testing.T) {
	runner := &recordingRunner{Runner: hosttest.New(t)}
	runner.On("systemctl is-active --quiet up")
	runner.On("systemctl is-active --quiet down").Fail(3, "")
	runner.On("systemctl is-enabled --quiet up")
	runner.On("systemctl is-enabled --quiet down").Fail(1, "")
	runner.On("systemctl cat up").Return("[Unit]\n")
	runner.On("systemctl cat down").Fail(1, "No files found for down.")
	ctx := context.Background()
	up, down := NewUnit(runner, "up"), NewUnit(runner, "down")
	if !up.IsActive(ctx) || down.IsActive(ctx) {
		t.Error("IsActive did not follow systemctl is-active")
	}
	if !up.IsEnabled(ctx) || down.IsEnabled(ctx) {
		t.Error("IsEnabled did not follow systemctl is-enabled")
	}
	if !up.Exists(ctx) || down.Exists(ctx) {
		t.Error("Exists did not follow systemctl cat")
	}
	if len(runner.streamed) != 0 {
		t.Errorf("probes streamed output: %q", runner.streamed)
	}
}
