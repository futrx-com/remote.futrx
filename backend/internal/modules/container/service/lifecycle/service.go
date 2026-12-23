// Package lifecycle owns project-container state transitions and launch-time
// orchestration without depending on LXD or host-filesystem details.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"strings"

	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

// Runtime is the container runtime the lifecycle drives: it creates,
// mounts, starts, stops, and deletes project containers and reports their
// state and the storage they need.
type Runtime interface {
	Available() bool
	Init(ctx context.Context, image, containerName string) error
	Disk(ctx context.Context, container, deviceName string) (hostSource, containerPath string, exists bool, err error)
	AttachDisk(ctx context.Context, container, deviceName, hostSource, containerPath string, readonly bool) error
	RemoveDevice(ctx context.Context, container, deviceName string) error
	PullDirectory(ctx context.Context, container, source, hostTarget string) (bool, error)
	Mounted(ctx context.Context, container, containerPath string) (bool, error)
	Busy(ctx context.Context, container string) (bool, error)
	EnsureBootAutostart(ctx context.Context, containerName string) error
	Start(ctx context.Context, containerName string) error
	Stop(ctx context.Context, containerName string) error
	Restart(ctx context.Context, containerName string) error
	Delete(ctx context.Context, containerName string) error
	State(ctx context.Context, containerName string) (projectservice.ContainerState, error)
	// StorageSpace reports the pool new containers are created in, with its
	// free and total bytes.
	StorageSpace(ctx context.Context) (pool string, free, total uint64, err error)
	// ImageSize reports the size in bytes of the image an alias points to.
	ImageSize(ctx context.Context, alias string) (uint64, error)
}

// WorkspacePreparer owns the host directories a container bind-mounts: it
// creates them for the container user and stages state migrated out of a
// container.
type WorkspacePreparer interface {
	// PrepareProject seeds and prepares the project workspace.
	PrepareProject(path string) error
	// Prepare creates path for the container user.
	Prepare(path string) error
	// PreparePrivate prepares path and limits it to its owner.
	PreparePrivate(path string) error
	// Empty reports whether path is missing or holds no entries.
	Empty(path string) (bool, error)
	// Stage creates an empty staging directory beside path.
	Stage(path string) (string, error)
	// Install replaces the empty directory at path with name from staging.
	Install(staging, name, path string) error
	// Discard removes a staging directory.
	Discard(staging string) error
}

// ResourceEnsurer converges the fleet-default resource profile and a
// project's own CPU, memory, and disk limits onto a container.
type ResourceEnsurer interface {
	Ensure(ctx context.Context, containerName string) error
	SetLimits(ctx context.Context, containerName, cpu, memory, disk string) error
}

// LaunchProvisioner sets up a container's agents and tooling once it runs
// with all its mounts.
type LaunchProvisioner interface {
	Provision(ctx context.Context, containerName, displayName string)
}

// ProfileSource supplies the current agent profiles, whose persistent state
// becomes the container's agent-home mounts.
type ProfileSource interface {
	Snapshot() []harnessprovisioning.Profile
}

// Service converges project containers to running instances with all their
// durable mounts, and passes the other lifecycle operations to the runtime.
type Service struct {
	runtime     Runtime
	image       string
	workspace   WorkspacePreparer
	resources   ResourceEnsurer
	provisioner LaunchProvisioner
	profiles    ProfileSource
}

// durableMount is a host folder attached to a container as a disk device.
// migrateExisting marks an agent home: whatever the container already keeps
// at its path moves into the host folder before the device first attaches.
type durableMount struct {
	device          string
	hostPath        string
	containerPath   string
	migrateExisting bool
}

// New returns a Service that launches containers from image through runtime,
// prepares their host folders with workspace, converges their resources,
// provisions them after launch, and mounts the persistent state of the
// profiles that profiles supplies. profiles may be nil.
func New(
	runtime Runtime,
	image string,
	workspace WorkspacePreparer,
	resources ResourceEnsurer,
	provisioner LaunchProvisioner,
	profiles ProfileSource,
) *Service {
	return &Service{
		runtime:     runtime,
		image:       image,
		workspace:   workspace,
		resources:   resources,
		provisioner: provisioner,
		profiles:    profiles,
	}
}

// Available reports whether the container runtime can be used on this host.
func (s *Service) Available() bool {
	return s.runtime.Available()
}

// Busy reports whether an agent process is running in the container. It
// fails when the runtime is not available.
func (s *Service) Busy(ctx context.Context, containerName string) (bool, error) {
	if !s.runtime.Available() {
		return false, errors.New("lxc not available")
	}
	return s.runtime.Busy(ctx, containerName)
}

// Ensure converges a project to one complete, running container. Project
// creation, ordinary starts, recovery, and workspace upgrades all use this
// single path.
func (s *Service) Ensure(ctx context.Context, meta project.Meta) error {
	if !s.runtime.Available() {
		return errors.New("lxc CLI not found on PATH - install LXD on the host first")
	}

	mounts, agentRoot, err := persistentMounts(meta, s.profileSnapshot())
	if err != nil {
		return err
	}

	state, err := s.runtime.State(ctx, meta.ContainerName)
	if err != nil {
		return err
	}
	if state == project.ContainerStateUnknown {
		return errors.New("container state is unknown")
	}
	created := state == project.ContainerStateMissing
	if created {
		if err := s.workspace.PrepareProject(meta.Cwd); err != nil {
			return err
		}
		if err := s.workspace.PreparePrivate(agentRoot); err != nil {
			return fmt.Errorf("prepare agent home: %w", err)
		}
		for _, mount := range mounts {
			if !mount.migrateExisting {
				continue
			}
			if err := s.workspace.PreparePrivate(mount.hostPath); err != nil {
				return fmt.Errorf("prepare %s: %w", mount.device, err)
			}
		}
		if err := s.runtime.Init(ctx, s.image, meta.ContainerName); err != nil {
			// A canceled or failed `lxc init` may still have created the instance.
			return s.rollbackNewContainer(ctx, meta.ContainerName, err)
		}
		state = project.ContainerStateStopped
	}

	changes, err := s.mountChanges(ctx, meta.ContainerName, mounts)
	if err != nil {
		return s.launchError(ctx, meta.ContainerName, created, err)
	}
	attachedLive := false
	if !created && state == project.ContainerStateRunning && len(changes) > 0 && onlyAgentHomes(changes) {
		// A running container takes new agent homes without stopping, so a
		// release that adds one never interrupts its terminals and servers.
		attached, err := s.attachRunning(ctx, meta.ContainerName, agentRoot, changes)
		if err != nil {
			return err
		}
		mounts = withoutDeferred(mounts, changes, attached)
		attachedLive = len(attached) > 0
		changes = nil
	}
	if !created && len(changes) > 0 {
		// Once the container changes, a canceled request must not leave it
		// stopped or half-mounted.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), mountChangeTimeout)
		defer cancel()
		busy, err := s.runtime.Busy(ctx, meta.ContainerName)
		if err != nil {
			return err
		}
		if busy {
			return ErrContainerBusy
		}
		for _, mount := range changes {
			if mount.migrateExisting {
				if err := s.workspace.PreparePrivate(agentRoot); err != nil {
					return fmt.Errorf("prepare agent home: %w", err)
				}
				break
			}
		}
		for _, mount := range changes {
			if !mount.migrateExisting {
				if err := s.workspace.Prepare(mount.hostPath); err != nil {
					return fmt.Errorf("prepare %s: %w", mount.device, err)
				}
			}
		}
		if state == project.ContainerStateFrozen {
			if err := s.runtime.Restart(ctx, meta.ContainerName); err != nil {
				return err
			}
			state = project.ContainerStateRunning
		}
		if state == project.ContainerStateStopped {
			if err := s.runtime.Start(ctx, meta.ContainerName); err != nil {
				return err
			}
			state = project.ContainerStateRunning
		}
		if err := s.migratePersistentState(ctx, meta.ContainerName, changes); err != nil {
			return err
		}
	}

	if len(changes) > 0 && state == project.ContainerStateRunning {
		if err := s.runtime.Stop(ctx, meta.ContainerName); err != nil {
			return s.launchError(ctx, meta.ContainerName, created, err)
		}
		state = project.ContainerStateStopped
	}
	for _, mount := range changes {
		_, _, exists, err := s.runtime.Disk(ctx, meta.ContainerName, mount.device)
		if err != nil {
			return s.launchError(ctx, meta.ContainerName, created, err)
		}
		if exists {
			if err := s.runtime.RemoveDevice(ctx, meta.ContainerName, mount.device); err != nil {
				return s.launchError(ctx, meta.ContainerName, created, err)
			}
		}
		if err := s.runtime.AttachDisk(
			ctx,
			meta.ContainerName,
			mount.device,
			mount.hostPath,
			mount.containerPath,
			false,
		); err != nil {
			return s.launchError(ctx, meta.ContainerName, created, fmt.Errorf("attach %s: %w", mount.device, err))
		}
	}

	_ = s.resources.Ensure(ctx, meta.ContainerName)
	if meta.ResourceLimits != nil {
		if err := s.resources.SetLimits(
			ctx,
			meta.ContainerName,
			meta.ResourceLimits.CPU,
			meta.ResourceLimits.Memory,
			meta.ResourceLimits.Disk,
		); err != nil {
			return s.launchError(ctx, meta.ContainerName, created, fmt.Errorf("apply resource limits: %w", err))
		}
	}

	_ = s.EnsureBootAutostart(ctx, meta.ContainerName)
	if state == project.ContainerStateFrozen {
		if err := s.runtime.Restart(ctx, meta.ContainerName); err != nil {
			return s.launchError(ctx, meta.ContainerName, created, err)
		}
		state = project.ContainerStateRunning
	}
	if state != project.ContainerStateRunning {
		if err := s.runtime.Start(ctx, meta.ContainerName); err != nil {
			// A start that outlives the CLI may still complete. Leave its
			// configured instance intact so a retry can verify the mounts.
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				return err
			}
			return s.launchError(ctx, meta.ContainerName, created, err)
		}
	}
	if err := s.verifyMounts(ctx, meta.ContainerName, mounts); err != nil {
		if created {
			return s.rollbackNewContainer(ctx, meta.ContainerName, err)
		}
		if ctx.Err() != nil {
			return err
		}
		busy, busyErr := s.runtime.Busy(ctx, meta.ContainerName)
		if busyErr != nil {
			return errors.Join(err, busyErr)
		}
		if busy {
			return errors.Join(err, ErrContainerBusy)
		}
		// Device configuration can be correct while a stale running instance
		// has not activated it. One host-side restart converges that case.
		if restartErr := s.runtime.Restart(ctx, meta.ContainerName); restartErr != nil {
			return errors.Join(err, restartErr)
		}
		if retryErr := s.verifyMounts(ctx, meta.ContainerName, mounts); retryErr != nil {
			return retryErr
		}
	}
	if created || len(changes) > 0 || attachedLive || meta.Status == project.StatusError {
		s.provisioner.Provision(ctx, meta.ContainerName, meta.Name)
	}
	return nil
}

// onlyAgentHomes reports whether every mount in changes is an agent's
// persistent home, which a running container can take without stopping.
func onlyAgentHomes(changes []durableMount) bool {
	for _, mount := range changes {
		if !mount.migrateExisting {
			return false
		}
	}
	return true
}

// attachRunning attaches the new agent homes in changes to the running
// container without stopping it, after moving anything the container
// already keeps at their paths into them, and returns those it attached.
// While an agent is busy in the container it attaches none: they wait for
// the next start, so the run that asked goes on. The attach is bounded but
// not canceled with ctx, so a canceled request cannot leave it half done. A
// home that fails to attach waits for the next start too, its device
// removed so that start attaches it again instead of restarting the
// container.
func (s *Service) attachRunning(ctx context.Context, container, agentRoot string, changes []durableMount) ([]durableMount, error) {
	busy, err := s.runtime.Busy(ctx, container)
	if err != nil {
		return nil, err
	}
	if busy {
		log.Printf("projects: %s is busy; its new agent homes attach at its next start", container)
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mountChangeTimeout)
	defer cancel()
	if err := s.workspace.PreparePrivate(agentRoot); err != nil {
		return nil, fmt.Errorf("prepare agent home: %w", err)
	}
	if err := s.migratePersistentState(ctx, container, changes); err != nil {
		return nil, err
	}
	var attached []durableMount
	for _, mount := range changes {
		if err := s.attachLive(ctx, container, mount); err != nil {
			log.Printf("projects: attach %s to running %s: %v; it attaches at the next start", mount.device, container, err)
			_ = s.runtime.RemoveDevice(ctx, container, mount.device)
			continue
		}
		attached = append(attached, mount)
	}
	return attached, nil
}

// attachLive replaces any stale device of mount with one for its host
// folder in the running container, and checks the container sees it.
func (s *Service) attachLive(ctx context.Context, container string, mount durableMount) error {
	_, _, exists, err := s.runtime.Disk(ctx, container, mount.device)
	if err != nil {
		return err
	}
	if exists {
		if err := s.runtime.RemoveDevice(ctx, container, mount.device); err != nil {
			return err
		}
	}
	if err := s.runtime.AttachDisk(ctx, container, mount.device, mount.hostPath, mount.containerPath, false); err != nil {
		return err
	}
	mounted, err := s.runtime.Mounted(ctx, container, mount.containerPath)
	if err != nil {
		return err
	}
	if !mounted {
		return fmt.Errorf("%s is not mounted at %s", mount.device, mount.containerPath)
	}
	return nil
}

// withoutDeferred returns mounts without those of changes that are not in
// attached: they wait for the next start, so nothing checks them now.
func withoutDeferred(mounts, changes, attached []durableMount) []durableMount {
	kept := make([]durableMount, 0, len(mounts))
	for _, mount := range mounts {
		if slices.Contains(changes, mount) && !slices.Contains(attached, mount) {
			continue
		}
		kept = append(kept, mount)
	}
	return kept
}

// profileSnapshot returns the current agent profiles, or none when the
// service has no profile source.
func (s *Service) profileSnapshot() []harnessprovisioning.Profile {
	if s.profiles == nil {
		return nil
	}
	return s.profiles.Snapshot()
}

// persistentMounts returns the mounts a project's container needs, its
// workspace and then each profile's persistent state under the agent-home
// folder beside the workspace, and that agent-home folder. State that two
// profiles declare identically is mounted once. It rejects a workspace that is
// not an absolute path ending in "workspace", a missing container name, and
// persistent state that is invalid or clashes with another mount's device,
// host folder, or container path.
func persistentMounts(project project.Meta, profiles []harnessprovisioning.Profile) ([]durableMount, string, error) {
	workspace := filepath.Clean(project.Cwd)
	if !filepath.IsAbs(workspace) || filepath.Base(workspace) != "workspace" {
		return nil, "", fmt.Errorf("invalid project workspace %q", project.Cwd)
	}
	if project.ContainerName == "" {
		return nil, "", errors.New("project has no container name")
	}
	agentRoot := filepath.Join(filepath.Dir(workspace), agentHomeDirName)
	mounts := []durableMount{{
		device: "workspace", hostPath: workspace, containerPath: containerWorkspacePath,
	}}
	for _, profile := range profiles {
		for _, state := range profile.PersistentState {
			if err := state.Validate(); err != nil {
				return nil, "", fmt.Errorf("invalid persistent state for agent %q: %w", profile.ID, err)
			}
			// Agents of one CLI family share a folder by declaring it
			// identically; it is mounted once.
			if slices.ContainsFunc(mounts, func(mount durableMount) bool {
				return mount.device == state.Device && mount.hostPath == filepath.Join(agentRoot, state.HostDirectory) &&
					mount.containerPath == state.ContainerPath
			}) {
				continue
			}
			for _, mount := range mounts {
				if mount.device == state.Device || mount.hostPath == filepath.Join(agentRoot, state.HostDirectory) ||
					containerPathsOverlap(mount.containerPath, state.ContainerPath) {
					return nil, "", fmt.Errorf("persistent state for agent %q conflicts with mount %q", profile.ID, mount.device)
				}
			}
			mounts = append(mounts, durableMount{
				device:          state.Device,
				hostPath:        filepath.Join(agentRoot, state.HostDirectory),
				containerPath:   state.ContainerPath,
				migrateExisting: true,
			})
		}
	}
	return mounts, agentRoot, nil
}

// containerPathsOverlap reports whether two container paths are the same or
// one lies inside the other.
func containerPathsOverlap(left, right string) bool {
	left = filepath.Clean(left)
	right = filepath.Clean(right)
	return left == right || strings.HasPrefix(left, right+"/") || strings.HasPrefix(right, left+"/")
}

// mountChanges returns the mounts whose device is missing from the container
// or points at another host folder or container path.
func (s *Service) mountChanges(ctx context.Context, container string, mounts []durableMount) ([]durableMount, error) {
	changes := make([]durableMount, 0, len(mounts))
	for _, mount := range mounts {
		source, path, exists, err := s.runtime.Disk(ctx, container, mount.device)
		if err != nil {
			return nil, err
		}
		if !exists || filepath.Clean(source) != filepath.Clean(mount.hostPath) || filepath.Clean(path) != filepath.Clean(mount.containerPath) {
			changes = append(changes, mount)
		}
	}
	return changes, nil
}

// migratePersistentState moves what the container keeps at the path of each
// agent home in changes into its host folder, and limits the folder to its
// owner. A folder that already holds entries keeps them and gets nothing
// from the container. Otherwise the container's directory is pulled into a
// staging directory beside the folder and, when it exists, installed in the
// folder's place.
func (s *Service) migratePersistentState(ctx context.Context, container string, changes []durableMount) error {
	for _, mount := range changes {
		if !mount.migrateExisting {
			continue
		}
		empty, err := s.workspace.Empty(mount.hostPath)
		if err != nil {
			return fmt.Errorf("inspect %s: %w", mount.hostPath, err)
		}
		if !empty {
			if err := s.workspace.PreparePrivate(mount.hostPath); err != nil {
				return fmt.Errorf("prepare migrated %s: %w", mount.device, err)
			}
			continue
		}
		staging, err := s.workspace.Stage(mount.hostPath)
		if err != nil {
			return fmt.Errorf("stage %s migration: %w", mount.device, err)
		}
		pulled, pullErr := s.runtime.PullDirectory(ctx, container, mount.containerPath, staging)
		if pullErr == nil && pulled {
			if err := s.workspace.Install(staging, filepath.Base(mount.containerPath), mount.hostPath); err != nil {
				pullErr = fmt.Errorf("install migrated %s: %w", mount.device, err)
			}
		}
		_ = s.workspace.Discard(staging)
		if pullErr != nil {
			return pullErr
		}
		if err := s.workspace.PreparePrivate(mount.hostPath); err != nil {
			return fmt.Errorf("prepare migrated %s: %w", mount.device, err)
		}
	}
	return nil
}

// verifyMounts checks that every mount is active inside the container.
func (s *Service) verifyMounts(ctx context.Context, container string, mounts []durableMount) error {
	for _, mount := range mounts {
		mounted, err := s.runtime.Mounted(ctx, container, mount.containerPath)
		if err != nil {
			return err
		}
		if !mounted {
			return fmt.Errorf("required mount %s is not active at %s", mount.device, mount.containerPath)
		}
	}
	return nil
}

// launchError returns cause, first deleting the container when this Ensure
// created it.
func (s *Service) launchError(ctx context.Context, containerName string, created bool, cause error) error {
	if created {
		// Restore MISSING so the next recovery retries the complete sequence.
		return s.rollbackNewContainer(ctx, containerName, cause)
	}
	return cause
}

// rollbackNewContainer restores the pre-create invariant: when provisioning a
// new instance fails, the next Start must observe MISSING and retry the complete
// convergence sequence. Cleanup deliberately outlives request cancellation; the
// runtime's own delete deadline keeps it bounded.
func (s *Service) rollbackNewContainer(ctx context.Context, containerName string, cause error) error {
	if rollbackErr := s.runtime.Delete(context.WithoutCancel(ctx), containerName); rollbackErr != nil {
		return errors.Join(cause, fmt.Errorf("rollback launched container: %w", rollbackErr))
	}
	return cause
}

// EnsureBootAutostart makes the container start when the host boots. It
// fails when the runtime is not available.
func (s *Service) EnsureBootAutostart(ctx context.Context, containerName string) error {
	if !s.runtime.Available() {
		return errors.New("lxc not available")
	}
	return s.runtime.EnsureBootAutostart(ctx, containerName)
}

// EnsureResources converges the fleet-default resource envelope (managed
// LXD profile) onto a container. Exposed so the project service's startup
// reconcile can converge the whole fleet — every deploy restarts the
// backend, so `update.sh` alone brings any box's containers to the pins.
func (s *Service) EnsureResources(ctx context.Context, containerName string) error {
	if !s.runtime.Available() {
		return errors.New("lxc not available")
	}
	return s.resources.Ensure(ctx, containerName)
}

// SetResourceLimits converges the fleet-default resource envelope onto the
// container and then applies the project's CPU, memory, and disk limits. It
// fails when the runtime is not available.
func (s *Service) SetResourceLimits(
	ctx context.Context,
	containerName string,
	limits project.ContainerLimits,
) error {
	if !s.runtime.Available() {
		return errors.New("lxc not available")
	}
	if err := s.resources.Ensure(ctx, containerName); err != nil {
		return err
	}
	return s.resources.SetLimits(ctx, containerName, limits.CPU, limits.Memory, limits.Disk)
}

// Start starts the container after converging its resource envelope, best
// effort.
func (s *Service) Start(ctx context.Context, containerName string) error {
	// Converge the resource envelope on every explicit start, not only in
	// Launch: the project service short-circuits to Start for containers
	// that already exist. Best-effort — a profile hiccup must not block
	// the start; the startup reconcile sweep retries and logs.
	_ = s.resources.Ensure(ctx, containerName)
	return s.runtime.Start(ctx, containerName)
}

// Stop stops the container.
func (s *Service) Stop(ctx context.Context, containerName string) error {
	return s.runtime.Stop(ctx, containerName)
}

// Restart force-restarts a container from the host — the regain-control
// path for a workspace wedged at its resource limits (a host-kernel kill
// needs no cooperation from processes inside). Converges the resource
// envelope after the fresh boot.
func (s *Service) Restart(ctx context.Context, containerName string) error {
	if !s.runtime.Available() {
		return errors.New("lxc not available")
	}
	if err := s.runtime.Restart(ctx, containerName); err != nil {
		return err
	}
	_ = s.resources.Ensure(ctx, containerName)
	return nil
}

// Delete deletes the container.
func (s *Service) Delete(ctx context.Context, containerName string) error {
	return s.runtime.Delete(ctx, containerName)
}

// State reports the container's current state.
func (s *Service) State(ctx context.Context, containerName string) (projectservice.ContainerState, error) {
	return s.runtime.State(ctx, containerName)
}

// CheckCapacity reports project.ErrInsufficientStorage when the storage
// pool cannot hold one more container from the base image. The image is
// published uncompressed, so its size is close to what unpacking it writes.
//
// It is a preflight, not a guarantee: when the pool or the image cannot be
// measured it allows the create and leaves `lxc init` to report a real failure.
func (s *Service) CheckCapacity(ctx context.Context) error {
	if !s.runtime.Available() {
		return nil
	}
	pool, free, _, err := s.runtime.StorageSpace(ctx)
	if err != nil {
		log.Printf("lifecycle: skipping capacity check: %v", err)
		return nil
	}
	imageSize, err := s.runtime.ImageSize(ctx, s.image)
	if err != nil {
		log.Printf("lifecycle: skipping capacity check: %v", err)
		return nil
	}
	need := imageSize + containerHeadroomBytes
	if free >= need {
		return nil
	}
	return fmt.Errorf(
		"%w: %s free in LXD storage pool %q, a new project needs about %s; free up space on the server and try again",
		project.ErrInsufficientStorage, formatGiB(free), pool, formatGiB(need),
	)
}

// formatGiB formats a byte count in GiB with one decimal, such as "2.5 GiB".
func formatGiB(bytes uint64) string {
	return fmt.Sprintf("%.1f GiB", float64(bytes)/(1<<30))
}
