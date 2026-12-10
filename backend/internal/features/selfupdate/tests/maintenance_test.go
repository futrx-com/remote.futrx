package tests

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate"
	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate/integration/updatecli"
	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate/storage"
)

// liveOwner is the only process ownerHost reports alive.
const liveOwner = 42

// errMarkerUnreadable is the read failure failingMaintenanceStore injects.
var errMarkerUnreadable = errors.New("input/output error")

// ownerHost is a host on which only one process is alive.
type ownerHost struct {
	fakeHost
	live int
}

func (h *ownerHost) ProcessAlive(pid int) bool { return pid == h.live }

// failingMaintenanceStore is the real store whose maintenance read fails
// after decoding marker, as a partly decoded file would.
type failingMaintenanceStore struct {
	*storage.Store
	marker service.MaintenanceMarker
}

func (s failingMaintenanceStore) Maintenance() (service.MaintenanceMarker, error) {
	return s.marker, errMarkerUnreadable
}

// maintenancePath is where infra/upgrade-workspaces.sh writes its marker. It
// is spelled out rather than built from the constants, so the test pins the
// path the script uses.
func maintenancePath(dataDir string) string {
	return filepath.Join(dataDir, "self-update", "maintenance.json")
}

// writeMaintenance writes contents as the maintenance marker.
func writeMaintenance(t *testing.T, dataDir, contents string) {
	t.Helper()
	path := maintenancePath(dataDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

// scriptMarker is the marker exactly as infra/upgrade-workspaces.sh prints
// it: printf '{"pid":%d,"startedAt":%d}\n'.
func scriptMarker(pid int, startedAt int64) string {
	return fmt.Sprintf("{\"pid\":%d,\"startedAt\":%d}\n", pid, startedAt)
}

// blocked builds the service over the real store in dataDir on a host where
// only liveOwner is alive, and asks whether prompts are blocked.
func blocked(dataDir string) bool {
	return newTestService("0.1.0", "", dataDir, &ownerHost{live: liveOwner}).Blocked()
}

func TestBlockedOnlyForALiveFreshOwner(t *testing.T) {
	now := time.Now().Unix()
	maxAge := int64(selfupdate.MaintenanceMaxAge / time.Second)
	tests := []struct {
		name    string
		marker  string
		blocked bool
	}{
		{"live fresh owner", scriptMarker(liveOwner, now-60), true},
		{"live owner just inside the maximum age", scriptMarker(liveOwner, now-maxAge+60), true},
		{"dead owner", scriptMarker(99, now-60), false},
		{"stale marker", scriptMarker(liveOwner, now-maxAge-60), false},
		{"marker from the future", scriptMarker(liveOwner, now+3600), false},
		{"no owner", fmt.Sprintf(`{"startedAt":%d}`, now-60), false},
		{"negative owner", scriptMarker(-1, now-60), false},
		{"no start time", fmt.Sprintf(`{"pid":%d}`, liveOwner), false},
		{"corrupt JSON", "not json", false},
		{"wrongly typed field", fmt.Sprintf(`{"pid":"%d","startedAt":%d}`, liveOwner, now-60), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dataDir := t.TempDir()
			writeMaintenance(t, dataDir, test.marker)
			if got := blocked(dataDir); got != test.blocked {
				t.Fatalf("Blocked with %q = %v, want %v", test.marker, got, test.blocked)
			}
		})
	}
}

func TestBlockedFailsOpenWithoutAMarker(t *testing.T) {
	dataDir := t.TempDir()
	if blocked(dataDir) {
		t.Fatal("blocked before the state folder exists")
	}
	writeMaintenance(t, dataDir, scriptMarker(liveOwner, time.Now().Unix()))
	if !blocked(dataDir) {
		t.Fatal("fresh marker owned by a live process did not block")
	}
	// The script removes the marker when it exits.
	if err := os.Remove(maintenancePath(dataDir)); err != nil {
		t.Fatal(err)
	}
	if blocked(dataDir) {
		t.Fatal("blocked after the marker was removed")
	}
}

func TestBlockedFailsOpenWhenTheMarkerCannotBeRead(t *testing.T) {
	dataDir := t.TempDir()
	obstruct(t, maintenancePath(dataDir))
	if blocked(dataDir) {
		t.Fatal("unreadable marker blocked")
	}
}

func TestBlockedFailsOpenOnAStorageError(t *testing.T) {
	// The store decoded a marker that would hold the window, but reports an
	// error with it; the service must not trust it.
	store := failingMaintenanceStore{
		Store:  storage.New(t.TempDir()),
		marker: service.MaintenanceMarker{PID: liveOwner, StartedAt: time.Now().Unix()},
	}
	svc := service.New("0.1.0", "", store, &ownerHost{live: liveOwner}, noopUpdateLifecyclePublisher{})
	if svc.Blocked() {
		t.Fatal("blocked on a storage error")
	}
}

// TestBlockedWithTheProductionHost wires the service as services.go does,
// over the real store and updatecli, with this test process as the owner.
func TestBlockedWithTheProductionHost(t *testing.T) {
	dataDir := t.TempDir()
	svc := newTestService("0.1.0", "", dataDir, updatecli.New())
	writeMaintenance(t, dataDir, scriptMarker(os.Getpid(), time.Now().Unix()))
	if !svc.Blocked() {
		t.Fatal("marker owned by this live process did not block")
	}
	writeMaintenance(t, dataDir, scriptMarker(0, time.Now().Unix()))
	if svc.Blocked() {
		t.Fatal("marker without an owner blocked")
	}
}

func TestStoreReadsTheMaintenanceMarker(t *testing.T) {
	dataDir := t.TempDir()
	store := storage.New(dataDir)
	if _, err := store.Maintenance(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Maintenance without a marker = %v, want not exist", err)
	}
	writeMaintenance(t, dataDir, scriptMarker(7, 1_800_000_000))
	want := service.MaintenanceMarker{PID: 7, StartedAt: 1_800_000_000}
	if got, err := store.Maintenance(); err != nil || got != want {
		t.Fatalf("Maintenance = %+v, %v, want %+v", got, err, want)
	}
	if maintenancePath(dataDir) != statePath(dataDir, selfupdate.MaintenanceFile) {
		t.Fatalf("marker path %q, want %q", statePath(dataDir, selfupdate.MaintenanceFile), maintenancePath(dataDir))
	}
	// Reset clears the run, never the window another job owns.
	if err := store.Reset(); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Maintenance(); err != nil || got != want {
		t.Fatalf("Maintenance after Reset = %+v, %v, want %+v", got, err, want)
	}
}
