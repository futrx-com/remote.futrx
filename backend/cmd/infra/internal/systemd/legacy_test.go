package systemd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

const (
	legacyService    = "remote.futrx.dev.service"
	canonicalService = "remote.futrx.service"
)

// fakeSystemd is a stateful systemctl for the legacy service, mirroring the
// stub in the former install-migration-test.sh.
type fakeSystemd struct {
	active, enabled                                         bool
	failStop, failDisable, failCanonicalDisable, failEnable bool
	failStart, failDaemonReload                             bool
}

// install scripts systemctl on runner.
func (f *fakeSystemd) install(t *testing.T, runner *hosttest.Runner) {
	runner.On("systemctl").Do(func(c host.Command) (string, error) {
		fail := &host.ExitError{Command: c.String(), Code: 1}
		command, service := c.Args[0], c.Args[len(c.Args)-1]
		switch command {
		case "is-active":
			if service == legacyService && f.active {
				return "", nil
			}
			return "", fail
		case "is-enabled":
			if service == legacyService && f.enabled {
				return "", nil
			}
			return "", fail
		case "stop":
			if service == legacyService {
				if f.failStop {
					return "", fail
				}
				f.active = false
			}
		case "disable":
			if service == legacyService {
				f.enabled = false
				if c.Args[1] == "--now" {
					f.active = false
				}
				if f.failDisable {
					return "", fail
				}
			} else if service == canonicalService && f.failCanonicalDisable {
				return "", fail
			}
		case "enable":
			if f.failEnable {
				return "", fail
			}
			if service == legacyService {
				f.enabled = true
			}
		case "start":
			if f.failStart {
				return "", fail
			}
			if service == legacyService {
				f.active = true
			}
		case "daemon-reload":
			if f.failDaemonReload {
				return "", fail
			}
		default:
			t.Errorf("unexpected systemctl command: %s", c)
		}
		return "", nil
	})
}

// legacyFixture returns a fake systemd with an active, enabled legacy service
// and its unit file.
func legacyFixture(t *testing.T) (*fakeSystemd, *hosttest.Runner, string) {
	t.Helper()
	systemd := &fakeSystemd{active: true, enabled: true}
	runner := hosttest.New(t)
	systemd.install(t, runner)
	unit := filepath.Join(t.TempDir(), legacyService)
	if err := os.WriteFile(unit, []byte("[Unit]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return systemd, runner, unit
}

// prepare runs PrepareLegacy against the fixture.
func prepare(t *testing.T, runner *hosttest.Runner, unit string) (*Legacy, error) {
	t.Helper()
	var out bytes.Buffer
	return PrepareLegacy(context.Background(), runner, &out, legacyService, unit)
}

func TestPrepareStopFailureLeavesServiceRunning(t *testing.T) {
	systemd, runner, unit := legacyFixture(t)
	systemd.failStop = true
	if _, err := prepare(t, runner, unit); err == nil {
		t.Fatal("legacy service stop failure was ignored")
	}
	if !systemd.active || !systemd.enabled {
		t.Errorf("stop failure changed the service: active=%v enabled=%v", systemd.active, systemd.enabled)
	}
}

func TestPrepareAndRollbackRestoresLegacyService(t *testing.T) {
	systemd, runner, unit := legacyFixture(t)
	legacy, err := prepare(t, runner, unit)
	if err != nil {
		t.Fatal(err)
	}
	if systemd.active || systemd.enabled {
		t.Fatalf("legacy service was not paused: active=%v enabled=%v", systemd.active, systemd.enabled)
	}
	if err := legacy.Rollback(context.Background(), canonicalService); err != nil {
		t.Fatal(err)
	}
	if !systemd.active || !systemd.enabled {
		t.Errorf("rollback did not restore: active=%v enabled=%v", systemd.active, systemd.enabled)
	}
}

func TestRollbackReportsEveryFailure(t *testing.T) {
	for name, setup := range map[string]func(*fakeSystemd){
		"restore-enable":    func(f *fakeSystemd) { f.failEnable = true },
		"canonical-disable": func(f *fakeSystemd) { f.failCanonicalDisable = true },
		"daemon-reload":     func(f *fakeSystemd) { f.failDaemonReload = true },
	} {
		t.Run(name, func(t *testing.T) {
			systemd, runner, unit := legacyFixture(t)
			legacy, err := prepare(t, runner, unit)
			if err != nil {
				t.Fatal(err)
			}
			setup(systemd)
			if err := legacy.Rollback(context.Background(), canonicalService); err == nil {
				t.Fatalf("%s failure was masked", name)
			}
			if !systemd.active {
				t.Error("rollback stopped before restarting the legacy service")
			}
		})
	}
}

func TestPrepareDisableFailureRestoresPriorState(t *testing.T) {
	systemd, runner, unit := legacyFixture(t)
	systemd.failDisable = true
	_, err := prepare(t, runner, unit)
	if err == nil || !strings.Contains(err.Error(), "could not disable legacy service remote.futrx.dev.service; restoring its prior state") {
		t.Fatalf("err = %v", err)
	}
	if !systemd.active || !systemd.enabled {
		t.Errorf("prior state not restored: active=%v enabled=%v", systemd.active, systemd.enabled)
	}
}

func TestCompleteRemovesLegacyService(t *testing.T) {
	systemd, runner, unit := legacyFixture(t)
	legacy, err := prepare(t, runner, unit)
	if err != nil {
		t.Fatal(err)
	}

	systemd.failDisable = true
	if err := legacy.Complete(context.Background()); err == nil {
		t.Fatal("cleanup-disable failure was ignored")
	}
	if !host.Exists(unit) {
		t.Fatal("unit was removed after cleanup-disable failure")
	}
	systemd.failDisable = false

	legacy.remove = func(string) error { return errors.New("read-only") }
	if err := legacy.Complete(context.Background()); err == nil || !strings.Contains(err.Error(), "could not remove legacy unit") {
		t.Fatalf("unit removal failure: err = %v", err)
	}
	if !host.Exists(unit) {
		t.Fatal("failed unit removal deleted the unit")
	}
	legacy.remove = os.Remove

	var out bytes.Buffer
	legacy.out = &out
	if err := legacy.Complete(context.Background()); err != nil {
		t.Fatal(err)
	}
	if host.Exists(unit) || systemd.active || systemd.enabled {
		t.Errorf("legacy service survived: unit=%v active=%v enabled=%v", host.Exists(unit), systemd.active, systemd.enabled)
	}
	if !strings.Contains(out.String(), "==> Removed legacy service remote.futrx.dev.service") {
		t.Errorf("output = %q", out.String())
	}
}

func TestAbsentLegacyServiceIsNoOp(t *testing.T) {
	systemd, runner, _ := legacyFixture(t)
	systemd.active, systemd.enabled = false, false
	legacy, err := prepare(t, runner, filepath.Join(t.TempDir(), "missing.service"))
	if err != nil {
		t.Fatal(err)
	}
	before := len(runner.Calls())
	if err := legacy.Rollback(context.Background(), canonicalService); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Complete(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.Calls()) != before {
		t.Errorf("absent legacy service ran %v", runner.Calls()[before:])
	}
	var none *Legacy
	if none.Rollback(context.Background(), canonicalService) != nil || none.Complete(context.Background()) != nil || none.Present() {
		t.Error("nil Legacy is not a no-op")
	}
}
