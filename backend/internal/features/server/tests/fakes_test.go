package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/storage"
)

// admin and member are the callers the auth middleware would record.
var (
	admin  = coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}
	member = coreaccess.Caller{Email: "member@example.com"}
)

// fakeHost stands in for integration/updatecli. It records every call and
// every updater it was asked to start.
type fakeHost struct {
	checkoutTag string
	tags        []string
	tagsErr     error
	tagsCalls   int
	commitTags  []string
	commitErr   error
	commitQuery string
	commitCalls int
	notesBody   string
	notesErr    error
	notesCalls  int
	started     []string
	kinds       []string
	launches    []server.UpdaterLaunch
	pid         int
	alive       bool
	startErr    error
	beforeStart func()
}

func (f *fakeHost) CheckoutTag(context.Context, string) (string, error) {
	if f.checkoutTag == "" {
		return "", errors.New("no release tag found")
	}
	return f.checkoutTag, nil
}

func (f *fakeHost) ListRemoteTags(context.Context, string) ([]string, error) {
	f.tagsCalls++
	return f.tags, f.tagsErr
}

func (f *fakeHost) ListRemoteTagsForCommit(_ context.Context, _, commitPrefix string) ([]string, error) {
	f.commitQuery = commitPrefix
	f.commitCalls++
	return f.commitTags, f.commitErr
}

func (f *fakeHost) ReadReleaseNotes(context.Context, string, string) (string, error) {
	f.notesCalls++
	return f.notesBody, f.notesErr
}

func (f *fakeHost) StartUpdater(launch server.UpdaterLaunch) (int, error) {
	if f.beforeStart != nil {
		f.beforeStart()
	}
	if f.startErr != nil {
		return 0, f.startErr
	}
	f.started = append(f.started, launch.Target)
	f.kinds = append(f.kinds, string(launch.Kind))
	f.launches = append(f.launches, launch)
	return f.pid, nil
}

func (f *fakeHost) ProcessAlive(int) bool { return f.alive }

type updateLifecycleEvent struct {
	state     string
	target    string
	kind      string
	startedBy string
}

// recordingUpdateLifecyclePublisher records every event. during, when set,
// runs inside each publish, as a subscriber would.
type recordingUpdateLifecyclePublisher struct {
	events []updateLifecycleEvent
	during func(updateLifecycleEvent)
}

func (p *recordingUpdateLifecyclePublisher) PublishUpdateStarted(_ context.Context, target, kind, startedBy string) {
	p.record("started", target, kind, startedBy)
}

func (p *recordingUpdateLifecyclePublisher) PublishUpdateSucceeded(_ context.Context, target, kind, startedBy string) {
	p.record("succeeded", target, kind, startedBy)
}

func (p *recordingUpdateLifecyclePublisher) PublishUpdateFailed(_ context.Context, target, kind, startedBy string) {
	p.record("failed", target, kind, startedBy)
}

func (p *recordingUpdateLifecyclePublisher) record(state, target, kind, startedBy string) {
	event := updateLifecycleEvent{state: state, target: target, kind: kind, startedBy: startedBy}
	p.events = append(p.events, event)
	if p.during != nil {
		p.during(event)
	}
}

// channelUpdateLifecyclePublisher hands each event to a channel, for events
// published from the reconciler's own goroutine.
type channelUpdateLifecyclePublisher struct {
	events chan updateLifecycleEvent
}

func (p channelUpdateLifecyclePublisher) PublishUpdateStarted(_ context.Context, target, kind, startedBy string) {
	p.events <- updateLifecycleEvent{state: "started", target: target, kind: kind, startedBy: startedBy}
}

func (p channelUpdateLifecyclePublisher) PublishUpdateSucceeded(_ context.Context, target, kind, startedBy string) {
	p.events <- updateLifecycleEvent{state: "succeeded", target: target, kind: kind, startedBy: startedBy}
}

func (p channelUpdateLifecyclePublisher) PublishUpdateFailed(_ context.Context, target, kind, startedBy string) {
	p.events <- updateLifecycleEvent{state: "failed", target: target, kind: kind, startedBy: startedBy}
}

// errDiskFull is the write failure faultyStore injects.
var errDiskFull = errors.New("no space left on device")

// faultyStore is the real run-state store whose writes can be made to fail,
// for the writes a test cannot obstruct on disk.
type faultyStore struct {
	*storage.Store
	failSaveProgress bool
	failSaveRecord   bool
}

func (s *faultyStore) SaveProgress(progress server.Progress) error {
	if s.failSaveProgress {
		return errDiskFull
	}
	return s.Store.SaveProgress(progress)
}

func (s *faultyStore) SaveRecord(record server.RunRecord) error {
	if s.failSaveRecord {
		return errDiskFull
	}
	return s.Store.SaveRecord(record)
}

type noopUpdateLifecyclePublisher struct{}

func (noopUpdateLifecyclePublisher) PublishUpdateStarted(context.Context, string, string, string) {}
func (noopUpdateLifecyclePublisher) PublishUpdateSucceeded(context.Context, string, string, string) {
}
func (noopUpdateLifecyclePublisher) PublishUpdateFailed(context.Context, string, string, string) {}

type updateAuditRecorder struct{ entries []coreaudit.Entry }

func (r *updateAuditRecorder) Record(_ context.Context, entry coreaudit.Entry) {
	r.entries = append(r.entries, entry)
}

// newUpdateService builds the service for the update flow alone: the tests
// that use it never read server info or start version telemetry.
func newUpdateService(
	currentVersion, installDir string,
	runs service.RunStore,
	host service.HostClient,
	lifecycle service.UpdateLifecyclePublisher,
	options ...service.Option,
) *service.Service {
	config := service.Config{Version: currentVersion, InstallDir: installDir}
	return service.New(config, runs, host, lifecycle, nil, nil, nil, options...)
}

// newTestService builds the service over the real run-state store in
// dataDir, without lifecycle subscribers.
func newTestService(currentVersion, installDir, dataDir string, host service.HostClient) *service.Service {
	return newUpdateService(currentVersion, installDir, storage.New(dataDir), host, noopUpdateLifecyclePublisher{})
}

// statePath is a run-state file in dataDir.
func statePath(dataDir, name string) string {
	return filepath.Join(dataDir, server.StateDir, name)
}

// obstruct puts a non-empty directory where a run-state file belongs, so
// removing, reading, or replacing that file fails, even for root.
func obstruct(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(path, "occupied"), 0o700); err != nil {
		t.Fatal(err)
	}
}

// writeDone writes the marker the updater script writes when it finishes.
func writeDone(t *testing.T, path string, exitCode int, finishedAt int64) {
	t.Helper()
	writeJSON(t, path, map[string]int64{"exitCode": int64(exitCode), "finishedAt": finishedAt})
}

// writeJSON writes value to path as JSON, as the updater scripts do.
func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
