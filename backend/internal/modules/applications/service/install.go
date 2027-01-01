package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// provisioner installs applications: it validates a request, claims the
// application's slot in its scope, provisions the container and backend
// halves, and records the instance. Installing globally an application that
// lives in project containers installs it into every project.
type provisioner struct {
	inventory *inventory
	installer Installer
	projects  ProjectContainers
	ports     PortAllocator
	backends  *backendRunner
	lifecycle *lifecycle
	events    *lifecycleEvents
	futrxApps *futrxApps
	// slots serializes installs of one application in one scope.
	slots instanceLockSet
}

// InstallRequest is a validated user request to install an application.
type InstallRequest struct {
	ApplicationID string
	Scope         applications.Scope
	ProjectID     string
	Name          string
	Env           map[string]string
	ExternalPort  int    // 0 = auto-allocate
	BindAddress   string // "" = application default
}

// InstallSpec is everything Installer needs to realize an instance in a
// container. It is derived from an Application plus the user's resolved inputs.
type InstallSpec struct {
	Application Application
	Instance    applications.Instance
	// RetryCleanup protects local edits during automatic teardown of a failed install.
	RetryCleanup bool
}

// install validates the request, provisions the app in a container, and
// persists the resulting instance.
func (p *provisioner) install(ctx context.Context, req InstallRequest) (View, error) {
	application, ok := p.inventory.registry.Get(req.ApplicationID)
	if !ok {
		return View{}, applications.ErrUnknownApplication
	}
	if !req.Scope.Valid() || !application.SupportsScope(req.Scope) {
		return View{}, applications.ErrScope
	}
	if req.Scope == applications.ScopeGlobal && application.GloballyInstalledInsideContainers {
		return p.intoEveryProject(ctx, req, application)
	}
	return p.instance(ctx, req, application)
}

// intoEveryProject is the global placement for an application that
// lives inside project containers: it creates an ordinary project instance in
// each existing project rather than one instance in a dedicated container.
// A project that already holds the application is skipped, so the request can
// be repeated after a partial failure. The view is the last copy installed.
func (p *provisioner) intoEveryProject(ctx context.Context, req InstallRequest, application Application) (View, error) {
	if p.projects == nil {
		return View{}, applications.ErrUnavailable
	}
	projectIDs, err := p.projects.ListProjectIDs(ctx)
	if err != nil {
		return View{}, err
	}
	var installed View
	for index, projectID := range projectIDs {
		if err := ctx.Err(); err != nil {
			return installed, err
		}
		reportInstallProject(ctx, projectID, index, len(projectIDs))
		projectReq := req
		projectReq.Scope, projectReq.ProjectID = applications.ScopeProject, projectID
		view, err := p.instance(ctx, projectReq, application)
		switch {
		case err == nil:
			installed = view
		case !errors.Is(err, applications.ErrAlreadyInstalled):
			return installed, fmt.Errorf("project %s: %w", projectID, err)
		}
		reportInstallProject(ctx, projectID, index+1, len(projectIDs))
	}
	return installed, nil
}

// instance provisions and persists one instance at the request's
// scope. It does not check that scope against the application, which is what
// lets a global install place project instances of a global-only application.
func (p *provisioner) instance(ctx context.Context, req InstallRequest, application Application) (View, error) {
	unlockSlot := p.slots.lock(string(req.Scope) + "\x00" + req.ProjectID + "\x00" + application.ID)
	defer unlockSlot()
	if err := ctx.Err(); err != nil {
		return View{}, err
	}
	ReportInstallProgress(ctx, "preparing", "Checking settings and cleaning up a previous failed attempt")
	if err := p.claimSlot(ctx, req.Scope, req.ProjectID, application.ID); err != nil {
		return View{}, err
	}

	id := newInstanceID()
	unlock := p.inventory.locks.lock(id)
	defer unlock()

	inst := applications.Instance{
		ID:            id,
		ApplicationID: application.ID,
		Name:          displayName(req.Name, application.Name),
		Scope:         req.Scope,
		ProjectID:     req.ProjectID,
		Status:        applications.StatusInstalling,
		CreatedAt:     p.inventory.now(),
		UpdatedAt:     p.inventory.now(),
	}

	recordProvisioning(&inst, application)

	// Resolve env inputs (apply defaults, generate secrets, enforce required).
	env, err := resolveEnv(application, req.Env)
	if err != nil {
		return View{}, err
	}
	inst.Env = env
	protectInstallInputs(ctx, application, env)
	if needsProvisioning(inst, application) {
		// UI-only and backend-only apps can install without a container runtime.
		if p.installer == nil {
			return View{}, applications.ErrUnavailable
		}
		// Portless infrastructure has no proxy device or host port.
		if application.NeedsPort() {
			inst.DeviceName = "app-" + id
			inst.InternalPort = application.Port.Internal
			inst.Protocol = protoOr(application.Port.Protocol, applications.ProtocolTCP)
			inst.BindAddress = bindOr(req.BindAddress, application.Port.BindAddress)
		}

		ReportInstallProgress(ctx, "workspace", "Preparing the application workspace")
		if err := p.resolveContainerTarget(ctx, req, &inst); err != nil {
			return View{}, err
		}
		if application.NeedsPort() {
			if err := p.allocateHostPort(ctx, req, application, &inst); err != nil {
				return View{}, err
			}
		}
	}

	if err := p.futrxApps.assign(ctx, &inst, application); err != nil {
		return View{}, err
	}

	// Persist as "installing" first so a crash mid-install is recoverable.
	if err := p.inventory.store.Put(ctx, inst); err != nil {
		return View{}, err
	}

	if needsProvisioning(inst, application) {
		if err := p.installer.Install(ctx, InstallSpec{Application: application, Instance: inst}); err != nil {
			_ = p.inventory.saveStatus(context.WithoutCancel(ctx), &inst, applications.StatusError, err.Error())
			return View{}, err
		}
	}
	// An application may ship a backend too — the container half provisions
	// the software, and the UI talks to the backend half.
	if err := p.backends.start(ctx, application, inst); err != nil {
		_ = p.inventory.saveStatus(context.WithoutCancel(ctx), &inst, applications.StatusError, err.Error())
		return View{}, err
	}
	if err := p.inventory.saveStatus(ctx, &inst, applications.StatusRunning, ""); err != nil {
		return View{}, err
	}
	p.events.installed(ctx, inst)
	return p.inventory.view(inst), nil
}

// resolveContainerTarget picks the container an instance runs in: a project's
// container (readied first) for project scope, or a dedicated one for global.
func (p *provisioner) resolveContainerTarget(ctx context.Context, req InstallRequest, inst *applications.Instance) error {
	switch req.Scope {
	case applications.ScopeProject:
		if req.ProjectID == "" {
			return applications.ErrProjectneeded
		}
		if p.projects == nil {
			return applications.ErrUnavailable
		}
		name, err := p.projects.ContainerName(ctx, req.ProjectID)
		if err != nil {
			return err
		}
		if err := p.projects.EnsureRunning(ctx, req.ProjectID); err != nil {
			return err
		}
		inst.ContainerName = name
	case applications.ScopeGlobal:
		inst.ContainerName = appContainerName(inst.ID)
	}
	return nil
}

// allocateHostPort assigns a free host port, preferring the requested port,
// then the application default, then the internal port.
func (p *provisioner) allocateHostPort(ctx context.Context, req InstallRequest, application Application, inst *applications.Instance) error {
	preferred := req.ExternalPort
	if preferred == 0 {
		preferred = application.Port.DefaultExternal
	}
	if preferred == 0 {
		preferred = application.Port.Internal
	}
	if req.ExternalPort != 0 && (req.ExternalPort < 1 || req.ExternalPort > 65535) {
		return applications.ErrPortRange
	}
	taken, err := p.inventory.reservedPorts(ctx)
	if err != nil {
		return err
	}
	port, err := p.ports.Allocate(ctx, inst.BindAddress, preferred, taken)
	if err != nil {
		return err
	}
	inst.ExternalPort = port
	return nil
}

// claimSlot enforces one instance per application per scope, and decides what
// installing over an existing one means.
//
// An instance whose install failed is not an installation: it is the record of
// an attempt, kept so its error and whatever it left in a container stay
// visible and inspectable. Refusing to install over it would leave the user
// with a row they cannot act on except by uninstalling it by hand — so
// installing again is treated as a retry, and the failed attempt is torn down
// without authorizing deletion of local edits.
//
// Installing over a *working* instance is still refused. That is the invariant
// the rest of the system reads: one running copy per application per scope, so an
// extension's identity and its backend are unambiguous.
func (p *provisioner) claimSlot(ctx context.Context, scope applications.Scope, projectID, applicationID string) error {
	existing, found, err := p.inventory.instanceOfApplication(ctx, scope, projectID, applicationID)
	if err != nil || !found {
		return err
	}
	if existing.Status != applications.StatusError {
		return applications.ErrAlreadyInstalled
	}
	application, ok := p.inventory.registry.Get(existing.ApplicationID)
	if !ok {
		return applications.ErrUnknownApplication
	}
	protectInstallInputs(ctx, application, existing.Env)
	if err := p.lifecycle.teardown(ctx, InstallSpec{Application: application, Instance: existing, RetryCleanup: true}); err != nil {
		return err
	}
	return p.inventory.store.Delete(ctx, existing.ID)
}

// appContainerName names the dedicated container of a global instance.
func appContainerName(id string) string {
	// id is 12 hex chars, so the name stays well within LXD's 63-char limit.
	return applications.AppContainerPrefix + id
}

// newInstanceID returns a random 12-hex-character instance id.
func newInstanceID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// displayName is the requested name, or the application's when none was given.
func displayName(requested, fallback string) string {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return fallback
	}
	return requested
}

// protoOr is p, or def when p is empty.
func protoOr(p, def applications.Protocol) applications.Protocol {
	if p == "" {
		return def
	}
	return p
}

// bindOr is the first non-blank bind address of a and b, or 127.0.0.1.
func bindOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	if strings.TrimSpace(b) != "" {
		return b
	}
	return "127.0.0.1"
}
