package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coreversion "github.com/futrx-com/remote.futrx.com/internal/core/version"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/modules/workspaceaccess/service"
)

// Service manages project records, membership, secrets, and container lifecycle.
type Service struct {
	containerRuntime
	chats            ChatCleanup
	applications     ApplicationCleanup
	audit            coreaudit.Recorder
	authorizer       Authorizer
	requireLifecycle projectAuthorizer
	requireAccess    projectAuthorizer
	workspace        *workspaceaccessservice.Service
	access           *accessList
	// buildVersion is the release the server was built as, recorded on every
	// new project as its CreatedRelease. Empty or unparsable means none.
	buildVersion string
	// built is what New was given, so With can build a sibling over the same
	// repositories and containers.
	built builtFrom
}

// builtFrom is the repositories and container capabilities a Service was
// built from, before any option wrapped them.
type builtFrom struct {
	repo       Repository
	containers ContainerDependencies
	secrets    SecretsRepository
	access     AccessRepository
}

// ProtectedSecrets are the project's secrets that agents can use but not
// read. The vault service keeps them.
type ProtectedSecrets interface {
	// Protects reports whether the project's protected secrets use the
	// variable key.
	Protects(ctx context.Context, id project.ID, key string) (bool, error)
	// Environment returns the variables that let everything in the project's
	// container use the protected secrets. No value is in them.
	Environment(ctx context.Context, id project.ID) (map[string]string, error)
	// Guide tells agents which site each protected secret is for. It is empty
	// without any.
	Guide(ctx context.Context, id project.ID) (string, error)
	// Postpone has RefreshEnvironment called later for a project whose
	// container is without its current variables.
	Postpone(id project.ID)
	// DeleteProject removes the protected secrets of a deleted project.
	DeleteProject(ctx context.Context, id project.ID) error
}

// StoreWrapper decorates the project metadata repository, for example to
// publish every change. WithStoreWrapper applies it.
type StoreWrapper func(Repository) Repository

// Repository persists project metadata and indexes it by ID and slug.
type Repository interface {
	List(ctx context.Context) ([]project.Meta, error)
	Create(ctx context.Context, meta project.Meta) (project.Meta, error)
	Get(ctx context.Context, id project.ID) (project.Meta, error)
	GetBySlug(ctx context.Context, slug string) (project.Meta, error)
	Update(ctx context.Context, id project.ID, fn func(*project.Meta)) (project.Meta, error)
	SetStatus(ctx context.Context, id project.ID, status project.Status, errMsg string) (project.Meta, error)
	Delete(ctx context.Context, id project.ID) error
}

var (
	_ Repository        = (*storage.Store)(nil)
	_ AccessRepository  = (*storage.AccessStore)(nil)
	_ SecretsRepository = (*storage.SecretStore)(nil)
)

// Open opens the project's metadata, secret, and membership files in dataDir,
// with project workspaces under workspaceRoot, and returns a Service over
// them. The wiring opens them once and configures siblings with With; tests
// may use New.
func Open(dataDir, workspaceRoot string, containers ContainerDependencies, options ...Option) (*Service, error) {
	projects, err := storage.NewWithWorkspaceRoot(dataDir, workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("init project store: %w", err)
	}
	secrets, err := storage.NewSecretStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("init project secrets store: %w", err)
	}
	access, err := storage.NewAccessStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("init project access store: %w", err)
	}
	return New(projects, containers, secrets, access, options...), nil
}

// New connects project management to its repositories, container capabilities, and authorization policy.
func New(
	repo Repository,
	containers ContainerDependencies,
	secrets SecretsRepository,
	access AccessRepository,
	options ...Option,
) *Service {
	service := &Service{
		containerRuntime: containerRuntime{
			lifecycleCtx:       context.Background(),
			repo:               repo,
			secrets:            newSecretStore(secrets, containers),
			containerLifecycle: containers.Lifecycle,
			containerInspector: containers.Inspector,
			containerNetwork:   containers.Network,
			containerProbe:     containers.Probe,
			containerListeners: containers.Listeners,
			containerSetup:     containers.Setup,
		},
		authorizer: coreaccess.SystemOnlyAuthorizer{},
		access:     newAccessList(access),
		audit:      coreaudit.Nop{},
		built:      builtFrom{repo: repo, containers: containers, secrets: secrets, access: access},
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

// With returns a Service over the same repositories and containers as s,
// configured with options in place of s's own.
func (s *Service) With(options ...Option) *Service {
	return New(s.built.repo, s.built.containers, s.built.secrets, s.built.access, options...)
}

// SetProtectedSecrets connects the vault service, which is built after this
// one because it asks it about projects and members.
func (s *Service) SetProtectedSecrets(protected ProtectedSecrets) {
	s.secrets.protected = protected
}

// StartForHarness waits for a project-owned start. Canceling the run releases
// the waiter without interrupting container setup or application recovery.
func (s *Service) StartForHarness(ctx context.Context, id project.ID) (project.Meta, error) {
	return s.waitForLifecycle(ctx, id, func() (project.Meta, error) {
		return s.startForHarnessLocked(context.WithoutCancel(ctx), id)
	})
}

// startForHarnessLocked keeps a broken setup script from blocking its repair
// agent. Only the audit record uses the caller's identity.
func (s *Service) startForHarnessLocked(auditCtx context.Context, id project.ID) (project.Meta, error) {
	ctx := s.lifecycleCtx
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return project.Meta{}, err
	}
	if m.NeedsSetupRepair() && s.containerLifecycle != nil {
		state, err := s.containerLifecycle.State(ctx, m.ContainerName)
		if err != nil {
			return project.Meta{}, err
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
		s.record(auditCtx, coreaudit.ActionProjectContainerStart, auditProjectTarget(id, m), nil, err)
	}
	if errors.Is(err, project.ErrSetupFailed) && m.NeedsSetupRepair() && ctx.Err() == nil && s.containerLifecycle != nil {
		state, stateErr := s.containerLifecycle.State(ctx, m.ContainerName)
		if stateErr == nil && state == project.ContainerStateRunning {
			return m, nil
		}
	}
	return m, err
}

// record writes the outcome of an operation to the audit recorder.
func (s *Service) record(ctx context.Context, action string, target coreaudit.Target, meta coreaudit.Meta, err error) {
	if s.audit == nil {
		return
	}
	s.audit.Record(ctx, coreaudit.Result(action, target, meta, err))
}

// WithChatCleanup makes project deletion remove every associated chat before
// destroying the container or project record.
func WithChatCleanup(chats ChatCleanup) Option {
	return func(service *Service) { service.chats = chats }
}

// WithApplicationCleanup removes project application instances during deletion.
func WithApplicationCleanup(applications ApplicationCleanup) Option {
	return func(service *Service) { service.applications = applications }
}

// WithBuildVersion sets the release the server was built as. New projects
// record it as their CreatedRelease, the baseline workspace migrations start
// from; a build that is not a release tag, such as "dev", records none.
func WithBuildVersion(release string) Option {
	return func(service *Service) { service.buildVersion = release }
}

// WithStoreWrapper makes the Service read and write project metadata through
// wrap applied to its repository.
func WithStoreWrapper(wrap StoreWrapper) Option {
	return func(service *Service) {
		if wrap != nil {
			service.repo = wrap(service.repo)
		}
	}
}

// ListSecrets returns every secret with its plaintext value, so a call is a
// secret read and is audited as one. The internal env-sync paths talk to the
// repository directly and stay out of the trail.
func (s *Service) ListSecrets(ctx context.Context, id project.ID) ([]project.Secret, error) {
	if err := bind(s.authorizer, project.PermissionSecretsManage)(ctx, id); err != nil {
		return nil, err
	}
	secrets, err := s.listSecrets(ctx, id)
	s.record(ctx, coreaudit.ActionProjectSecretRead, auditTargetID(id), coreaudit.Meta{"count": len(secrets)}, err)
	return secrets, err
}

// listSecrets validates the project and reads its stored environment variables.
func (s *Service) listSecrets(ctx context.Context, id project.ID) ([]project.Secret, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.secrets.list(ctx, id)
}

// ProtectedEnvironment returns the variables of the project's protected
// secrets for an agent run. The run goes on without them when the vault cannot
// be read.
func (s *Service) ProtectedEnvironment(ctx context.Context, id project.ID) map[string]string {
	return s.secrets.protectedEnvironment(ctx, id)
}

// SecretGuide tells the project's agents which site each protected secret is
// for. The run goes on without it when the vault cannot be read.
func (s *Service) SecretGuide(ctx context.Context, id project.ID) string {
	return s.secrets.guide(ctx, id)
}

// HasSecret reports whether the project has an environment variable named
// key. It reveals no value, so it is not audited as a secret read.
func (s *Service) HasSecret(ctx context.Context, id project.ID, key string) (bool, error) {
	secrets, err := s.listSecrets(ctx, id)
	if err != nil {
		return false, err
	}
	for _, secret := range secrets {
		if secret.Key == key {
			return true, nil
		}
	}
	return false, nil
}

// RefreshEnvironment rewrites the project's .env file and gives its container
// the current variables of plain and protected secrets, without the stale
// ones. The vault service calls it after a change.
func (s *Service) RefreshEnvironment(ctx context.Context, id project.ID, stale []string) error {
	m, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.secrets.refresh(ctx, m, stale)
}

// MoveSecrets hands the project's plain secrets, with their values, to
// protect, which stores some of them in the vault and returns their keys.
// Their readable copies are then replaced by placeholders. No secret of the
// project changes meanwhile. It is for the vault service, which moves them
// once: it checks no permission.
func (s *Service) MoveSecrets(ctx context.Context, id project.ID, protect func(readable []project.Secret) ([]string, error)) error {
	m, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.secrets.move(ctx, m, protect)
}

// ReadableSecrets returns the project's plain secrets with their values. Like
// MoveSecrets it is for the vault service and checks no permission.
func (s *Service) ReadableSecrets(ctx context.Context, id project.ID) ([]project.Secret, error) {
	return s.listSecrets(ctx, id)
}

// ContainerAddresses returns the network addresses of the project's container.
func (s *Service) ContainerAddresses(ctx context.Context, id project.ID) ([]string, error) {
	m, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.containerProbe == nil || m.ContainerName == "" {
		return nil, nil
	}
	return s.containerProbe.Addresses(ctx, m.ContainerName)
}

// RequestFromContainer has the project's running container send a GET to url.
// What the container says about the answer is not to be trusted, so only a
// failure to send is reported.
func (s *Service) RequestFromContainer(ctx context.Context, id project.ID, url string) error {
	m, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if s.containerProbe == nil || m.ContainerName == "" {
		return errors.New("container network probe unavailable")
	}
	return s.containerProbe.Request(ctx, m.ContainerName, url)
}

// SetSecret authorizes and audits a project environment variable update.
func (s *Service) SetSecret(ctx context.Context, id project.ID, key, value string) (project.Secret, error) {
	if err := bind(s.authorizer, project.PermissionSecretsManage)(ctx, id); err != nil {
		return project.Secret{}, err
	}
	secret, err := s.setSecret(ctx, id, key, value)
	s.record(ctx, coreaudit.ActionProjectSecretSet, auditTargetID(id), coreaudit.Meta{"key": key}, err)
	return secret, err
}

// setSecret validates the key and propagates the updated project secret.
func (s *Service) setSecret(ctx context.Context, id project.ID, key, value string) (project.Secret, error) {
	if !project.ValidID(id) {
		return project.Secret{}, project.ErrInvalidID
	}
	if !ValidSecretKey(key) {
		return project.Secret{}, project.ErrInvalidSecretKey
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return project.Secret{}, err
	}
	return s.secrets.set(ctx, m, key, value)
}

// DeleteSecret authorizes and audits deletion of a project environment variable.
func (s *Service) DeleteSecret(ctx context.Context, id project.ID, key string) error {
	if err := bind(s.authorizer, project.PermissionSecretsManage)(ctx, id); err != nil {
		return err
	}
	err := s.deleteSecret(ctx, id, key)
	s.record(ctx, coreaudit.ActionProjectSecretDelete, auditTargetID(id), coreaudit.Meta{"key": key}, err)
	return err
}

// deleteSecret validates the key and removes it from the project's environment.
func (s *Service) deleteSecret(ctx context.Context, id project.ID, key string) error {
	if !project.ValidID(id) {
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
func (s *Service) List(ctx context.Context) ([]project.Meta, error) {
	return s.repo.List(ctx)
}

// ListVisible returns projects the caller can see. Admins see everything;
// non-admins only see projects where they're a member. callerEmail is
// already normalized when this is called from the handler.
func (s *Service) ListVisible(ctx context.Context, callerEmail string, isAdmin bool) ([]project.Meta, error) {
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
func (s *Service) Get(ctx context.Context, id project.ID) (project.Meta, error) {
	if !project.ValidID(id) {
		return project.Meta{}, project.ErrInvalidID
	}
	return s.repo.Get(ctx, id)
}

// GetBySlug finds a project by its preview hostname slug.
func (s *Service) GetBySlug(ctx context.Context, slug string) (project.Meta, error) {
	if !project.ValidSlug(slug) {
		return project.Meta{}, project.ErrNotFound
	}
	return s.repo.GetBySlug(ctx, slug)
}

// WorkspaceForProject resolves the host workspace directory for a project.
func (s *Service) WorkspaceForProject(ctx context.Context, id project.ID) (string, error) {
	p, err := s.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return p.Cwd, nil
}

// Create provisions a new project. callerEmail (if non-empty) is added to
// the project's access list so the creator immediately has access.
func (s *Service) Create(ctx context.Context, in CreateInput, callerEmail string) (project.Meta, error) {
	if err := s.authorizer.Require(ctx, coreaccess.Check{Permission: project.PermissionCreate, Scope: coreaccess.PlatformScope()}); err != nil {
		return project.Meta{}, err
	}
	m, err := s.create(ctx, in, callerEmail)
	target := auditProjectTarget(m.ID, m)
	if target.Name == "" {
		// The store never assigned an id or name, so record the request.
		target.Name = strings.TrimSpace(in.Name)
	}
	s.record(ctx, coreaudit.ActionProjectCreate, target, coreaudit.Meta{"slug": m.Slug, "status": string(m.Status)}, err)
	return m, err
}

// create provisions and records a project and seeds its creator's access.
func (s *Service) create(ctx context.Context, in CreateInput, callerEmail string) (project.Meta, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return project.Meta{}, project.ErrNameRequired
	}
	if strings.Contains(name, "--") {
		return project.Meta{}, project.ErrReservedNameSeparator
	}
	// Refuse before anything is recorded, so a full disk surfaces as a clear
	// error on the create request rather than a project stuck in an error
	// state carrying the transcript of a failed image unpack.
	if s.containerLifecycle != nil {
		if err := s.containerLifecycle.CheckCapacity(ctx); err != nil {
			return project.Meta{}, err
		}
	}

	release, _ := coreversion.ParseRelease(s.buildVersion)
	m, err := s.repo.Create(ctx, project.Meta{
		CreatedRelease: release.String(),
		Name:           name,
		Slug:           project.Slugify(name),
		Status:         project.StatusProvisioning,
	})
	if err != nil {
		return project.Meta{}, err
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
		if syncErr := s.secrets.fill(ctx, m); syncErr != nil {
			log.Printf("projects: sync env to %s after launch: %v", m.ContainerName, syncErr)
		}
		if err := s.ensureUserSetup(ctx, m); err != nil {
			return s.repo.SetStatus(ctx, m.ID, project.StatusError, err.Error())
		}
	}
	return s.setSetupComplete(ctx, m.ID)
}

// Update validates and applies a project rename.
func (s *Service) Update(ctx context.Context, id project.ID, in UpdateInput) (project.Meta, error) {
	if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
		return project.Meta{}, err
	}
	if !project.ValidID(id) {
		return project.Meta{}, project.ErrInvalidID
	}
	if in.Name != nil && strings.Contains(*in.Name, "--") {
		return project.Meta{}, project.ErrReservedNameSeparator
	}
	previous, _ := s.repo.Get(ctx, id)
	m, err := s.repo.Update(ctx, id, func(m *project.Meta) {
		if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
			m.Name = strings.TrimSpace(*in.Name)
		}
	})
	// Name is the only field UpdateInput can change today, so an update that
	// carries one is a rename.
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		s.record(
			ctx,
			coreaudit.ActionProjectRename,
			auditProjectTarget(id, m),
			coreaudit.Meta{"from": previous.Name, "to": strings.TrimSpace(*in.Name)},
			err,
		)
	}
	return m, err
}

// SetContainerLimits validates and persists project-level LXD overrides. The
// running or stopped container is updated immediately; a missing container
// retains the desired values in metadata for its next launch.
func (s *Service) SetContainerLimits(ctx context.Context, id project.ID, limits project.ContainerLimits) (ContainerInspect, error) {
	if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
		return ContainerInspect{}, err
	}
	info, err := s.setContainerLimits(ctx, id, limits)
	s.record(
		ctx,
		coreaudit.ActionProjectContainerLimits,
		auditTargetID(id),
		coreaudit.Meta{"cpu": limits.CPU, "memory": limits.Memory, "disk": limits.Disk},
		err,
	)
	return info, err
}

// Reorder persists the requested ordering after checking each project's permissions.
func (s *Service) Reorder(ctx context.Context, ids []project.ID) ([]project.Meta, error) {
	for _, id := range ids {
		if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
			return nil, err
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}

	base := time.Now().UnixMilli()
	seen := map[project.ID]bool{}
	out := make([]project.Meta, 0, len(ids))
	for i, id := range ids {
		if !project.ValidID(id) {
			return nil, project.ErrInvalidID
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		order := base - int64(i)
		m, err := s.repo.Update(ctx, id, func(m *project.Meta) {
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
func (s *Service) Delete(ctx context.Context, id project.ID) error {
	if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
		return err
	}
	deleted, err := s.delete(ctx, id)
	s.record(ctx, coreaudit.ActionProjectDelete, auditProjectTarget(id, deleted), nil, err)
	return err
}

// delete removes the project's chats, runtime, and durable records.
func (s *Service) delete(ctx context.Context, id project.ID) (project.Meta, error) {
	if !project.ValidID(id) {
		return project.Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return project.Meta{}, err
	}
	s.stopping(id)
	if s.chats != nil {
		if err := s.chats.DeleteProjectChats(ctx, id); err != nil {
			return m, fmt.Errorf("delete project chats: %w", err)
		}
	}
	if s.applications != nil {
		if err := s.applications.DeleteProjectApplications(ctx, id); err != nil {
			log.Printf("projects: delete applications %s: %v", id, err)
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
	if s.secrets.protected != nil {
		if err := s.secrets.protected.DeleteProject(ctx, id); err != nil {
			log.Printf("projects: delete protected secrets %s: %v", id, err)
		}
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
func (s *Service) Start(ctx context.Context, id project.ID) (project.Meta, error) {
	if err := s.requireLifecycle(ctx, id); err != nil {
		return project.Meta{}, err
	}
	return s.start(ctx, id)
}

// start is Start without authorization, for callers inside this package that
// are already acting under another permission.
func (s *Service) start(ctx context.Context, id project.ID) (project.Meta, error) {
	if !project.ValidID(id) {
		return project.Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, converged, err := s.startLocked(ctx, id)
	// Start is idempotent and every agent run calls it. Only an actual
	// transition (or a failure) is worth an audit line.
	if converged || err != nil {
		s.record(ctx, coreaudit.ActionProjectContainerStart, auditProjectTarget(id, m), nil, err)
	}
	return m, err
}

// Upgrade replaces one project container through the same convergence path
// used by normal starts. Legacy agent homes are migrated before deletion.
func (s *Service) Upgrade(ctx context.Context, id project.ID, includeBusy bool) (project.Meta, error) {
	if err := bind(s.authorizer, project.PermissionControlsManage)(ctx, id); err != nil {
		return project.Meta{}, err
	}
	m, err := s.upgrade(ctx, id, includeBusy)
	s.record(
		ctx,
		coreaudit.ActionProjectContainerRecycle,
		auditProjectTarget(id, m),
		coreaudit.Meta{"includeBusy": includeBusy},
		err,
	)
	return m, err
}

// Stop authorizes, serializes, and audits stopping the project's container.
func (s *Service) Stop(ctx context.Context, id project.ID) (project.Meta, error) {
	if err := s.requireLifecycle(ctx, id); err != nil {
		return project.Meta{}, err
	}
	m, err := s.stop(ctx, id)
	s.record(ctx, coreaudit.ActionProjectContainerStop, auditProjectTarget(id, m), nil, err)
	return m, err
}

// Restart force-restarts the project's container. Unlike Stop, this works
// even when the workspace is wedged at its resource limits: the kill comes
// from the host kernel and needs no cooperation from processes inside. A
// missing container is launched instead, so Restart always converges on a
// running workspace.
func (s *Service) Restart(ctx context.Context, id project.ID) (project.Meta, error) {
	if err := s.requireLifecycle(ctx, id); err != nil {
		return project.Meta{}, err
	}
	m, err := s.restart(ctx, id)
	s.record(ctx, coreaudit.ActionProjectContainerRestart, auditProjectTarget(id, m), nil, err)
	return m, err
}

// RepairNetwork re-runs eth0 configuration inside the project's container
// and returns a fresh inspection once an IPv4 address is back (or after a
// short grace period if DHCP is slow). Manual recovery for the
// networkd-dropped-lease failure mode.
func (s *Service) RepairNetwork(ctx context.Context, id project.ID) (ContainerInspect, error) {
	if err := s.requireLifecycle(ctx, id); err != nil {
		return ContainerInspect{}, err
	}
	info, err := s.repairNetwork(ctx, id)
	s.record(ctx, coreaudit.ActionProjectContainerRepair, auditTargetID(id), nil, err)
	return info, err
}

// ListContainerApps returns the guest listeners visible to the caller.
func (s *Service) ListContainerApps(ctx context.Context, id project.ID) ([]ContainerApp, error) {
	if err := s.workspace.RequireTool(ctx, workspaceaccess.Browser, string(id)); err != nil {
		return nil, err
	}
	if !project.ValidID(id) {
		return nil, project.ErrInvalidID
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.containerListeners == nil || m.ContainerName == "" {
		return nil, nil
	}
	apps, err := s.containerListeners.List(ctx, m.ContainerName)
	if err == nil {
		return apps, nil
	}
	// Discovery runs `ss` inside the container, so it fails while the
	// container is stopped, starting, or force-restarting. Such a container
	// has no listeners; only a failure in a running one is an error.
	if s.containerLifecycle != nil {
		state, stateErr := s.containerLifecycle.State(ctx, m.ContainerName)
		if stateErr == nil && state != project.ContainerStateRunning {
			return nil, nil
		}
	}
	log.Printf("projects: list listeners in %s: %v", m.ContainerName, err)
	return nil, err
}

// HasAccess returns true if email is in the project's membership list.
// Empty / unknown email always returns false. Admin checks live in the
// caller; this method only looks at the access list.
func (s *Service) HasAccess(ctx context.Context, id project.ID, email string) (bool, error) {
	if !project.ValidID(id) {
		return false, project.ErrInvalidID
	}
	return s.access.has(ctx, id, email)
}

// WorkspaceMember identifies the only possible account owner for a local
// process. A workspace proves project membership, never which of several
// people started a process. Do not select a user in a shared project.
func (s *Service) WorkspaceMember(ctx context.Context, id project.ID) (string, error) {
	meta, err := s.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if meta.Status != project.StatusRunning || meta.SetupFailed {
		return "", coreaccess.ErrDenied
	}
	members, err := s.access.list(ctx, id)
	if err != nil {
		return "", err
	}
	if len(members) != 1 || members[0] == "" {
		return "", coreaccess.ErrDenied
	}
	return members[0], nil
}

// ListAccess returns the sorted, normalized membership list for a project.
func (s *Service) ListAccess(ctx context.Context, id project.ID) ([]string, error) {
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
func (s *Service) AddAccess(ctx context.Context, id project.ID, email string) error {
	if err := s.requireAccess(ctx, id); err != nil {
		return err
	}
	err := s.addAccess(ctx, id, email)
	s.record(ctx, coreaudit.ActionProjectMemberAdd, auditTargetID(id), coreaudit.Meta{"member": email}, err)
	return err
}

// addAccess verifies the project exists and adds its member.
func (s *Service) addAccess(ctx context.Context, id project.ID, email string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return s.access.add(ctx, id, email)
}

// RemoveAccess deletes email from the project's membership list.
func (s *Service) RemoveAccess(ctx context.Context, id project.ID, email string) error {
	if err := s.requireAccess(ctx, id); err != nil {
		return err
	}
	err := s.removeAccess(ctx, id, email)
	s.record(ctx, coreaudit.ActionProjectMemberRemove, auditTargetID(id), coreaudit.Meta{"member": email}, err)
	return err
}

// removeAccess verifies the project exists and removes its member.
func (s *Service) removeAccess(ctx context.Context, id project.ID, email string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return s.access.remove(ctx, id, email)
}

// CountAccess returns how many members the project has.
func (s *Service) CountAccess(ctx context.Context, id project.ID) (int, error) {
	if !project.ValidID(id) {
		return 0, project.ErrInvalidID
	}
	return s.access.count(ctx, id)
}

// AuthorizeResource enforces the membership gate shared by native and delegated project routes.
func (s *Service) AuthorizeResource(ctx context.Context, id project.ID, caller Caller) error {
	if caller.IsAdmin {
		return nil
	}
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	if caller.Email != "" {
		allowed, err := s.HasAccess(ctx, id, caller.Email)
		if err != nil {
			return err
		}
		if allowed {
			return nil
		}
	}
	return project.ErrNotMember
}

// AddMember verifies account registration before applying the audited membership change.
func (s *Service) AddMember(ctx context.Context, id project.ID, email string, users RegisteredUsers) error {
	if users != nil {
		registered, err := users.IsRegistered(ctx, email)
		if err != nil {
			return err
		}
		if !registered {
			return project.ErrUnregisteredMember
		}
	}
	return s.AddAccess(ctx, id, email)
}

// RemoveMember keeps a nonadministrator from removing the last member.
func (s *Service) RemoveMember(ctx context.Context, id project.ID, email string, caller Caller) error {
	if !caller.IsAdmin {
		members, err := s.ListAccess(ctx, id)
		if err != nil {
			return err
		}
		if len(members) <= 1 {
			return project.ErrLastMember
		}
	}
	return s.RemoveAccess(ctx, id, email)
}
