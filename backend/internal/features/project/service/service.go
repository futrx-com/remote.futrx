package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	permission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/version"
)

// Service manages project records, membership, secrets, and container lifecycle.
type Service struct {
	repo               Repository
	chats              ChatCleanup
	containerLifecycle ContainerLifecycle
	containerInspector ContainerInspector
	containerNetwork   ContainerNetwork
	containerListeners ContainerListeners
	containerSetup     ContainerSetup
	audit              audit.Recorder

	// authorizer guards the entry points that carry a project permission.
	authorizer Authorizer

	// requireLifecycle and requireAccess are the bound permission checks. They
	// are built in New after options, so they capture the final authorizer.
	requireLifecycle projectAuthorizer
	requireAccess    projectAuthorizer

	// workspace guards the workspace tools the project exposes, such as its
	// browser ports. It is built in New after options from the same
	// authorizer, so a project without one admits only the system actor here
	// too.
	workspace *workspaceaccessservice.Service

	// access owns per-project membership and email normalization.
	access *accessList

	// secrets owns the project's environment variables and their propagation
	// to the workspace .env file and the container environment.
	secrets *secretStore

	// runState serializes container run-state transitions per project so a
	// container deleted out-of-band (e.g. a workspace recycle onto a new base
	// image) is relaunched exactly once even under concurrent prompts. It also
	// keeps an explicit stop, restart, or delete from racing an agent-triggered
	// recovery. Different projects remain independent.
	runState          keyedMutex
	containerRestorer func(context.Context, string) error
	containerUpgrader func(context.Context, string)
}

var resourceSizePattern = regexp.MustCompile(`^[1-9][0-9]*(MiB|GiB|TiB)$`)

// New opens project metadata with the default workspace root.
func New(
	repo Repository,
	containers ContainerDependencies,
	secrets SecretsRepository,
	access AccessRepository,
	options ...Option,
) *Service {
	service := &Service{
		repo:               repo,
		containerLifecycle: containers.Lifecycle,
		containerInspector: containers.Inspector,
		containerNetwork:   containers.Network,
		containerListeners: containers.Listeners,
		containerSetup:     containers.Setup,
		authorizer:         permission.SystemOnlyAuthorizer{},
		access:             newAccessList(access),
		secrets:            newSecretStore(secrets, containers.Environment),
		audit:              audit.Nop{},
	}
	for _, option := range options {
		if option != nil {
			option(service)
		}
	}
	service.requireLifecycle = bind(service.authorizer, project.PermissionLifecycleManage)
	service.requireAccess = bind(service.authorizer, project.PermissionAccessManage)
	service.workspace = workspaceaccessservice.New(service.authorizer)
	return service
}

// StartForHarness keeps a failed project script from blocking the agent needed
// to repair it. Infrastructure errors still stop preparation, and bypass is
// permitted only after checking that the container is actually running.
func (s *Service) StartForHarness(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	if m.NeedsSetupRepair() && s.containerLifecycle != nil {
		state, err := s.containerLifecycle.State(ctx, m.ContainerName)
		if err != nil {
			return Meta{}, err
		}
		if state == project.ContainerStateRunning {
			if err := s.containerLifecycle.Ensure(ctx, m); err != nil {
				return s.setStartError(ctx, id, err)
			}
			return m, nil
		}
	}
	m, converged, err := s.startLocked(ctx, id)
	if converged || err != nil {
		s.record(ctx, audit.ActionProjectContainerStart, auditProjectTarget(id, m), nil, err)
	}
	if errors.Is(err, project.ErrSetupFailed) && m.NeedsSetupRepair() && ctx.Err() == nil && s.containerLifecycle != nil {
		state, stateErr := s.containerLifecycle.State(ctx, m.ContainerName)
		if stateErr == nil && state == project.ContainerStateRunning {
			return m, nil
		}
	}
	return m, err
}

// ClaimSetupRepair records admission before an agent can run. There is one
// automatic attempt per failed container setup; explicit Start still retries
// setup, and a later container replacement starts a new recovery opportunity.
func (s *Service) ClaimSetupRepair(ctx context.Context, id ID, chatID string) (bool, error) {
	if !ValidID(id) {
		return false, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	claimed := false
	meta, err := s.repo.Get(ctx, id)
	if err != nil {
		return false, err
	}
	if s.containerLifecycle == nil {
		return false, nil
	}
	state, err := s.containerLifecycle.State(ctx, meta.ContainerName)
	if err != nil {
		return false, err
	}
	if state != project.ContainerStateRunning {
		return false, nil
	}
	busy, err := s.containerLifecycle.Busy(ctx, meta.ContainerName)
	if err != nil || busy {
		return false, err
	}
	_, err = s.repo.Update(ctx, id, func(m *Meta) {
		if m.NeedsSetupRepair() && (m.SetupRepair == nil || m.SetupRepair.State == "blocked") {
			m.SetupRepair = &SetupRepair{ChatID: chatID, State: "running"}
			claimed = true
		}
	})
	return claimed && err == nil, err
}

// SetSetupRepair updates repair progress while preserving a newer repair's state.
func (s *Service) SetSetupRepair(ctx context.Context, id ID, repair *SetupRepair) error {
	if !ValidID(id) {
		return project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	_, err := s.repo.Update(ctx, id, func(m *Meta) {
		if repair == nil {
			if m.SetupRepair != nil && m.SetupRepair.State == "running" {
				m.SetupRepair = nil
			}
			return
		}
		// A fleet scan or completed run can outlive a manual recovery or a
		// newer claim. Never replace that newer state with stale progress.
		if repair.State == "blocked" {
			if !m.NeedsSetupRepair() || (m.SetupRepair != nil && m.SetupRepair.State != "blocked") {
				return
			}
		} else if m.SetupRepair == nil || m.SetupRepair.ChatID != repair.ChatID || m.SetupRepair.State != "running" {
			return
		}
		copy := *repair
		m.SetupRepair = &copy
	})
	return err
}

// VerifySetup checks the repair in the current container and restores installed
// applications. It neither recreates nor restarts a container.
func (s *Service) VerifySetup(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	if err := ctx.Err(); err != nil {
		return Meta{}, err
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	if s.containerLifecycle == nil {
		return Meta{}, errors.New("container lifecycle unavailable")
	}
	state, err := s.containerLifecycle.State(ctx, m.ContainerName)
	if err != nil {
		return Meta{}, err
	}
	if state != project.ContainerStateRunning {
		return Meta{}, fmt.Errorf("cannot verify setup in a %s container", state)
	}
	verifier, ok := s.containerSetup.(ContainerSetupVerifier)
	if !ok {
		return Meta{}, errors.New("setup verification unavailable")
	}
	environment, err := s.setupEnvironment(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	if err := verifier.Verify(ctx, m.ContainerName, environment); err != nil {
		if ctx.Err() != nil {
			return m, err
		}
		return s.setStartError(ctx, id, err)
	}
	if err := ctx.Err(); err != nil {
		return m, err
	}
	state, err = s.containerLifecycle.State(ctx, m.ContainerName)
	if err != nil {
		return Meta{}, err
	}
	if state != project.ContainerStateRunning {
		if err := ctx.Err(); err != nil {
			return m, err
		}
		return s.setStartError(ctx, id, errors.New("container stopped during setup verification"))
	}
	if s.containerRestorer != nil {
		if err := s.containerRestorer(ctx, string(id)); err != nil {
			if ctx.Err() != nil {
				return m, ctx.Err()
			}
			return s.setStartError(ctx, id, fmt.Errorf("restore applications: %w", err))
		}
	}
	if err := ctx.Err(); err != nil {
		return m, err
	}
	return s.setSetupComplete(ctx, id)
}

// setSetupComplete records successful setup and completes an active repair.
func (s *Service) setSetupComplete(ctx context.Context, id ID) (Meta, error) {
	return s.repo.Update(ctx, id, func(m *Meta) {
		m.Status, m.ErrorMsg = project.StatusRunning, ""
		m.SetupFailed = false
		if m.SetupRepair != nil {
			m.SetupRepair = &SetupRepair{ChatID: m.SetupRepair.ChatID, State: "succeeded", Message: "Project setup was repaired and verified."}
		}
	})
}

// record writes the outcome of an operation to the audit recorder.
func (s *Service) record(ctx context.Context, action string, target audit.Target, meta audit.Meta, err error) {
	if s.audit == nil {
		return
	}
	s.audit.Record(ctx, audit.Result(action, target, meta, err))
}

// SetContainerUpgrader attaches an optional catch-up for application copies
// that went out of date while their project container was down. It runs in the
// background after such a container starts, so a start never waits on an
// application reinstall.
func (s *Service) SetContainerUpgrader(upgrade func(context.Context, string)) {
	s.containerUpgrader = upgrade
}

// SetContainerRestorer attaches optional application recovery after a missing
// project container has been recreated. The caller wires this after both
// services exist, avoiding a construction cycle.
func (s *Service) SetContainerRestorer(restore func(context.Context, string) error) {
	s.containerRestorer = restore
}

// WithChatCleanup makes project deletion remove every associated chat before
// destroying the container or project record.
func WithChatCleanup(chats ChatCleanup) Option {
	return func(service *Service) { service.chats = chats }
}

// ListSecrets returns every secret with its plaintext value, so a call is a
// secret read and is audited as one. The internal env-sync paths talk to the
// repository directly and stay out of the trail.
func (s *Service) ListSecrets(ctx context.Context, id ID) ([]Secret, error) {
	if err := bind(s.authorizer, project.PermissionSecretsManage)(ctx, id); err != nil {
		return nil, err
	}
	secrets, err := s.listSecrets(ctx, id)
	s.record(ctx, audit.ActionProjectSecretRead, auditTargetID(id), audit.Meta{"count": len(secrets)}, err)
	return secrets, err
}

// listSecrets validates the project and reads its stored environment variables.
func (s *Service) listSecrets(ctx context.Context, id ID) ([]Secret, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.secrets.list(ctx, id)
}

// SetSecret authorizes and audits a project environment variable update.
func (s *Service) SetSecret(ctx context.Context, id ID, key, value string) (Secret, error) {
	if err := bind(s.authorizer, project.PermissionSecretsManage)(ctx, id); err != nil {
		return Secret{}, err
	}
	secret, err := s.setSecret(ctx, id, key, value)
	s.record(ctx, audit.ActionProjectSecretSet, auditTargetID(id), audit.Meta{"key": key}, err)
	return secret, err
}

// setSecret validates the key and propagates the updated project secret.
func (s *Service) setSecret(ctx context.Context, id ID, key, value string) (Secret, error) {
	if !ValidID(id) {
		return Secret{}, project.ErrInvalidID
	}
	if !ValidSecretKey(key) {
		return Secret{}, project.ErrInvalidSecretKey
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return Secret{}, err
	}
	return s.secrets.set(ctx, m, key, value)
}

// DeleteSecret authorizes and audits deletion of a project environment variable.
func (s *Service) DeleteSecret(ctx context.Context, id ID, key string) error {
	if err := bind(s.authorizer, project.PermissionSecretsManage)(ctx, id); err != nil {
		return err
	}
	err := s.deleteSecret(ctx, id, key)
	s.record(ctx, audit.ActionProjectSecretDelete, auditTargetID(id), audit.Meta{"key": key}, err)
	return err
}

// deleteSecret validates the key and removes it from the project's environment.
func (s *Service) deleteSecret(ctx context.Context, id ID, key string) error {
	if !ValidID(id) {
		return project.ErrInvalidID
	}
	if !ValidSecretKey(key) {
		return project.ErrInvalidSecretKey
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.secrets.delete(ctx, m, key)
}

// List returns every project. Use ListVisible to apply per-caller filtering.
func (s *Service) List(ctx context.Context) ([]Meta, error) {
	return s.repo.List(ctx)
}

// ListVisible returns projects the caller can see. Admins see everything;
// non-admins only see projects where they're a member. callerEmail is
// already normalized when this is called from the handler.
func (s *Service) ListVisible(ctx context.Context, callerEmail string, isAdmin bool) ([]Meta, error) {
	all, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	if isAdmin {
		return all, nil
	}
	return s.access.filterVisible(ctx, all, callerEmail), nil
}

// Get returns project metadata for a validated identifier.
func (s *Service) Get(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, project.ErrInvalidID
	}
	return s.repo.Get(ctx, id)
}

// GetBySlug finds a project by its preview hostname slug.
func (s *Service) GetBySlug(ctx context.Context, slug string) (Meta, error) {
	if !ValidSlug(slug) {
		return Meta{}, project.ErrNotFound
	}
	return s.repo.GetBySlug(ctx, slug)
}

// WorkspaceForProject resolves the host workspace directory for a project.
func (s *Service) WorkspaceForProject(ctx context.Context, id ID) (string, error) {
	p, err := s.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return p.Cwd, nil
}

// Create provisions a new project. callerEmail (if non-empty) is added to
// the project's access list so the creator immediately has access.
func (s *Service) Create(ctx context.Context, in CreateInput, callerEmail string) (Meta, error) {
	if err := s.authorizer.Require(ctx, permission.Check{Permission: project.PermissionCreate, Scope: permission.PlatformScope()}); err != nil {
		return Meta{}, err
	}
	m, err := s.create(ctx, in, callerEmail)
	target := auditProjectTarget(m.ID, m)
	if target.Name == "" {
		// The store never assigned an id or name, so record the request.
		target.Name = strings.TrimSpace(in.Name)
	}
	s.record(ctx, audit.ActionProjectCreate, target, audit.Meta{"slug": m.Slug, "status": string(m.Status)}, err)
	return m, err
}

// create provisions and records a project and seeds its creator's access.
func (s *Service) create(ctx context.Context, in CreateInput, callerEmail string) (Meta, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Meta{}, project.ErrNameRequired
	}
	if strings.Contains(name, "--") {
		return Meta{}, project.ErrReservedNameSeparator
	}
	// Refuse before anything is recorded, so a full disk surfaces as a clear
	// error on the create request rather than a project stuck in an error
	// state carrying the transcript of a failed image unpack.
	if s.containerLifecycle != nil {
		if err := s.containerLifecycle.CheckCapacity(ctx); err != nil {
			return Meta{}, err
		}
	}

	release, _ := version.ParseRelease(version.Version)
	m, err := s.repo.Create(ctx, Meta{
		CreatedRelease: release.String(),
		Name:           name,
		Slug:           Slugify(name),
		Status:         project.StatusProvisioning,
	})
	if err != nil {
		return Meta{}, err
	}

	s.access.seed(ctx, m.ID, callerEmail)

	if s.containerLifecycle != nil {
		if err := s.containerLifecycle.Ensure(ctx, m); err != nil {
			log.Printf("projects: ensure %s failed: %v", m.ContainerName, err)
			return s.repo.SetStatus(ctx, m.ID, project.StatusError, err.Error())
		}
		// Push any pre-existing project secrets into the freshly launched
		// container's env. Empty on first create; matters on recreate
		// (delete + relaunch with secrets already stored).
		if syncErr := s.secrets.syncContainer(ctx, m.ID, m.ContainerName); syncErr != nil {
			log.Printf("projects: sync env to %s after launch: %v", m.ContainerName, syncErr)
		}
		if err := s.ensureUserSetup(ctx, m); err != nil {
			return s.repo.SetStatus(ctx, m.ID, project.StatusError, err.Error())
		}
	}
	return s.setSetupComplete(ctx, m.ID)
}

// Update validates and applies a project rename.
func (s *Service) Update(ctx context.Context, id ID, in UpdateInput) (Meta, error) {
	if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
		return Meta{}, err
	}
	if !ValidID(id) {
		return Meta{}, project.ErrInvalidID
	}
	if in.Name != nil && strings.Contains(*in.Name, "--") {
		return Meta{}, project.ErrReservedNameSeparator
	}
	previous, _ := s.repo.Get(ctx, id)
	m, err := s.repo.Update(ctx, id, func(m *Meta) {
		if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
			m.Name = strings.TrimSpace(*in.Name)
		}
	})
	// Name is the only field UpdateInput can change today, so an update that
	// carries one is a rename.
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		s.record(
			ctx,
			audit.ActionProjectRename,
			auditProjectTarget(id, m),
			audit.Meta{"from": previous.Name, "to": strings.TrimSpace(*in.Name)},
			err,
		)
	}
	return m, err
}

// SetContainerLimits validates and persists project-level LXD overrides. The
// running or stopped container is updated immediately; a missing container
// retains the desired values in metadata for its next launch.
func (s *Service) SetContainerLimits(ctx context.Context, id ID, limits ContainerLimits) (ContainerInspect, error) {
	if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
		return ContainerInspect{}, err
	}
	info, err := s.setContainerLimits(ctx, id, limits)
	s.record(
		ctx,
		audit.ActionProjectContainerLimits,
		auditTargetID(id),
		audit.Meta{"cpu": limits.CPU, "memory": limits.Memory, "disk": limits.Disk},
		err,
	)
	return info, err
}

// setContainerLimits validates overrides, applies them to the runtime, and persists them.
func (s *Service) setContainerLimits(ctx context.Context, id ID, limits ContainerLimits) (ContainerInspect, error) {
	if !ValidID(id) {
		return ContainerInspect{}, project.ErrInvalidID
	}
	normalized, err := limits.Normalized()
	if err != nil {
		return ContainerInspect{}, err
	}
	meta, err := s.repo.Get(ctx, id)
	if err != nil {
		return ContainerInspect{}, err
	}

	if s.containerLifecycle != nil && meta.ContainerName != "" {
		state, stateErr := s.containerLifecycle.State(ctx, meta.ContainerName)
		if stateErr != nil {
			return ContainerInspect{}, stateErr
		}
		if state != project.ContainerStateMissing {
			if err := s.containerLifecycle.SetResourceLimits(ctx, meta.ContainerName, normalized); err != nil {
				return ContainerInspect{}, err
			}
		}
	}

	meta, err = s.repo.Update(ctx, id, func(project *Meta) {
		if limitsEmpty(normalized) {
			project.ResourceLimits = nil
			return
		}
		copy := normalized
		project.ResourceLimits = &copy
	})
	if err != nil {
		return ContainerInspect{}, err
	}
	if s.containerInspector == nil || meta.ContainerName == "" {
		return ContainerInspect{Name: meta.ContainerName, LimitOverrides: meta.ResourceLimits}, nil
	}
	info, err := s.containerInspector.Inspect(ctx, meta.ContainerName)
	if err != nil {
		// The mutation and persistence already succeeded. Keep the response
		// successful even when the follow-up best-effort snapshot is unavailable.
		return ContainerInspect{Name: meta.ContainerName, LimitOverrides: meta.ResourceLimits}, nil
	}
	info.LimitOverrides = meta.ResourceLimits
	return info, nil
}

// Reorder persists the requested ordering after checking each project's permissions.
func (s *Service) Reorder(ctx context.Context, ids []ID) ([]Meta, error) {
	for _, id := range ids {
		if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
			return nil, err
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}

	base := time.Now().UnixMilli()
	seen := map[ID]bool{}
	out := make([]Meta, 0, len(ids))
	for i, id := range ids {
		if !ValidID(id) {
			return nil, project.ErrInvalidID
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		order := base - int64(i)
		m, err := s.repo.Update(ctx, id, func(m *Meta) {
			m.Order = order
		})
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// Delete authorizes and audits project removal.
func (s *Service) Delete(ctx context.Context, id ID) error {
	if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
		return err
	}
	deleted, err := s.delete(ctx, id)
	s.record(ctx, audit.ActionProjectDelete, auditProjectTarget(id, deleted), nil, err)
	return err
}

// delete removes the project's chats, runtime, and durable records.
func (s *Service) delete(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	if s.chats != nil {
		if err := s.chats.DeleteProjectChats(ctx, id); err != nil {
			return m, fmt.Errorf("delete project chats: %w", err)
		}
	}
	if s.containerLifecycle != nil && m.ContainerName != "" {
		if err := s.containerLifecycle.Delete(ctx, m.ContainerName); err != nil {
			log.Printf("projects: delete container %s: %v", m.ContainerName, err)
		}
	}
	if err := s.secrets.deleteAll(ctx, id); err != nil {
		log.Printf("projects: delete secrets %s: %v", id, err)
	}
	if err := s.access.deleteAll(ctx, id); err != nil {
		log.Printf("projects: delete access %s: %v", id, err)
	}
	return m, s.repo.Delete(ctx, id)
}

// Start converges one project to RUNNING on behalf of the actor in ctx, who
// must hold projects.lifecycle.manage for it. Trusted internal callers that
// need the container running use an explicit system context or the
// unexported start.
func (s *Service) Start(ctx context.Context, id ID) (Meta, error) {
	if err := s.requireLifecycle(ctx, id); err != nil {
		return Meta{}, err
	}
	return s.start(ctx, id)
}

// start is Start without authorization, for callers inside this package that
// are already acting under another permission.
func (s *Service) start(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, converged, err := s.startLocked(ctx, id)
	// Start is idempotent and every agent run calls it. Only an actual
	// transition (or a failure) is worth an audit line.
	if converged || err != nil {
		s.record(ctx, audit.ActionProjectContainerStart, auditProjectTarget(id, m), nil, err)
	}
	return m, err
}

// startLocked converges one project to RUNNING while the caller owns its
// run-state lock. Restart uses this directly for a missing instance to avoid
// recursively acquiring the same non-reentrant mutex. The bool reports whether
// the container was not already running, which is what makes a start worth
// auditing.
func (s *Service) startLocked(ctx context.Context, id ID) (Meta, bool, error) {
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return Meta{}, false, err
	}
	converged := true
	if s.containerLifecycle != nil {
		state, err := s.containerLifecycle.State(ctx, m.ContainerName)
		if err != nil {
			meta, startErr := s.setStartError(ctx, id, err)
			return meta, converged, startErr
		}
		converged = state != project.ContainerStateRunning
		if err := s.containerLifecycle.Ensure(ctx, m); err != nil {
			meta, startErr := s.setStartError(ctx, id, err)
			return meta, converged, startErr
		}
		if state == project.ContainerStateMissing {
			if syncErr := s.secrets.syncContainer(ctx, id, m.ContainerName); syncErr != nil {
				log.Printf("projects: sync env to %s after ensure: %v", m.ContainerName, syncErr)
			}
		}
		if err := s.ensureUserSetup(ctx, m); err != nil {
			meta, startErr := s.setStartError(ctx, id, err)
			return meta, converged, startErr
		}
		// Start also recovers projects left in error by an earlier upgrade. It
		// retries setup in the existing container, then restores installed apps.
		if (state == project.ContainerStateMissing || m.Status == project.StatusError) && s.containerRestorer != nil {
			if err := s.containerRestorer(ctx, string(id)); err != nil {
				meta, startErr := s.setStartError(ctx, id, fmt.Errorf("restore applications: %w", err))
				return meta, converged, startErr
			}
		}
		// A restored container was just reinstalled in full; a running one has
		// been up all along and was brought current when Remote started.
		if s.containerUpgrader != nil && state != project.ContainerStateMissing && state != project.ContainerStateRunning {
			go s.containerUpgrader(context.WithoutCancel(ctx), string(id))
		}
	}
	meta, err := s.setSetupComplete(ctx, id)
	return meta, converged, err
}

// Upgrade replaces one project container through the same convergence path
// used by normal starts. Legacy agent homes are migrated before deletion.
func (s *Service) Upgrade(ctx context.Context, id ID, includeBusy bool) (Meta, error) {
	if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
		return Meta{}, err
	}
	m, err := s.upgrade(ctx, id, includeBusy)
	s.record(
		ctx,
		audit.ActionProjectContainerRecycle,
		auditProjectTarget(id, m),
		audit.Meta{"includeBusy": includeBusy},
		err,
	)
	return m, err
}

// upgrade refreshes the project container subject to its busy-state policy.
func (s *Service) upgrade(ctx context.Context, id ID, includeBusy bool) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	if s.containerLifecycle == nil {
		return m, nil
	}
	state, err := s.containerLifecycle.State(ctx, m.ContainerName)
	if err != nil {
		return s.setStartError(ctx, id, err)
	}
	if state != project.ContainerStateMissing {
		busy, err := s.containerLifecycle.Busy(ctx, m.ContainerName)
		if err != nil {
			return s.setStartError(ctx, id, err)
		}
		if busy && !includeBusy {
			return m, project.ErrProjectBusy
		}
		if busy {
			if err := s.containerLifecycle.Stop(ctx, m.ContainerName); err != nil {
				return s.setStartError(ctx, id, err)
			}
		}
		if err := s.containerLifecycle.Ensure(ctx, m); err != nil {
			return s.setStartError(ctx, id, err)
		}
		if err := s.containerLifecycle.Delete(ctx, m.ContainerName); err != nil {
			return s.setStartError(ctx, id, err)
		}
	}
	if _, err := s.repo.Update(ctx, id, func(m *Meta) { m.SetupRepair = nil }); err != nil {
		return Meta{}, err
	}
	if err := s.containerLifecycle.Ensure(ctx, m); err != nil {
		return s.setStartError(ctx, id, err)
	}
	if syncErr := s.secrets.syncContainer(ctx, id, m.ContainerName); syncErr != nil {
		log.Printf("projects: sync env to %s after upgrade: %v", m.ContainerName, syncErr)
	}
	if err := s.ensureUserSetup(ctx, m); err != nil {
		return s.setStartError(ctx, id, err)
	}
	return s.setSetupComplete(ctx, id)
}

// ensureUserSetup runs configured setup with the project's current environment.
func (s *Service) ensureUserSetup(ctx context.Context, m Meta) error {
	if s.containerSetup == nil {
		return nil
	}
	environment, err := s.setupEnvironment(ctx, m.ID)
	if err != nil {
		return err
	}
	return s.containerSetup.Ensure(ctx, m.ContainerName, environment)
}

// setupEnvironment collects the project's secrets for the setup process.
func (s *Service) setupEnvironment(ctx context.Context, id ID) (map[string]string, error) {
	secrets, err := s.secrets.list(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load project setup environment: %w", err)
	}
	environment := make(map[string]string, len(secrets))
	for _, secret := range secrets {
		environment[secret.Key] = secret.Value
	}
	return environment, nil
}

// setStartError keeps the persisted project status useful for the UI while
// returning the operational failure to callers. StartForHarness only bypasses a
// confirmed script failure after checking the container is running; failed
// container preparation must still stop CLI provisioning.
func (s *Service) setStartError(ctx context.Context, id ID, cause error) (Meta, error) {
	m, statusErr := s.repo.Update(ctx, id, func(m *Meta) {
		m.Status, m.ErrorMsg = project.StatusError, cause.Error()
		m.SetupFailed = errors.Is(cause, project.ErrSetupFailed)
		if m.SetupFailed && m.SetupRepair != nil && m.SetupRepair.State == "succeeded" {
			m.SetupRepair = nil
		}
	})
	if statusErr != nil {
		return Meta{}, errors.Join(cause, statusErr)
	}
	return m, cause
}

// Stop authorizes, serializes, and audits stopping the project's container.
func (s *Service) Stop(ctx context.Context, id ID) (Meta, error) {
	if err := s.requireLifecycle(ctx, id); err != nil {
		return Meta{}, err
	}
	m, err := s.stop(ctx, id)
	s.record(ctx, audit.ActionProjectContainerStop, auditProjectTarget(id, m), nil, err)
	return m, err
}

// stop serializes the stop operation with other project lifecycle transitions.
func (s *Service) stop(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	if s.containerLifecycle != nil {
		if err := s.containerLifecycle.Stop(ctx, m.ContainerName); err != nil {
			return s.repo.SetStatus(ctx, id, project.StatusError, err.Error())
		}
	}
	return s.repo.SetStatus(ctx, id, project.StatusStopped, "")
}

// Restart force-restarts the project's container. Unlike Stop, this works
// even when the workspace is wedged at its resource limits: the kill comes
// from the host kernel and needs no cooperation from processes inside. A
// missing container is launched instead, so Restart always converges on a
// running workspace.
func (s *Service) Restart(ctx context.Context, id ID) (Meta, error) {
	if err := s.requireLifecycle(ctx, id); err != nil {
		return Meta{}, err
	}
	m, err := s.restart(ctx, id)
	s.record(ctx, audit.ActionProjectContainerRestart, auditProjectTarget(id, m), nil, err)
	return m, err
}

// restart serializes the restart and records the resulting project state.
func (s *Service) restart(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	if s.containerLifecycle != nil {
		state, err := s.containerLifecycle.State(ctx, m.ContainerName)
		if err != nil {
			return s.repo.SetStatus(ctx, id, project.StatusError, err.Error())
		}
		if state == project.ContainerStateMissing {
			meta, _, startErr := s.startLocked(ctx, id)
			return meta, startErr
		}
		if err := s.containerLifecycle.Restart(ctx, m.ContainerName); err != nil {
			return s.repo.SetStatus(ctx, id, project.StatusError, err.Error())
		}
		if err := s.ensureUserSetup(ctx, m); err != nil {
			return s.setStartError(ctx, id, err)
		}
	}
	return s.setSetupComplete(ctx, id)
}

// InspectContainer returns diagnostics from the project's container.
func (s *Service) InspectContainer(ctx context.Context, id ID) (ContainerInspect, error) {
	if !ValidID(id) {
		return ContainerInspect{}, project.ErrInvalidID
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return ContainerInspect{}, err
	}
	if s.containerInspector == nil || m.ContainerName == "" {
		return ContainerInspect{Name: m.ContainerName, LimitOverrides: m.ResourceLimits}, nil
	}
	info, err := s.containerInspector.Inspect(ctx, m.ContainerName)
	if err != nil {
		return ContainerInspect{}, err
	}
	info.LimitOverrides = m.ResourceLimits
	return info, nil
}

// RepairNetwork re-runs eth0 configuration inside the project's container
// and returns a fresh inspection once an IPv4 address is back (or after a
// short grace period if DHCP is slow). Manual recovery for the
// networkd-dropped-lease failure mode.
func (s *Service) RepairNetwork(ctx context.Context, id ID) (ContainerInspect, error) {
	if err := s.requireLifecycle(ctx, id); err != nil {
		return ContainerInspect{}, err
	}
	info, err := s.repairNetwork(ctx, id)
	s.record(ctx, audit.ActionProjectContainerRepair, auditTargetID(id), nil, err)
	return info, err
}

// repairNetwork requests network repair and returns refreshed diagnostics.
func (s *Service) repairNetwork(ctx context.Context, id ID) (ContainerInspect, error) {
	if !ValidID(id) {
		return ContainerInspect{}, project.ErrInvalidID
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return ContainerInspect{}, err
	}
	if s.containerNetwork == nil || s.containerInspector == nil || m.ContainerName == "" {
		return ContainerInspect{Name: m.ContainerName, LimitOverrides: m.ResourceLimits}, nil
	}
	if err := s.containerNetwork.Repair(ctx, m.ContainerName); err != nil {
		return ContainerInspect{}, err
	}
	info, err := s.containerInspector.Inspect(ctx, m.ContainerName)
	for i := 0; i < 5 && err == nil && !hasIPv4(info); i++ {
		select {
		case <-ctx.Done():
			info.LimitOverrides = m.ResourceLimits
			return info, err
		case <-time.After(time.Second):
		}
		info, err = s.containerInspector.Inspect(ctx, m.ContainerName)
	}
	info.LimitOverrides = m.ResourceLimits
	return info, err
}

// hasIPv4 reports whether the inspected container has an IPv4 address.
func hasIPv4(info ContainerInspect) bool {
	for _, n := range info.Network {
		for _, a := range n.Addresses {
			if strings.Count(a, ".") == 3 {
				return true
			}
		}
	}
	return false
}

// ListContainerApps returns the guest listeners visible to the caller.
func (s *Service) ListContainerApps(ctx context.Context, id ID) ([]ContainerApp, error) {
	if err := s.workspace.RequireTool(ctx, workspaceaccess.Browser, string(id)); err != nil {
		return nil, err
	}
	if !ValidID(id) {
		return nil, project.ErrInvalidID
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.containerListeners == nil || m.ContainerName == "" {
		return nil, nil
	}
	return s.containerListeners.List(ctx, m.ContainerName)
}

// Reconcile reconciles recorded project status with the container runtime.
func (s *Service) Reconcile(ctx context.Context) error {
	if s.containerLifecycle == nil || !s.containerLifecycle.Available() {
		return nil
	}
	metas, err := s.repo.List(ctx)
	if err != nil {
		return err
	}
	converged := 0
	for _, m := range metas {
		state, err := s.containerLifecycle.State(ctx, m.ContainerName)
		if err != nil {
			continue
		}
		want := statusForContainerState(state)
		// A running container does not prove that project setup succeeded.
		// Keep its actionable failure until a successful Start/Restart clears it.
		if want != m.Status && !(want == project.StatusRunning && m.Status == project.StatusError) {
			if _, err := s.repo.SetStatus(ctx, m.ID, want, ""); err != nil {
				log.Printf("projects: reconcile %s: %v", m.ID, err)
			}
		}
		// Converge the resource envelope on every existing container so a
		// deploy (backend restart) alone brings the whole fleet to the
		// pinned limits — no per-project action needed on any box.
		if state != project.ContainerStateMissing {
			if err := s.containerLifecycle.EnsureResources(ctx, m.ContainerName); err != nil {
				log.Printf("projects: reconcile resources %s/%s: %v", m.ID, m.ContainerName, err)
			} else {
				converged++
			}
			if m.ResourceLimits != nil {
				if err := s.containerLifecycle.SetResourceLimits(ctx, m.ContainerName, *m.ResourceLimits); err != nil {
					log.Printf("projects: reconcile resource overrides %s/%s: %v", m.ID, m.ContainerName, err)
				}
			}
		}
	}
	if converged > 0 {
		log.Printf("projects: resource envelope converged on %d container(s)", converged)
	}
	return nil
}

// HasAccess returns true if email is in the project's membership list.
// Empty / unknown email always returns false. Admin checks live in the
// caller; this method only looks at the access list.
func (s *Service) HasAccess(ctx context.Context, id ID, email string) (bool, error) {
	if !ValidID(id) {
		return false, project.ErrInvalidID
	}
	return s.access.has(ctx, id, email)
}

// ListAccess returns the sorted, normalized membership list for a project.
func (s *Service) ListAccess(ctx context.Context, id ID) ([]string, error) {
	if err := s.requireAccess(ctx, id); err != nil {
		return nil, err
	}
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.access.list(ctx, id)
}

// AddAccess adds email to the project's membership list. Caller is
// responsible for verifying the email belongs to a registered user.
func (s *Service) AddAccess(ctx context.Context, id ID, email string) error {
	if err := s.requireAccess(ctx, id); err != nil {
		return err
	}
	err := s.addAccess(ctx, id, email)
	s.record(ctx, audit.ActionProjectMemberAdd, auditTargetID(id), audit.Meta{"member": email}, err)
	return err
}

// addAccess verifies the project exists and adds its member.
func (s *Service) addAccess(ctx context.Context, id ID, email string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return s.access.add(ctx, id, email)
}

// RemoveAccess deletes email from the project's membership list.
func (s *Service) RemoveAccess(ctx context.Context, id ID, email string) error {
	if err := s.requireAccess(ctx, id); err != nil {
		return err
	}
	err := s.removeAccess(ctx, id, email)
	s.record(ctx, audit.ActionProjectMemberRemove, auditTargetID(id), audit.Meta{"member": email}, err)
	return err
}

// removeAccess verifies the project exists and removes its member.
func (s *Service) removeAccess(ctx context.Context, id ID, email string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return s.access.remove(ctx, id, email)
}

// CountAccess returns how many members the project has.
func (s *Service) CountAccess(ctx context.Context, id ID) (int, error) {
	if !ValidID(id) {
		return 0, project.ErrInvalidID
	}
	return s.access.count(ctx, id)
}

// statusForContainerState maps a runtime state to the persisted project status.
func statusForContainerState(state ContainerState) Status {
	switch state {
	case project.ContainerStateRunning:
		return project.StatusRunning
	case project.ContainerStateStopped:
		return project.StatusStopped
	case project.ContainerStateMissing:
		return project.StatusMissing
	default:
		return project.StatusUnknown
	}
}
