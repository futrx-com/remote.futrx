package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/container/integration/hostfs"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/lifecycle"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// lifecycleDisk is a disk device the fake runtime holds.
type lifecycleDisk struct{ source, path string }

// lifecycleRecordingRuntime is a fake lifecycle.Runtime that records each
// call in events and keeps the container's state and devices.
type lifecycleRecordingRuntime struct {
	events    *[]string
	available bool
	state     projectservice.ContainerState
	devices   map[string]lifecycleDisk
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

func (r *lifecycleRecordingRuntime) Available() bool {
	*r.events = append(*r.events, "runtime available")
	return r.available
}
func (r *lifecycleRecordingRuntime) StorageSpace(context.Context) (string, uint64, uint64, error) {
	*r.events = append(*r.events, "runtime storage space")
	return "default", r.free, r.free * 2, r.spaceErr
}
func (r *lifecycleRecordingRuntime) ImageSize(_ context.Context, alias string) (uint64, error) {
	*r.events = append(*r.events, "runtime image size "+alias)
	return r.imageSize, r.imageErr
}
func (r *lifecycleRecordingRuntime) Init(_ context.Context, image, container string) error {
	*r.events = append(*r.events, "runtime init "+image+" "+container)
	if r.initErr == nil {
		r.state = project.ContainerStateStopped
	}
	return r.initErr
}
func (r *lifecycleRecordingRuntime) Disk(_ context.Context, container, name string) (string, string, bool, error) {
	*r.events = append(*r.events, "runtime disk "+container+" "+name)
	disk, ok := r.devices[name]
	return disk.source, disk.path, ok, nil
}
func (r *lifecycleRecordingRuntime) AttachDisk(ctx context.Context, container, name, source, path string, _ bool) error {
	if r.honorCancel && ctx.Err() != nil {
		return ctx.Err()
	}
	*r.events = append(*r.events, "runtime attach "+container+" "+name+" "+source+" "+path)
	if r.attachErr == nil {
		if r.devices == nil {
			r.devices = make(map[string]lifecycleDisk)
		}
		r.devices[name] = lifecycleDisk{source: source, path: path}
	}
	return r.attachErr
}
func (r *lifecycleRecordingRuntime) RemoveDevice(_ context.Context, container, name string) error {
	*r.events = append(*r.events, "runtime remove "+container+" "+name)
	delete(r.devices, name)
	return nil
}
func (r *lifecycleRecordingRuntime) PullDirectory(_ context.Context, container, source, target string) (bool, error) {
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
func (r *lifecycleRecordingRuntime) Mounted(_ context.Context, container, path string) (bool, error) {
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
func (r *lifecycleRecordingRuntime) Busy(context.Context, string) (bool, error) { return r.busy, nil }
func (r *lifecycleRecordingRuntime) EnsureBootAutostart(_ context.Context, container string) error {
	*r.events = append(*r.events, "runtime autostart "+container)
	return nil
}
func (r *lifecycleRecordingRuntime) Start(ctx context.Context, container string) error {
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
func (r *lifecycleRecordingRuntime) Stop(ctx context.Context, container string) error {
	if r.honorCancel && ctx.Err() != nil {
		return ctx.Err()
	}
	*r.events = append(*r.events, "runtime stop "+container)
	r.state = project.ContainerStateStopped
	return nil
}
func (r *lifecycleRecordingRuntime) Restart(_ context.Context, container string) error {
	*r.events = append(*r.events, "runtime restart "+container)
	r.state = project.ContainerStateRunning
	return nil
}
func (r *lifecycleRecordingRuntime) Delete(_ context.Context, container string) error {
	*r.events = append(*r.events, "runtime delete "+container)
	if r.deleteErr == nil {
		r.state = project.ContainerStateMissing
	}
	return r.deleteErr
}
func (r *lifecycleRecordingRuntime) State(_ context.Context, container string) (projectservice.ContainerState, error) {
	*r.events = append(*r.events, "runtime state "+container)
	return r.state, nil
}

// lifecycleRecordingWorkspace records each call in events and does the real
// host-folder work through the hostfs adapter, for the test user.
type lifecycleRecordingWorkspace struct {
	host   *hostfs.WorkspacePreparer
	events *[]string
}

func (w lifecycleRecordingWorkspace) PrepareProject(path string) error {
	*w.events = append(*w.events, "prepare project "+path)
	return w.host.PrepareProject(path)
}

func (w lifecycleRecordingWorkspace) Prepare(path string) error {
	*w.events = append(*w.events, "prepare "+path)
	return w.host.Prepare(path)
}

func (w lifecycleRecordingWorkspace) PreparePrivate(path string) error {
	*w.events = append(*w.events, "prepare private "+path)
	return w.host.PreparePrivate(path)
}

func (w lifecycleRecordingWorkspace) Empty(path string) (bool, error) {
	*w.events = append(*w.events, "empty "+path)
	return w.host.Empty(path)
}

func (w lifecycleRecordingWorkspace) Stage(path string) (string, error) {
	*w.events = append(*w.events, "stage "+path)
	return w.host.Stage(path)
}

func (w lifecycleRecordingWorkspace) Install(staging, name, path string) error {
	*w.events = append(*w.events, "install "+name+" "+path)
	return w.host.Install(staging, name, path)
}

func (w lifecycleRecordingWorkspace) Discard(staging string) error {
	*w.events = append(*w.events, "discard "+staging)
	return w.host.Discard(staging)
}

// lifecycleRecordingResources is a fake lifecycle.ResourceEnsurer that
// records each call in events.
type lifecycleRecordingResources struct{ events *[]string }

func (r lifecycleRecordingResources) Ensure(_ context.Context, container string) error {
	*r.events = append(*r.events, "resources "+container)
	return nil
}
func (r lifecycleRecordingResources) SetLimits(_ context.Context, container, cpu, memory, disk string) error {
	*r.events = append(*r.events, "limits "+container+" "+cpu+" "+memory+" "+disk)
	return nil
}

// lifecycleRecordingProvisioner is a fake lifecycle.LaunchProvisioner that
// records each call in events.
type lifecycleRecordingProvisioner struct{ events *[]string }

func (p lifecycleRecordingProvisioner) Provision(_ context.Context, container, name string) {
	*p.events = append(*p.events, "provision "+container+" "+name)
}

// lifecycleProfileSource is a lifecycle.ProfileSource with fixed profiles.
type lifecycleProfileSource struct{ profiles []harnessprovisioning.Profile }

func (s lifecycleProfileSource) Snapshot() []harnessprovisioning.Profile { return s.profiles }

// lifecycleProfiles returns the agent profiles most tests run with, each
// with one persistent home.
func lifecycleProfiles() []harnessprovisioning.Profile {
	return []harnessprovisioning.Profile{
		{ID: "claude", PersistentState: []harnessprovisioning.PersistentDirectory{{Device: "claude-home", HostDirectory: "claude", ContainerPath: "/root/.claude"}}},
		{ID: "codex", PersistentState: []harnessprovisioning.PersistentDirectory{{Device: "codex-home", HostDirectory: "codex", ContainerPath: "/root/.codex"}}},
		{ID: "kimi", PersistentState: []harnessprovisioning.PersistentDirectory{{Device: "kimi-home", HostDirectory: "kimi", ContainerPath: "/root/.kimi-code"}}},
		{ID: "antigravity", PersistentState: []harnessprovisioning.PersistentDirectory{{Device: "antigravity-home", HostDirectory: "antigravity", ContainerPath: "/root/.gemini/antigravity-cli"}}},
	}
}

// lifecycleProject returns a project whose workspace lies in a fresh
// temporary folder.
func lifecycleProject(t *testing.T) project.Meta {
	t.Helper()
	return project.Meta{
		Name:          "My Project",
		Cwd:           filepath.Join(t.TempDir(), "project", "workspace"),
		ContainerName: "project-1",
	}
}

// lifecycleNewService returns a service over runtime with lifecycleProfiles,
// recording the other collaborators' calls in events.
func lifecycleNewService(runtime *lifecycleRecordingRuntime, events *[]string) *lifecycle.Service {
	return lifecycleNewServiceWithProfiles(runtime, events, lifecycleProfiles())
}

// lifecycleNewServiceWithProfiles returns a service over runtime that mounts
// the persistent state of profiles, recording the other collaborators' calls
// in events.
func lifecycleNewServiceWithProfiles(
	runtime *lifecycleRecordingRuntime,
	events *[]string,
	profiles []harnessprovisioning.Profile,
) *lifecycle.Service {
	return lifecycle.New(
		runtime,
		"local:remote-base",
		lifecycleRecordingWorkspace{host: hostfs.NewWorkspacePreparer(os.Getuid(), os.Getgid()), events: events},
		lifecycleRecordingResources{events: events},
		lifecycleRecordingProvisioner{events: events},
		lifecycleProfileSource{profiles: profiles},
	)
}

// lifecycleAgentHome returns the host folder of an agent's persistent state:
// a folder named after it under agent-home, beside the project workspace.
func lifecycleAgentHome(meta project.Meta, hostDirectory string) string {
	return filepath.Join(filepath.Dir(meta.Cwd), "agent-home", hostDirectory)
}

// lifecycleExpectedDisks returns the devices a converged container of meta
// holds with lifecycleProfiles.
func lifecycleExpectedDisks(meta project.Meta) map[string]lifecycleDisk {
	return map[string]lifecycleDisk{
		"workspace":        {source: meta.Cwd, path: "/workspace"},
		"claude-home":      {source: lifecycleAgentHome(meta, "claude"), path: "/root/.claude"},
		"codex-home":       {source: lifecycleAgentHome(meta, "codex"), path: "/root/.codex"},
		"kimi-home":        {source: lifecycleAgentHome(meta, "kimi"), path: "/root/.kimi-code"},
		"antigravity-home": {source: lifecycleAgentHome(meta, "antigravity"), path: "/root/.gemini/antigravity-cli"},
	}
}

func TestLifecycleEnsureCreatesStoppedContainerThenAttachesAndValidatesAllDurableMounts(t *testing.T) {
	var events []string
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateMissing}
	meta := lifecycleProject(t)

	if err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta); err != nil {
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

// A profile added later gets its persistent state mounted as an agent home
// with no change to the lifecycle: the home is private and attached.
func TestLifecyclePersistentMountsIncludeFutureProfileStateWithoutLifecycleChanges(t *testing.T) {
	var events []string
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateMissing}
	meta := lifecycleProject(t)
	profiles := append(lifecycleProfiles(), harnessprovisioning.Profile{
		ID: "future-agent",
		PersistentState: []harnessprovisioning.PersistentDirectory{{
			Device: "future-home", HostDirectory: "future", ContainerPath: "/root/.future",
		}},
	})

	if err := lifecycleNewServiceWithProfiles(runtime, &events, profiles).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	wantHost := lifecycleAgentHome(meta, "future")
	if !slices.Contains(events, "runtime attach project-1 future-home "+wantHost+" /root/.future") {
		t.Fatalf("future state mount missing: %q", events)
	}
	if !slices.Contains(events, "prepare private "+wantHost) {
		t.Fatalf("future state was not prepared as an agent home: %q", events)
	}
}

func TestLifecyclePersistentMountsShareAFolderDeclaredAlike(t *testing.T) {
	var events []string
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateMissing}
	meta := lifecycleProject(t)
	shared := harnessprovisioning.PersistentDirectory{Device: "family-home", HostDirectory: "family", ContainerPath: "/root/.family"}
	profiles := append(lifecycleProfiles(),
		harnessprovisioning.Profile{ID: "family-one", PersistentState: []harnessprovisioning.PersistentDirectory{shared}},
		harnessprovisioning.Profile{ID: "family-two", PersistentState: []harnessprovisioning.PersistentDirectory{shared}},
	)

	if err := lifecycleNewServiceWithProfiles(runtime, &events, profiles).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, event := range events {
		if strings.HasPrefix(event, "runtime attach project-1 family-home ") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("the shared folder is mounted %d times: %q", count, events)
	}

	profiles = append(profiles, harnessprovisioning.Profile{ID: "family-three", PersistentState: []harnessprovisioning.PersistentDirectory{{
		Device: "family-home", HostDirectory: "family", ContainerPath: "/root/.elsewhere",
	}}})
	events = nil
	runtime = &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateMissing}
	err := lifecycleNewServiceWithProfiles(runtime, &events, profiles).Ensure(context.Background(), meta)
	if err == nil || !strings.Contains(err.Error(), `persistent state for agent "family-three"`) {
		t.Fatalf("Ensure() = %v, want a device declared differently rejected", err)
	}
}

func TestLifecyclePersistentMountsRejectInvalidAndOverlappingProfileState(t *testing.T) {
	meta := lifecycleProject(t)
	for name, profiles := range map[string][]harnessprovisioning.Profile{
		"unsafe host":      {{ID: "future", PersistentState: []harnessprovisioning.PersistentDirectory{{Device: "future-home", HostDirectory: "../future", ContainerPath: "/root/.future"}}}},
		"workspace device": {{ID: "future", PersistentState: []harnessprovisioning.PersistentDirectory{{Device: "workspace", HostDirectory: "future", ContainerPath: "/root/.future"}}}},
		"overlapping targets": {{ID: "future", PersistentState: []harnessprovisioning.PersistentDirectory{
			{Device: "future-home", HostDirectory: "future", ContainerPath: "/root/.future"},
			{Device: "future-cache", HostDirectory: "future-cache", ContainerPath: "/root/.future/cache"},
		}}},
	} {
		t.Run(name, func(t *testing.T) {
			var events []string
			runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateMissing}
			err := lifecycleNewServiceWithProfiles(runtime, &events, profiles).Ensure(context.Background(), meta)
			if err == nil || !strings.Contains(err.Error(), `persistent state for agent "future"`) {
				t.Fatalf("Ensure() = %v, want the invalid state rejected", err)
			}
		})
	}
}

func TestLifecycleEnsureRunningHealthyContainerDoesNotRestart(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	runtime := &lifecycleRecordingRuntime{
		events: &events, available: true, state: project.ContainerStateRunning,
		devices: lifecycleExpectedDisks(meta),
	}

	if err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(events, "runtime stop project-1") || slices.Contains(events, "runtime start project-1") {
		t.Fatalf("healthy container restarted: %q", events)
	}
}

func TestLifecycleEnsureRestartsConfiguredButInactiveMountWhenProjectIsIdle(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	runtime := &lifecycleRecordingRuntime{
		events: &events, available: true, state: project.ContainerStateRunning,
		devices: lifecycleExpectedDisks(meta), mountMiss: 1,
	}

	if err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(events, "runtime restart project-1") {
		t.Fatalf("inactive mount was not repaired: %q", events)
	}
}

func TestLifecycleEnsureDoesNotRestartConfiguredButInactiveMountWhileAgentIsBusy(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	runtime := &lifecycleRecordingRuntime{
		events: &events, available: true, state: project.ContainerStateRunning,
		devices: lifecycleExpectedDisks(meta), mountMiss: 1, busy: true,
	}

	err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta)
	if !errors.Is(err, lifecycle.ErrContainerBusy) {
		t.Fatalf("error = %v, want busy", err)
	}
	if slices.Contains(events, "runtime restart project-1") {
		t.Fatalf("busy container was restarted: %q", events)
	}
}

func TestLifecycleEnsureRepairsRunningContainerWithMissingWorkspaceMount(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	devices := lifecycleExpectedDisks(meta)
	delete(devices, "workspace")
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, devices: devices}

	if err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if runtime.devices["workspace"].source != meta.Cwd {
		t.Fatalf("workspace device = %#v", runtime.devices["workspace"])
	}
	if !slices.Contains(events, "runtime stop project-1") || !slices.Contains(events, "runtime start project-1") {
		t.Fatalf("repair did not restart container: %q", events)
	}
}

func TestLifecycleEnsureMigratesLegacyAgentHomeBeforeAttachingPersistentDisk(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	devices := lifecycleExpectedDisks(meta)
	delete(devices, "codex-home")
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, devices: devices}

	if err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta); err != nil {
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

func TestLifecycleEnsureDoesNotMutateLegacyContainerWhileAgentIsBusy(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, busy: true}

	err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta)
	if !errors.Is(err, lifecycle.ErrContainerBusy) {
		t.Fatalf("error = %v, want busy", err)
	}
	if slices.Contains(events, "runtime stop project-1") {
		t.Fatalf("busy container was stopped: %q", events)
	}
}

func TestLifecycleEnsureRollsBackNewContainerWhenAttachmentFails(t *testing.T) {
	var events []string
	wantErr := errors.New("attach failed")
	runtime := &lifecycleRecordingRuntime{
		events: &events, available: true, state: project.ContainerStateMissing, attachErr: wantErr,
	}

	err := lifecycleNewService(runtime, &events).Ensure(context.Background(), lifecycleProject(t))
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if runtime.state != project.ContainerStateMissing {
		t.Fatalf("state = %q, want missing after rollback", runtime.state)
	}
}

func TestLifecycleEnsureReportsProvisioningAndRollbackFailures(t *testing.T) {
	var events []string
	attachErr := errors.New("attach failed")
	deleteErr := errors.New("delete failed")
	runtime := &lifecycleRecordingRuntime{
		events: &events, available: true, state: project.ContainerStateMissing,
		attachErr: attachErr, deleteErr: deleteErr,
	}

	err := lifecycleNewService(runtime, &events).Ensure(context.Background(), lifecycleProject(t))
	if !errors.Is(err, attachErr) || !errors.Is(err, deleteErr) {
		t.Fatalf("error = %v, want joined attachment and rollback failures", err)
	}
}

func TestLifecycleUnconfirmedStartKeepsNewInstanceForRecovery(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	runtime := &lifecycleRecordingRuntime{
		events: &events, available: true, state: project.ContainerStateMissing, startErr: context.DeadlineExceeded,
	}
	svc := lifecycleNewService(runtime, &events)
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
func TestLifecycleEnsureAttachesNewAgentHomeToRunningContainerWithoutRestart(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	devices := lifecycleExpectedDisks(meta)
	delete(devices, "codex-home")
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, devices: devices}

	if err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta); err != nil {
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
func TestLifecycleEnsureLeavesNewAgentHomeForNextStartWhileAgentIsBusy(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	devices := lifecycleExpectedDisks(meta)
	delete(devices, "codex-home")
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateRunning, devices: devices, busy: true}

	if err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta); err != nil {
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
func TestLifecycleEnsureLeavesAgentHomeThatFailsToAttachForNextStart(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	devices := lifecycleExpectedDisks(meta)
	delete(devices, "codex-home")
	runtime := &lifecycleRecordingRuntime{
		events: &events, available: true, state: project.ContainerStateRunning, devices: devices, attachErr: errors.New("attach failed"),
	}

	if err := lifecycleNewService(runtime, &events).Ensure(context.Background(), meta); err != nil {
		t.Fatalf("Ensure() = %v, want the run to go on", err)
	}
	if !slices.Contains(events, "runtime remove project-1 codex-home") || slices.Contains(events, "runtime restart project-1") ||
		slices.Contains(events, "runtime stop project-1") {
		t.Fatalf("a failed live attach was not left for the next start: %q", events)
	}
}

// A request canceled while new mounts are attached does not leave the
// container stopped or half-mounted: the change finishes.
func TestLifecycleEnsureFinishesMountChangesAfterTheRequestIsCanceled(t *testing.T) {
	var events []string
	meta := lifecycleProject(t)
	devices := lifecycleExpectedDisks(meta)
	delete(devices, "workspace")
	delete(devices, "codex-home")
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, state: project.ContainerStateStopped, devices: devices, honorCancel: true}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := lifecycleNewService(runtime, &events).Ensure(ctx, meta); err != nil {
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
