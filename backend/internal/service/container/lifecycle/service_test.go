package lifecycle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

type testDisk struct{ source, path string }

type recordingRuntime struct {
	events    *[]string
	available bool
	state     projectservice.ContainerState
	devices   map[string]testDisk
	busy      bool
	initErr   error
	startErr  error
	attachErr error
	deleteErr error
	mountMiss int
	// honorCancel makes attaching, starting, and stopping fail once their
	// context is canceled, as the real runtime does.
	honorCancel bool
	free        uint64
	spaceErr    error
	imageSize   uint64
	imageErr    error
}

func (r *recordingRuntime) Available() bool {
	*r.events = append(*r.events, "runtime available")
	return r.available
}
func (r *recordingRuntime) StorageSpace(context.Context) (string, uint64, uint64, error) {
	*r.events = append(*r.events, "runtime storage space")
	return "default", r.free, r.free * 2, r.spaceErr
}
func (r *recordingRuntime) ImageSize(_ context.Context, alias string) (uint64, error) {
	*r.events = append(*r.events, "runtime image size "+alias)
	return r.imageSize, r.imageErr
}
func (r *recordingRuntime) Init(_ context.Context, image, container string) error {
	*r.events = append(*r.events, "runtime init "+image+" "+container)
	if r.initErr == nil {
		r.state = project.ContainerStateStopped
	}
	return r.initErr
}
func (r *recordingRuntime) Disk(_ context.Context, container, name string) (string, string, bool, error) {
	*r.events = append(*r.events, "runtime disk "+container+" "+name)
	disk, ok := r.devices[name]
	return disk.source, disk.path, ok, nil
}
func (r *recordingRuntime) AttachDisk(ctx context.Context, container, name, source, path string, _ bool) error {
	if r.honorCancel && ctx.Err() != nil {
		return ctx.Err()
	}
	*r.events = append(*r.events, "runtime attach "+container+" "+name+" "+source+" "+path)
	if r.attachErr == nil {
		if r.devices == nil {
			r.devices = make(map[string]testDisk)
		}
		r.devices[name] = testDisk{source: source, path: path}
	}
	return r.attachErr
}
func (r *recordingRuntime) RemoveDevice(_ context.Context, container, name string) error {
	*r.events = append(*r.events, "runtime remove "+container+" "+name)
	delete(r.devices, name)
	return nil
}
func (r *recordingRuntime) PullDirectory(_ context.Context, container, source, target string) (bool, error) {
	*r.events = append(*r.events, "runtime pull "+container+" "+source)
	dir := filepath.Join(target, filepath.Base(source))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(dir, "legacy-session"), []byte("state"), 0o600); err != nil {
		return false, err
	}
	return true, nil
}
func (r *recordingRuntime) Mounted(_ context.Context, container, path string) (bool, error) {
	*r.events = append(*r.events, "runtime mounted "+container+" "+path)
	if r.mountMiss > 0 {
		r.mountMiss--
		return false, nil
	}
	for _, disk := range r.devices {
		if disk.path == path {
			return true, nil
		}
	}
	return false, nil
}
func (r *recordingRuntime) Busy(context.Context, string) (bool, error) { return r.busy, nil }
func (r *recordingRuntime) EnsureBootAutostart(_ context.Context, container string) error {
	*r.events = append(*r.events, "runtime autostart "+container)
	return nil
}
func (r *recordingRuntime) Start(ctx context.Context, container string) error {
	if r.honorCancel && ctx.Err() != nil {
		return ctx.Err()
	}
	*r.events = append(*r.events, "runtime start "+container)
	if r.startErr != nil {
		return r.startErr
	}
	r.state = project.ContainerStateRunning
	return nil
}
func (r *recordingRuntime) Stop(ctx context.Context, container string) error {
	if r.honorCancel && ctx.Err() != nil {
		return ctx.Err()
	}
	*r.events = append(*r.events, "runtime stop "+container)
	r.state = project.ContainerStateStopped
	return nil
}
func (r *recordingRuntime) Restart(_ context.Context, container string) error {
	*r.events = append(*r.events, "runtime restart "+container)
	r.state = project.ContainerStateRunning
	return nil
}
func (r *recordingRuntime) Delete(_ context.Context, container string) error {
	*r.events = append(*r.events, "runtime delete "+container)
	if r.deleteErr == nil {
		r.state = project.ContainerStateMissing
	}
	return r.deleteErr
}
func (r *recordingRuntime) State(_ context.Context, container string) (projectservice.ContainerState, error) {
	*r.events = append(*r.events, "runtime state "+container)
	return r.state, nil
}

type recordingWorkspace struct{ events *[]string }

func (w recordingWorkspace) PrepareProject(path string) error {
	*w.events = append(*w.events, "prepare project "+path)
	return os.MkdirAll(path, 0o755)
}

func (w recordingWorkspace) Prepare(path string) error {
	*w.events = append(*w.events, "prepare "+path)
	return os.MkdirAll(path, 0o755)
}

type recordingResources struct{ events *[]string }

func (r recordingResources) Ensure(_ context.Context, container string) error {
	*r.events = append(*r.events, "resources "+container)
	return nil
}
func (r recordingResources) SetLimits(_ context.Context, container, cpu, memory, disk string) error {
	*r.events = append(*r.events, "limits "+container+" "+cpu+" "+memory+" "+disk)
	return nil
}

type recordingProvisioner struct{ events *[]string }

func (p recordingProvisioner) Provision(_ context.Context, container, name string) {
	*p.events = append(*p.events, "provision "+container+" "+name)
}

type testProfileSource struct{}

func (testProfileSource) Snapshot() []provisioning.Profile {
	return []provisioning.Profile{
		{ID: "claude", PersistentState: []provisioning.PersistentDirectory{{Device: "claude-home", HostDirectory: "claude", ContainerPath: "/root/.claude"}}},
		{ID: "codex", PersistentState: []provisioning.PersistentDirectory{{Device: "codex-home", HostDirectory: "codex", ContainerPath: "/root/.codex"}}},
		{ID: "kimi", PersistentState: []provisioning.PersistentDirectory{{Device: "kimi-home", HostDirectory: "kimi", ContainerPath: "/root/.kimi-code"}}},
		{ID: "antigravity", PersistentState: []provisioning.PersistentDirectory{{Device: "antigravity-home", HostDirectory: "antigravity", ContainerPath: "/root/.gemini/antigravity-cli"}}},
	}
}

func testProject(t *testing.T) project.Meta {
	t.Helper()
	return project.Meta{
		Name:          "My Project",
		Cwd:           filepath.Join(t.TempDir(), "project", "workspace"),
		ContainerName: "project-1",
	}
}

func newTestService(runtime *recordingRuntime, events *[]string) *Service {
	return NewService(
		runtime,
		"local:remote-base",
		recordingWorkspace{events: events},
		recordingResources{events: events},
		recordingProvisioner{events: events},
		testProfileSource{},
	)
}

func expectedDisks(project project.Meta) map[string]testDisk {
	mounts, _, _ := persistentMounts(project, testProfileSource{}.Snapshot())
	out := make(map[string]testDisk, len(mounts))
	for _, mount := range mounts {
		out[mount.device] = testDisk{source: mount.hostPath, path: mount.containerPath}
	}
	return out
}

func TestEnsureCreatesStoppedContainerThenAttachesAndValidatesAllDurableMounts(t *testing.T) {
	var events []string
	runtime := &recordingRuntime{events: &events, available: true, state: project.ContainerStateMissing}
	meta := testProject(t)

	if err := newTestService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if runtime.state != project.ContainerStateRunning {
		t.Fatalf("state = %q, want running", runtime.state)
	}
	if len(runtime.devices) != 5 {
		t.Fatalf("devices = %#v, want five durable mounts", runtime.devices)
	}
	if !slices.Contains(events, "prepare project "+meta.Cwd) {
		t.Fatalf("workspace rules were not prepared: %v", events)
	}
	initAt := slices.Index(events, "runtime init local:remote-base project-1")
	startAt := slices.Index(events, "runtime start project-1")
	attachAt := slices.Index(events, "runtime attach project-1 workspace "+meta.Cwd+" /workspace")
	if initAt < 0 || attachAt < initAt || startAt < attachAt {
		t.Fatalf("container was not initialized, mounted, then started: %q", events)
	}
	if !slices.Contains(events, "provision project-1 My Project") {
		t.Fatalf("launch provisioning missing: %q", events)
	}
}

func TestPersistentMountsIncludeFutureProfileStateWithoutLifecycleChanges(t *testing.T) {
	project := testProject(t)
	profiles := append(testProfileSource{}.Snapshot(), provisioning.Profile{
		ID: "future-agent",
		PersistentState: []provisioning.PersistentDirectory{{
			Device: "future-home", HostDirectory: "future", ContainerPath: "/root/.future",
		}},
	})
	mounts, _, err := persistentMounts(project, profiles)
	if err != nil {
		t.Fatal(err)
	}
	wantHost := filepath.Join(filepath.Dir(project.Cwd), agentHomeDirName, "future")
	if !slices.Contains(mounts, (durableMount{
		device: "future-home", hostPath: wantHost, containerPath: "/root/.future", migrateExisting: true,
	})) {
		t.Fatalf("future state mount missing: %#v", mounts)
	}
}

func TestPersistentMountsShareAFolderDeclaredAlike(t *testing.T) {
	project := testProject(t)
	shared := provisioning.PersistentDirectory{Device: "family-home", HostDirectory: "family", ContainerPath: "/root/.family"}
	profiles := append(testProfileSource{}.Snapshot(),
		provisioning.Profile{ID: "family-one", PersistentState: []provisioning.PersistentDirectory{shared}},
		provisioning.Profile{ID: "family-two", PersistentState: []provisioning.PersistentDirectory{shared}},
	)
	mounts, _, err := persistentMounts(project, profiles)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, mount := range mounts {
		if mount.device == "family-home" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("the shared folder is mounted %d times: %#v", count, mounts)
	}
	profiles = append(profiles, provisioning.Profile{ID: "family-three", PersistentState: []provisioning.PersistentDirectory{{
		Device: "family-home", HostDirectory: "family", ContainerPath: "/root/.elsewhere",
	}}})
	if _, _, err := persistentMounts(project, profiles); err == nil {
		t.Fatal("persistentMounts accepted a device declared differently")
	}
}

func TestPersistentMountsRejectInvalidAndOverlappingProfileState(t *testing.T) {
	project := testProject(t)
	for name, profiles := range map[string][]provisioning.Profile{
		"unsafe host":      {{ID: "future", PersistentState: []provisioning.PersistentDirectory{{Device: "future-home", HostDirectory: "../future", ContainerPath: "/root/.future"}}}},
		"workspace device": {{ID: "future", PersistentState: []provisioning.PersistentDirectory{{Device: "workspace", HostDirectory: "future", ContainerPath: "/root/.future"}}}},
		"overlapping targets": {{ID: "future", PersistentState: []provisioning.PersistentDirectory{
			{Device: "future-home", HostDirectory: "future", ContainerPath: "/root/.future"},
			{Device: "future-cache", HostDirectory: "future-cache", ContainerPath: "/root/.future/cache"},
		}}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := persistentMounts(project, profiles); err == nil {
				t.Fatal("persistentMounts accepted invalid state")
			}
		})
	}
}

func TestEnsureRunningHealthyContainerDoesNotRestart(t *testing.T) {
	var events []string
	meta := testProject(t)
	runtime := &recordingRuntime{
		events: &events, available: true, state: project.ContainerStateRunning,
		devices: expectedDisks(meta),
	}

	if err := newTestService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(events, "runtime stop project-1") || slices.Contains(events, "runtime start project-1") {
		t.Fatalf("healthy container restarted: %q", events)
	}
}

func TestEnsureRestartsConfiguredButInactiveMountWhenProjectIsIdle(t *testing.T) {
	var events []string
	meta := testProject(t)
	runtime := &recordingRuntime{
		events: &events, available: true, state: project.ContainerStateRunning,
		devices: expectedDisks(meta), mountMiss: 1,
	}

	if err := newTestService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(events, "runtime restart project-1") {
		t.Fatalf("inactive mount was not repaired: %q", events)
	}
}

func TestEnsureDoesNotRestartConfiguredButInactiveMountWhileAgentIsBusy(t *testing.T) {
	var events []string
	meta := testProject(t)
	runtime := &recordingRuntime{
		events: &events, available: true, state: project.ContainerStateRunning,
		devices: expectedDisks(meta), mountMiss: 1, busy: true,
	}

	err := newTestService(runtime, &events).Ensure(context.Background(), meta)
	if !errors.Is(err, ErrContainerBusy) {
		t.Fatalf("error = %v, want busy", err)
	}
	if slices.Contains(events, "runtime restart project-1") {
		t.Fatalf("busy container was restarted: %q", events)
	}
}

func TestEnsureRepairsRunningContainerWithMissingWorkspaceMount(t *testing.T) {
	var events []string
	meta := testProject(t)
	devices := expectedDisks(meta)
	delete(devices, "workspace")
	runtime := &recordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, devices: devices}

	if err := newTestService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if runtime.devices["workspace"].source != meta.Cwd {
		t.Fatalf("workspace device = %#v", runtime.devices["workspace"])
	}
	if !slices.Contains(events, "runtime stop project-1") || !slices.Contains(events, "runtime start project-1") {
		t.Fatalf("repair did not restart container: %q", events)
	}
}

func TestEnsureMigratesLegacyAgentHomeBeforeAttachingPersistentDisk(t *testing.T) {
	var events []string
	meta := testProject(t)
	devices := expectedDisks(meta)
	delete(devices, "codex-home")
	runtime := &recordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, devices: devices}

	if err := newTestService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	codexHome := runtime.devices["codex-home"].source
	if data, err := os.ReadFile(filepath.Join(codexHome, "legacy-session")); err != nil || string(data) != "state" {
		t.Fatalf("migrated session = %q, %v", data, err)
	}
	pullAt := slices.Index(events, "runtime pull project-1 /root/.codex")
	attachAt := slices.Index(events, "runtime attach project-1 codex-home "+codexHome+" /root/.codex")
	if pullAt < 0 || attachAt < pullAt {
		t.Fatalf("agent home was not migrated before attachment: %q", events)
	}
}

func TestEnsureDoesNotMutateLegacyContainerWhileAgentIsBusy(t *testing.T) {
	var events []string
	meta := testProject(t)
	runtime := &recordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, busy: true}

	err := newTestService(runtime, &events).Ensure(context.Background(), meta)
	if !errors.Is(err, ErrContainerBusy) {
		t.Fatalf("error = %v, want busy", err)
	}
	if slices.Contains(events, "runtime stop project-1") {
		t.Fatalf("busy container was stopped: %q", events)
	}
}

func TestEnsureRollsBackNewContainerWhenAttachmentFails(t *testing.T) {
	var events []string
	wantErr := errors.New("attach failed")
	runtime := &recordingRuntime{
		events: &events, available: true, state: project.ContainerStateMissing, attachErr: wantErr,
	}

	err := newTestService(runtime, &events).Ensure(context.Background(), testProject(t))
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if runtime.state != project.ContainerStateMissing {
		t.Fatalf("state = %q, want missing after rollback", runtime.state)
	}
}

func TestEnsureReportsProvisioningAndRollbackFailures(t *testing.T) {
	var events []string
	attachErr := errors.New("attach failed")
	deleteErr := errors.New("delete failed")
	runtime := &recordingRuntime{
		events: &events, available: true, state: project.ContainerStateMissing,
		attachErr: attachErr, deleteErr: deleteErr,
	}

	err := newTestService(runtime, &events).Ensure(context.Background(), testProject(t))
	if !errors.Is(err, attachErr) || !errors.Is(err, deleteErr) {
		t.Fatalf("error = %v, want joined attachment and rollback failures", err)
	}
}

func TestUnconfirmedStartKeepsNewInstanceForRecovery(t *testing.T) {
	var events []string
	meta := testProject(t)
	runtime := &recordingRuntime{
		events: &events, available: true, state: project.ContainerStateMissing, startErr: context.DeadlineExceeded,
	}
	svc := newTestService(runtime, &events)
	if err := svc.Ensure(context.Background(), meta); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("start error = %v", err)
	}
	if slices.Contains(events, "runtime delete project-1") || slices.Contains(events, "provision project-1 My Project") {
		t.Fatalf("unconfirmed start triggered deletion or provisioning: %v", events)
	}
	// The daemon completed the previous start. Retry from the persisted error.
	meta.Status = project.StatusError
	runtime.state = project.ContainerStateRunning
	events = nil
	if err := svc.Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(events, "runtime mounted project-1 /workspace") || !slices.Contains(events, "provision project-1 My Project") || slices.Contains(events, "runtime start project-1") {
		t.Fatalf("recovery did not finish setup on the existing instance: %v", events)
	}
}

// A running container takes a new agent home without stopping: what it kept
// at the path moves into the home first, and nothing restarts.
func TestEnsureAttachesNewAgentHomeToRunningContainerWithoutRestart(t *testing.T) {
	var events []string
	meta := testProject(t)
	devices := expectedDisks(meta)
	delete(devices, "codex-home")
	runtime := &recordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, devices: devices}

	if err := newTestService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if _, ok := runtime.devices["codex-home"]; !ok {
		t.Fatalf("codex-home was not attached: %q", events)
	}
	for _, event := range []string{"runtime stop project-1", "runtime start project-1", "runtime restart project-1"} {
		if slices.Contains(events, event) {
			t.Fatalf("attaching an agent home ran %q: %q", event, events)
		}
	}
	pullAt := slices.Index(events, "runtime pull project-1 /root/.codex")
	attachAt := slices.IndexFunc(events, func(event string) bool { return strings.HasPrefix(event, "runtime attach project-1 codex-home ") })
	if pullAt < 0 || attachAt < pullAt {
		t.Fatalf("the home's contents did not move before it was attached: %q", events)
	}
}

// While an agent is busy, a new agent home waits for the next start: the
// run that asked goes on, and the container is left alone.
func TestEnsureLeavesNewAgentHomeForNextStartWhileAgentIsBusy(t *testing.T) {
	var events []string
	meta := testProject(t)
	devices := expectedDisks(meta)
	delete(devices, "codex-home")
	runtime := &recordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, devices: devices, busy: true}

	if err := newTestService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatalf("Ensure() = %v, want the run to go on", err)
	}
	if _, ok := runtime.devices["codex-home"]; ok {
		t.Fatalf("codex-home was attached while an agent was busy: %q", events)
	}
	for _, event := range events {
		if strings.HasPrefix(event, "runtime stop") || strings.HasPrefix(event, "runtime restart") || strings.HasPrefix(event, "runtime pull") {
			t.Fatalf("busy container was changed: %q", events)
		}
	}
}

// A home that fails to attach live waits for the next start, its device
// removed, so that start attaches it again instead of restarting.
func TestEnsureLeavesAgentHomeThatFailsToAttachForNextStart(t *testing.T) {
	var events []string
	meta := testProject(t)
	devices := expectedDisks(meta)
	delete(devices, "codex-home")
	runtime := &recordingRuntime{
		events: &events, available: true, state: project.ContainerStateRunning, devices: devices, attachErr: errors.New("attach failed"),
	}

	if err := newTestService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatalf("Ensure() = %v, want the run to go on", err)
	}
	if !slices.Contains(events, "runtime remove project-1 codex-home") || slices.Contains(events, "runtime restart project-1") ||
		slices.Contains(events, "runtime stop project-1") {
		t.Fatalf("a failed live attach was not left for the next start: %q", events)
	}
}

// A request canceled while new mounts are attached does not leave the
// container stopped or half-mounted: the change finishes.
func TestEnsureFinishesMountChangesAfterTheRequestIsCanceled(t *testing.T) {
	var events []string
	meta := testProject(t)
	devices := expectedDisks(meta)
	delete(devices, "workspace")
	delete(devices, "codex-home")
	runtime := &recordingRuntime{events: &events, available: true, state: project.ContainerStateStopped, devices: devices, honorCancel: true}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := newTestService(runtime, &events).Ensure(ctx, meta); err != nil {
		t.Fatalf("Ensure(canceled) = %v", err)
	}
	if runtime.state != project.ContainerStateRunning {
		t.Fatalf("container left %v: %q", runtime.state, events)
	}
	for _, device := range []string{"workspace", "codex-home"} {
		if _, ok := runtime.devices[device]; !ok {
			t.Fatalf("%s was not attached: %q", device, events)
		}
	}
}
