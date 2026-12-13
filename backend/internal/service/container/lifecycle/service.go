// Package lifecycle owns project-container state transitions and launch-time
// orchestration without depending on LXD or host-filesystem details.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

const (
	containerWorkspacePath = "/workspace"
	agentHomeDirName       = "agent-home"
)

// mountChangeTimeout bounds migrating, attaching, and restarting for new
// mounts once it has begun. It does not end with the request that started
// it: a container left stopped or half-mounted would not start again.
const mountChangeTimeout = 5 * time.Minute

var ErrContainerBusy = errors.New("container has an active agent process")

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

type WorkspacePreparer interface {
	PrepareProject(path string) error
	Prepare(path string) error
}

type ResourceEnsurer interface {
	Ensure(ctx context.Context, containerName string) error
	SetLimits(ctx context.Context, containerName, cpu, memory, disk string) error
}

type LaunchProvisioner interface {
	Provision(ctx context.Context, containerName, displayName string)
}

type ProfileSource interface {
	Snapshot() []provisioning.Profile
}

type Service struct {
	runtime     Runtime
	image       string
	workspace   WorkspacePreparer
	resources   ResourceEnsurer
	provisioner LaunchProvisioner
	profiles    ProfileSource
}

func NewService(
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

func (s *Service) Available() bool {
	return s.runtime.Available()
}

func (s *Service) Busy(ctx context.Context, containerName string) (bool, error) {
	if !s.runtime.Available() {
		return false, errors.New("lxc not available")
	}
	return s.runtime.Busy(ctx, containerName)
}

type durableMount struct {
	device          string
	hostPath        string
	containerPath   string
	migrateExisting bool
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
		if err := s.preparePrivateDirectory(agentRoot); err != nil {
			return fmt.Errorf("prepare agent home: %w", err)
		}
		for _, mount := range mounts {
			if !mount.migrateExisting {
				continue
			}
			if err := s.preparePrivateDirectory(mount.hostPath); err != nil {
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
				if err := s.preparePrivateDirectory(agentRoot); err != nil {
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
	if err := s.preparePrivateDirectory(agentRoot); err != nil {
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

func (s *Service) profileSnapshot() []provisioning.Profile {
	if s.profiles == nil {
		return nil
	}
	return s.profiles.Snapshot()
}

func persistentMounts(project project.Meta, profiles []provisioning.Profile) ([]durableMount, string, error) {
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

func containerPathsOverlap(left, right string) bool {
	left = filepath.Clean(left)
	right = filepath.Clean(right)
	return left == right || strings.HasPrefix(left, right+"/") || strings.HasPrefix(right, left+"/")
}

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

func (s *Service) migratePersistentState(ctx context.Context, container string, changes []durableMount) error {
	for _, mount := range changes {
		if !mount.migrateExisting {
			continue
		}
		empty, err := directoryEmpty(mount.hostPath)
		if err != nil {
			return fmt.Errorf("inspect %s: %w", mount.hostPath, err)
		}
		if !empty {
			if err := s.preparePrivateDirectory(mount.hostPath); err != nil {
				return fmt.Errorf("prepare migrated %s: %w", mount.device, err)
			}
			continue
		}
		staging, err := os.MkdirTemp(filepath.Dir(mount.hostPath), ".migration-")
		if err != nil {
			return fmt.Errorf("stage %s migration: %w", mount.device, err)
		}
		pulled, pullErr := s.runtime.PullDirectory(ctx, container, mount.containerPath, staging)
		if pullErr == nil && pulled {
			source := filepath.Join(staging, filepath.Base(mount.containerPath))
			if err := os.Remove(mount.hostPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
				pullErr = fmt.Errorf("replace empty %s: %w", mount.hostPath, err)
			} else if err := os.Rename(source, mount.hostPath); err != nil {
				pullErr = fmt.Errorf("install migrated %s: %w", mount.device, err)
			}
		}
		_ = os.RemoveAll(staging)
		if pullErr != nil {
			return pullErr
		}
		if err := s.preparePrivateDirectory(mount.hostPath); err != nil {
			return fmt.Errorf("prepare migrated %s: %w", mount.device, err)
		}
	}
	return nil
}

func (s *Service) preparePrivateDirectory(path string) error {
	if err := s.workspace.Prepare(path); err != nil {
		return err
	}
	return os.Chmod(path, 0o700)
}

func directoryEmpty(path string) (bool, error) {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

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

func (s *Service) Start(ctx context.Context, containerName string) error {
	// Converge the resource envelope on every explicit start, not only in
	// Launch: the project service short-circuits to Start for containers
	// that already exist. Best-effort — a profile hiccup must not block
	// the start; the startup reconcile sweep retries and logs.
	_ = s.resources.Ensure(ctx, containerName)
	return s.runtime.Start(ctx, containerName)
}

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

func (s *Service) Delete(ctx context.Context, containerName string) error {
	return s.runtime.Delete(ctx, containerName)
}

func (s *Service) State(ctx context.Context, containerName string) (projectservice.ContainerState, error) {
	return s.runtime.State(ctx, containerName)
}
