// Package service is the installable applications module's business logic:
// databases and other services a user installs with one click, either
// globally (its own dedicated container, shared by the whole server) or
// scoped to a single project (installed inside that project's container),
// plus the browser extensions, Go backends, agent tools, and web origins
// those applications ship.
//
// The catalog of installable applications is loaded through the Registry.
// Each installed copy is an Instance, persisted through the Store and
// realized in a container through the Installer.
//
// The module's constants and errors are in the applications package one
// folder up. Code outside the module imports this package as
// applicationsservice.
package service

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/modules/workspaceaccess/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Service is the policy layer for installable applications. It is a facade:
// each group of operations is carried out by a smaller part that holds only
// what that group needs.
type Service struct {
	inventory    *inventory
	backends     *backendRunner
	lifecycle    *lifecycle
	installs     *provisioner
	installRuns  *installRuns
	upgrades     *upgrader
	recovery     *projectRecovery
	packages     *packageManager
	marketplace  *marketplace
	eventRouter  *applicationEventRouter
	background   *backgroundRestorer
	agentRuntime *agentRuntime
	agentTurns   *agentTurns
	agentTools   *applicationTools
	webTargets   *webTargets
	webAccess    *webAccess
	visibility   *projectVisibility
	futrxApps    *futrxApps
}

// Registry provides the validated catalog of installable applications.
type Registry interface {
	List() []Application
	Get(id string) (Application, bool)
	// UIAsset returns one file from an application's ui/ directory. assetPath is
	// relative to that directory ("scripts/main.js"); anything escaping it, or
	// belonging to an application without a ui/, reports not found.
	UIAsset(applicationID, assetPath string) ([]byte, bool)
}

// Installer realizes and controls app instances inside containers. It owns the
// lxc-facing side: running the install script, systemd start/stop, and the
// host proxy device that exposes the port.
type Installer interface {
	// Install (re)runs the application's install script and (re)creates the proxy
	// device so the app is reachable on the host.
	Install(ctx context.Context, spec InstallSpec) error
	// Start starts the app's service and ensures its proxy device exists.
	Start(ctx context.Context, spec InstallSpec) error
	// Stop stops the app's service and removes its proxy device so the host
	// port is released.
	Stop(ctx context.Context, spec InstallSpec) error
	// Uninstall removes the proxy device and, for global scope, deletes the
	// dedicated container.
	Uninstall(ctx context.Context, spec InstallSpec) error
	// Expose (re)creates only the host proxy device for an instance, without
	// re-running the install script. Used for cheap external-port changes.
	Expose(ctx context.Context, spec InstallSpec) error
}

// BackendHost runs a verified application executable as a child
// process, one per instance, forwarding calls to it. It owns everything
// go-plugin-facing, so the service layer never launches a process itself.
//
// Every method is safe on an instance whose application ships no backend: the service
// checks that before calling, but a host that is asked anyway must not create
// one.
type BackendHost interface {
	// Ensure reuses a matching instance process or starts the verified
	// executable and returns its manifest-enriched descriptor.
	Ensure(ctx context.Context, instance api.Instance) (api.Descriptor, error)
	// Call forwards one request, starting the backend first if it is not
	// running — which is what makes installed backends survive a server
	// restart without a start sweep.
	Call(ctx context.Context, instance api.Instance, request api.Request) (api.Response, error)
	// Notify delivers one subscribed event, lazily starting the backend after a
	// Remote process restart in the same way Call does.
	Notify(ctx context.Context, instance api.Instance, event api.Event) error
	// Stop terminates the instance's backend process, keeping its data
	// directory so a later start resumes with it.
	Stop(ctx context.Context, instanceID string) error
	// Remove stops the backend and deletes the instance's data directory.
	Remove(ctx context.Context, instanceID string) error
	// InvalidateApplication retires existing processes and prevents an
	// in-flight launch from using a superseded release. The next call resolves
	// the current executable.
	InvalidateApplication(applicationID string)
	// RemoveApplicationCache stops stale processes and evicts shared binaries after package deletion.
	RemoveApplicationCache(applicationID string) error
}

// EventSource is the process-wide stream of validated application and core
// events. The service subscribes once and owns routing those events to running
// application backend instances.
type EventSource interface {
	Subscribe(func(context.Context, api.Event)) (unsubscribe func())
}

// Store persists installed instances. Global instances are keyed only by ID;
// project instances are additionally partitioned by project.
type Store interface {
	ListGlobal(ctx context.Context) ([]applications.Instance, error)
	ListProject(ctx context.Context, projectID string) ([]applications.Instance, error)
	// ListAll returns every instance across all scopes, used for host-port
	// conflict checks.
	ListAll(ctx context.Context) ([]applications.Instance, error)
	Get(ctx context.Context, id string) (applications.Instance, bool, error)
	Put(ctx context.Context, inst applications.Instance) error
	Delete(ctx context.Context, id string) error
}

// ProjectContainers resolves and readies a project's container. Implemented by
// the project service so applications never depends on it directly.
type ProjectContainers interface {
	// ContainerName returns the LXD container name (slug) for a project.
	ContainerName(ctx context.Context, projectID string) (string, error)
	// EnsureRunning converges the project container to a running state.
	EnsureRunning(ctx context.Context, projectID string) error
	// ListProjectIDs returns every project, for global installs into projects.
	ListProjectIDs(ctx context.Context) ([]string, error)
}

// RunningProjects is the optional project-state capability used when deciding
// whether startup upgrades can run without waking an idle project container.
type RunningProjects interface {
	Running(ctx context.Context, projectID string) (bool, error)
}

// PortAllocator picks a free host port for a new proxy device.
type PortAllocator interface {
	// Allocate returns the first free host port at or after preferred, skipping
	// any port in taken (ports the caller already reserved this pass).
	Allocate(ctx context.Context, bindAddress string, preferred int, taken map[int]bool) (int, error)
}

// ApplicationLifecyclePublisher is the success-notification capability used
// by this service. Its concrete publisher and subscriber registry live in
// internal/core/events; the producer depends only on the facts it emits.
type ApplicationLifecyclePublisher interface {
	PublishApplicationAdded(context.Context, string)
	PublishApplicationUpdated(context.Context, string)
	PublishApplicationDeleted(context.Context, string)
	PublishApplicationInstalled(context.Context, string, string, string, string)
	PublishApplicationUninstalled(context.Context, string, string, string, string)
	PublishApplicationStarted(context.Context, string, string, string, string)
	PublishApplicationStopped(context.Context, string, string, string, string)
}

// PackageCatalog manages releases in the persistent package store. Services
// without it can still read entries supplied by Registry.
type PackageCatalog interface {
	// Packages lists every stored package, including ones that failed to load
	// — which is the only place the reason a package is missing from the
	// catalog can be reported, so the listing is a view rather than the record.
	Packages() []PackageView
	// AddPackage validates and stores a release, reloads the catalog and
	// reports whether an existing application was replaced.
	AddPackage(upload applications.PackageUpload) (applications.PackageMutation, error)
	// RemovePackage deletes a stored package and its catalog entry.
	RemovePackage(id string) error
}

// Marketplace reads a verified release catalog and opens its archives.
type Marketplace interface {
	// Entries returns the verified index, keyed by application id.
	Entries(ctx context.Context) (map[string]MarketplaceEntry, error)
	// OpenArchive starts downloading one release. The caller closes the body
	// after the package store has verified it against the signed digest.
	OpenArchive(ctx context.Context, release MarketplaceRelease) (MarketplaceArchive, error)
}

// Accounts answers who is registered and who administers the server.
// *serviceauth.Service implements it.
type Accounts interface {
	IsRegistered(ctx context.Context, email string) (bool, error)
	IsAdmin(ctx context.Context, email string) (bool, error)
}

// ProjectDirectory lists the projects a user can see. *projectservice.Service
// implements it.
type ProjectDirectory interface {
	ListVisible(ctx context.Context, email string, isAdmin bool) ([]project.Meta, error)
}

// Clock returns the current unix time; injectable for tests.
type Clock func() int64

// Option supplies an optional dependency to the applications service.
type Option func(*settings)

// settings collects what the options supply before New builds the parts of
// the service from them.
type settings struct {
	lookups            projectLookups
	backendHost        BackendHost
	mail               ApplicationMail
	secrets            ApplicationSecrets
	packageCatalog     PackageCatalog
	marketplace        Marketplace
	publisher          ApplicationLifecyclePublisher
	eventSource        EventSource
	eventContext       context.Context
	installRunsContext context.Context
	agentContext       context.Context
	agentDependencies  *AgentDependencies
	agentToolURL       *string
	workspaceAccess    *workspaceaccessservice.Service
	audit              coreaudit.Recorder
	clock              func() time.Time
	accounts           Accounts
	projectDirectory   ProjectDirectory
	permissions        ApplicationPermissionRegistry
	authorizer         Authorizer
	launchURL          LaunchURL
}

// WithApplicationSecrets connects the SDK to the host vault.
func WithApplicationSecrets(vault ApplicationSecrets) Option {
	return func(s *settings) { s.secrets, s.mail = vault, vault }
}

// WithApplicationMail connects opted-in project backends to the mail broker.
func WithApplicationMail(mail ApplicationMail) Option {
	return func(s *settings) { s.mail = mail }
}

// WithBackendHost enables applications that ship a host backend. Without it,
// their catalog entries still load and every backend call reports the module
// unavailable.
func WithBackendHost(host BackendHost) Option {
	return func(s *settings) {
		if host != nil {
			s.backendHost = host
		}
	}
}

// WithPackageCatalog enables package listing, replacement and removal. Without
// it the package routes report that management is unavailable.
func WithPackageCatalog(packages PackageCatalog) Option {
	return func(s *settings) {
		if packages != nil {
			s.packageCatalog = packages
		}
	}
}

// WithMarketplace supplies the signed binary catalog. Without it the
// marketplace routes report the marketplace unavailable.
func WithMarketplace(client Marketplace) Option {
	return func(s *settings) {
		if client != nil {
			s.marketplace = client
		}
	}
}

// WithLifecyclePublisher reports successful catalog and installed-copy
// transitions. It is optional so the applications service remains usable in
// isolated tools and tests that have no process-wide lifecycle composition.
func WithLifecyclePublisher(publisher ApplicationLifecyclePublisher) Option {
	return func(s *settings) {
		if publisher != nil {
			s.publisher = publisher
		}
	}
}

// WithEventSource routes process-wide events to running application backends.
// ctx owns the subscription and worker lifetime; cancellation unsubscribes and
// discards any events still queued during process shutdown.
func WithEventSource(ctx context.Context, source EventSource) Option {
	return func(s *settings) {
		if source != nil {
			s.eventContext = ctx
			s.eventSource = source
		}
	}
}

// WithInstallRuns binds observed installs to server shutdown.
// The legacy synchronous Install API remains available to application tooling.
func WithInstallRuns(ctx context.Context) Option {
	return func(s *settings) {
		s.installRunsContext = ctx
	}
}

// WithAgentRuntime lets application backends start and read agent turns. ctx
// bounds every turn the runtime starts.
func WithAgentRuntime(ctx context.Context, deps AgentDependencies) Option {
	return func(s *settings) {
		s.agentContext = ctx
		s.agentDependencies = &deps
	}
}

// WithAgentToolURL lets agent turns call application backends through
// baseURL's agent API.
func WithAgentToolURL(baseURL string) Option {
	return func(s *settings) {
		s.agentToolURL = &baseURL
	}
}

// WithWorkspaceAccess supplies the checks that guard opening the IDE,
// terminal, and file manager. Without it the IDE admits only the system actor
// and the terminal and file manager are denied.
func WithWorkspaceAccess(access *workspaceaccessservice.Service) Option {
	return func(s *settings) { s.workspaceAccess = access }
}

// WithClock sets the clock the permission failure log limiter reads. It
// defaults to time.Now.
func WithClock(now func() time.Time) Option {
	return func(s *settings) { s.clock = now }
}

// WithAudit records who opened a workspace application.
func WithAudit(recorder coreaudit.Recorder) Option {
	return func(s *settings) { s.audit = recorder }
}

// WithProjectVisibility supplies who is registered and which projects each
// user can see, which the web, socket, and UI extension routes are scoped by.
// Without it the web and socket routes report themselves unavailable and the
// UI extensions are the global ones only.
func WithProjectVisibility(accounts Accounts, projects ProjectDirectory) Option {
	return func(s *settings) {
		s.accounts = accounts
		s.projectDirectory = projects
	}
}

// WithPermissionRegistry registers the permissions installed applications
// declare. After every catalog change the service replaces the registry's
// application definitions with the full set the catalog now declares. Without
// it catalog changes register nothing.
func WithPermissionRegistry(registry ApplicationPermissionRegistry) Option {
	return func(s *settings) {
		if registry != nil {
			s.permissions = registry
		}
	}
}

// WithAuthorizer supplies the decisions on the permissions installed
// applications declare: the reserved project-use and platform-use actions and
// the granted actions stamped on a backend caller. Without it an application
// that declares a reserved action is denied to everyone.
func WithAuthorizer(authorizer Authorizer) Option {
	return func(s *settings) { s.authorizer = authorizer }
}

// WithLaunchURL supplies the addresses of application origins. Without it no
// installed FutrX app carries the address that opens it.
func WithLaunchURL(launchURL LaunchURL) Option {
	return func(s *settings) { s.launchURL = launchURL }
}

var (
	_ Store               = (*storage.Store)(nil)
	_ AgentTurnRepository = (*storage.TurnStore)(nil)
	_ PackageFiles        = (*storage.PackageStore)(nil)
)

// Open opens the installed-copy and agent-turn files in dataDir and returns a
// Service over them. Agent turns that WithAgentRuntime enables without a turn
// repository are kept in dataDir too. The wiring calls it; tests may use New.
func Open(
	dataDir string,
	registry Registry,
	installer Installer,
	projects ProjectContainers,
	ports PortAllocator,
	options ...Option,
) (*Service, error) {
	store, err := storage.New(dataDir)
	if err != nil {
		return nil, fmt.Errorf("init applications store: %w", err)
	}
	turns := storage.NewTurnStore(dataDir)
	options = append(options[:len(options):len(options)], func(s *settings) {
		if s.agentDependencies != nil && s.agentDependencies.Turns == nil {
			s.agentDependencies.Turns = turns
		}
	})
	return New(registry, store, installer, projects, ports, options...), nil
}

// New builds the applications service. installer/projects may be nil-backed on
// hosts without a container runtime; List/catalog still work.
func New(
	registry Registry,
	store Store,
	installer Installer,
	projects ProjectContainers,
	ports PortAllocator,
	options ...Option,
) *Service {
	var config settings
	for _, option := range options {
		option(&config)
	}
	inv := &inventory{registry: registry, store: store, now: func() int64 { return time.Now().Unix() }}
	events := &lifecycleEvents{publisher: config.publisher}
	gate := newPermissionGate(config.authorizer)
	gate.now = config.clock
	backends := &backendRunner{lookups: config.lookups, host: config.backendHost, mail: config.mail, secrets: config.secrets, inventory: inv, permissions: gate, audit: config.audit}
	var runtime *agentRuntime
	if config.agentDependencies != nil {
		runtime = newAgentRuntime(config.agentContext, *config.agentDependencies, inv)
	}
	targets := &webTargets{registry: registry, store: store}
	access := &webAccess{store: store, registry: registry, audit: config.audit, workspaceAccess: config.workspaceAccess, permissions: gate}
	futrx := &futrxApps{
		inventory: inv, installer: installer, projects: projects,
		targets: targets, access: access, launchURL: config.launchURL,
	}
	lifecycle := &lifecycle{
		inventory: inv, installer: installer, projects: projects,
		backends: backends, events: events, agent: runtime, futrxApps: futrx,
	}
	installs := &provisioner{
		inventory: inv, installer: installer, projects: projects, ports: ports,
		backends: backends, lifecycle: lifecycle, events: events, futrxApps: futrx,
	}
	upgrades := &upgrader{inventory: inv, installer: installer, projects: projects, backends: backends, futrxApps: futrx}
	packages := &packageManager{
		catalog: config.packageCatalog, inventory: inv, backends: backends,
		lifecycle: lifecycle, upgrades: upgrades, events: events,
		permissions: newPermissionSync(config.permissions, registry, config.audit),
	}
	s := &Service{
		inventory:   inv,
		backends:    backends,
		lifecycle:   lifecycle,
		installs:    installs,
		installRuns: &installRuns{ctx: config.installRunsContext, inventory: inv, installs: installs},
		upgrades:    upgrades,
		recovery: &projectRecovery{
			active:   make(map[string]*recoveryJob),
			slots:    make(chan struct{}, 4),
			restores: &restorer{inventory: inv, installer: installer, projects: projects, backends: backends, events: events, futrxApps: futrx},
		},
		packages:     packages,
		marketplace:  &marketplace{client: config.marketplace, inventory: inv, packages: packages, upgrades: upgrades},
		background:   &backgroundRestorer{inventory: inv, backends: backends},
		agentRuntime: runtime,
		agentTurns:   &agentTurns{inventory: inv, runtime: runtime},
		webTargets:   targets,
		webAccess:    access,
		futrxApps:    futrx,
		visibility:   &projectVisibility{accounts: config.accounts, projects: config.projectDirectory},
	}
	if config.agentToolURL != nil {
		s.agentTools = newApplicationTools(*config.agentToolURL, inv, runtime, backends, gate)
	}
	s.eventRouter = startEventRouter(config.eventContext, config.eventSource, inv, config.backendHost)
	return s
}

// Catalog returns the installable application catalog.
func (s *Service) Catalog() []Application { return s.inventory.registry.List() }

// ListGlobal returns installed global apps as API-safe views.
func (s *Service) ListGlobal(ctx context.Context) ([]View, error) {
	insts, err := s.inventory.store.ListGlobal(ctx)
	if err != nil {
		return nil, err
	}
	return s.inventory.views(insts), nil
}

// ListProject returns a project's installed apps as API-safe views.
func (s *Service) ListProject(ctx context.Context, projectID string) ([]View, error) {
	insts, err := s.inventory.store.ListProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return s.futrxApps.withLaunchURLs(ctx, s.inventory.views(insts)...), nil
}

// WebPort returns the declared HTTP port only for a running project install.
func (s *Service) WebPort(ctx context.Context, projectID, applicationID string) (int, bool, error) {
	target, ok, err := s.ProjectWebTarget(ctx, projectID, applicationID)
	return target.Port, ok, err
}

// Get returns a single instance as an API-safe view.
func (s *Service) Get(ctx context.Context, id string) (View, bool, error) {
	inst, ok, err := s.inventory.store.Get(ctx, id)
	if err != nil || !ok {
		return View{}, ok, err
	}
	return s.futrxApps.withLaunchURLs(ctx, s.inventory.view(inst))[0], true, nil
}

// Credentials returns full connection details for an instance, including secret
// env values and the canonical user/password/database resolved from the
// application's Connection descriptor. The transport layer authorizes the caller.
func (s *Service) Credentials(ctx context.Context, id string) (Credentials, error) {
	inst, application, err := s.inventory.load(ctx, id)
	if err != nil {
		return Credentials{}, err
	}
	return credentialsOf(inst, application), nil
}

// AuthorizeAdmin returns applications.ErrAdminRequired unless caller is an
// administrator. Global installations, packages, and the marketplace are
// server-wide infrastructure, so only administrators manage them.
func (s *Service) AuthorizeAdmin(caller coreaccess.Caller) error {
	return requireAdmin(caller)
}

// Install validates the request, provisions the app in a container, and
// persists the resulting instance.
func (s *Service) Install(ctx context.Context, req InstallRequest) (View, error) {
	view, err := s.installs.install(ctx, req)
	return s.futrxApps.withLaunchURLs(ctx, view)[0], err
}

// StartInstall validates the request and installs in the background,
// returning the run the caller can follow with Installations.
func (s *Service) StartInstall(ctx context.Context, req InstallRequest) (InstallRun, error) {
	return s.installRuns.start(ctx, req)
}

// Installations returns live attempts. After a restart, existing instance
// records make interrupted work retryable; the old live log is discarded.
func (s *Service) Installations(ctx context.Context, scope applications.Scope, project string) ([]InstallRun, error) {
	return s.installRuns.list(ctx, scope, project)
}

// Start starts a stopped instance.
func (s *Service) Start(ctx context.Context, id string) (View, error) {
	view, err := s.lifecycle.transition(ctx, id, applications.StatusRunning)
	return s.futrxApps.withLaunchURLs(ctx, view)[0], err
}

// FutrxAppLogs returns the newest journal lines of an instance's FutrX app.
// The caller carried by ctx must be allowed to open the app.
func (s *Service) FutrxAppLogs(ctx context.Context, id string) (string, error) {
	return s.futrxApps.logs(ctx, id)
}

// UsesFutrxAppPort reports whether an installed FutrX app holds port, so it is
// never opened to people outside the project.
func (s *Service) UsesFutrxAppPort(ctx context.Context, port int) bool {
	return s.futrxApps.usesPort(ctx, port)
}

// AuthorizePort checks the caller carried by ctx against the applications that
// answer on port in a project, so a preview address is no way around the
// permissions of an application. Refusals are marked as in AuthorizeWeb.
func (s *Service) AuthorizePort(ctx context.Context, projectID string, port int) error {
	return classifyAccessError(s.futrxApps.authorizePort(ctx, projectID, port))
}

// Stop stops a running instance and releases its host port.
func (s *Service) Stop(ctx context.Context, id string) (View, error) {
	return s.lifecycle.transition(ctx, id, applications.StatusStopped)
}

// SetPort changes the external host port of an instance.
func (s *Service) SetPort(ctx context.Context, id string, port int) (View, error) {
	view, err := s.lifecycle.setPort(ctx, id, port)
	return s.futrxApps.withLaunchURLs(ctx, view)[0], err
}

// Uninstall removes an instance and everything it left behind.
func (s *Service) Uninstall(ctx context.Context, id string) error {
	return s.lifecycle.uninstall(ctx, id)
}

// DescribeBackend starts the instance's backend if needed and returns what it says
// about itself, including the routes an extension may call.
func (s *Service) DescribeBackend(ctx context.Context, id string, caller coreaccess.Caller) (BackendDescriptor, error) {
	return s.backends.describe(ctx, id, backendCaller(caller))
}

// CallBackend forwards one request to an instance's backend. The caller is
// resolved by the transport and stamped here rather than read from the
// request, so a backend can trust Request.Caller no matter what the browser
// sent.
func (s *Service) CallBackend(ctx context.Context, id string, request api.Request, caller coreaccess.Caller) (api.Response, error) {
	request.Agent = nil
	return s.backends.call(ctx, id, request, backendCaller(caller))
}

// RestoreBackend starts a previously running backend with the startup
// deadline, independent of the timeout for individual calls.
func (s *Service) RestoreBackend(ctx context.Context, id string) error {
	return s.backends.restore(ctx, id)
}

// StartBackground restores only running instances whose manifests explicitly
// request background execution. Ordinary request-driven backends stay lazy.
// Composition binds host capabilities before starting this worker.
func (s *Service) StartBackground(ctx context.Context) {
	s.background.start(ctx)
}

// RestoreBackground restores every running background backend once.
func (s *Service) RestoreBackground(ctx context.Context) {
	s.background.restore(ctx)
}

// Close drains recovery workers and stops event routing and subscriptions.
// The process composition root calls this before shutting down backend
// children so an already accepted event cannot lazily launch a child after the
// host has taken its shutdown snapshot. It is safe to call more than once.
func (s *Service) Close() {
	s.recovery.close()
	s.background.close()
	if s.agentRuntime != nil {
		s.agentRuntime.close()
	}
	if s.eventRouter != nil {
		s.eventRouter.Close()
	}
}

// IssueApplicationTools grants a turn access only to running, explicitly
// opted-in installations visible to that chat. A background application's
// tools are limited to its own installation; workflow permissions stay in it.
func (s *Service) IssueApplicationTools(ctx context.Context, request runservice.ApplicationToolRequest) (runservice.ApplicationToolAccess, error) {
	if s.agentTools == nil {
		return runservice.ApplicationToolAccess{}, nil
	}
	return s.agentTools.issue(ctx, request)
}

// CallAgentApplication forwards an agent tool call to the backend the grant
// named token admits for applicationID.
func (s *Service) CallAgentApplication(ctx context.Context, token, applicationID string, request api.Request) (api.Response, error) {
	if s.agentTools == nil {
		return api.Response{}, applications.ErrInvalidAgentGrant
	}
	return s.agentTools.call(ctx, token, applicationID, request)
}

// AgentTurnsForInstance returns the agent turns one installed backend may
// start, read, and forget. The process host binds it into that backend.
func (s *Service) AgentTurnsForInstance(id string) api.AgentTurns {
	return &instanceAgentTurns{turns: s.agentTurns, instanceID: id}
}

// Packages lists stored application packages and their installed copies.
func (s *Service) Packages(ctx context.Context) ([]PackageView, error) {
	return s.packages.list(ctx)
}

// RemovePackage deletes a stored package and returns any instances removed at
// the caller’s request.
func (s *Service) RemovePackage(ctx context.Context, req RemovePackageRequest) ([]PackageInstall, error) {
	return s.packages.remove(ctx, req)
}

// Marketplace lists the published applications, each with what this server
// has of it.
func (s *Service) Marketplace(ctx context.Context) ([]MarketplaceListing, error) {
	return s.marketplace.listings(ctx)
}

// ApplyMarketplace installs or updates the published release version of
// application id for caller, who must be an administrator. Every download
// input is selected server-side from the verified index.
func (s *Service) ApplyMarketplace(ctx context.Context, caller coreaccess.Caller, id, version string) (PackageView, error) {
	if err := requireAdmin(caller); err != nil {
		return PackageView{}, err
	}
	return s.marketplace.apply(ctx, id, version, caller.Email)
}

// UpgradeOutdated reconciles running copies with the catalog after startup.
// This brings container commands up to date after an offline package migration
// or an interrupted upgrade. Stopped copies catch up on start.
func (s *Service) UpgradeOutdated(ctx context.Context) []UpgradeOutcome {
	return s.upgrades.outdated(ctx, false)
}

// UpgradeGlobals updates dedicated containers. Running project containers
// receive their own checks from project reconciliation at server startup.
func (s *Service) UpgradeGlobals(ctx context.Context) []UpgradeOutcome {
	return s.upgrades.outdated(ctx, true)
}

// ProjectReady schedules application recovery under the server lifetime.
// Returning immediately lets the workspace serve other users while apps heal.
func (s *Service) ProjectReady(ctx context.Context, projectID string, replaced bool) {
	s.recovery.schedule(ctx, projectID, replaced)
}

// ProjectStopping drains work before the project removes or stops its container.
func (s *Service) ProjectStopping(projectID string) {
	s.recovery.stop(projectID)
}

// UpgradeProject explicitly upgrades outdated copies in one project. Online
// container transitions go through ProjectReady to check current copies too.
func (s *Service) UpgradeProject(ctx context.Context, projectID string) []UpgradeOutcome {
	return s.upgrades.project(ctx, projectID)
}

// RestoreProject reprovisions running applications after the project's root
// filesystem is replaced. Their instance records live outside the container;
// without this step the UI would claim they are running while their packages
// and systemd units no longer exist. Stopped copies stay stopped.
func (s *Service) RestoreProject(ctx context.Context, projectID string) error {
	return s.recovery.restores.project(ctx, projectID, true)
}

// UIAsset reads a browser extension asset from the current catalog. The
// transport handles authentication and caching.
func (s *Service) UIAsset(applicationID, assetPath string) ([]byte, bool) {
	return s.inventory.registry.UIAsset(applicationID, assetPath)
}

// VisibleUIExtensions returns the running extensions caller should load: the
// global ones and those of every project caller can see.
func (s *Service) VisibleUIExtensions(ctx context.Context, caller coreaccess.Caller) ([]UIExtension, error) {
	projectIDs, err := s.visibility.projectIDs(ctx, caller)
	if err != nil {
		return nil, err
	}
	return uiExtensions(ctx, s.inventory.registry, s.inventory.store, projectIDs, func(application Application, instance applications.Instance) bool {
		return s.backends.permissions.allowed(ctx, application, instance)
	})
}

// ProjectWebTarget returns the running web installation of applicationID in
// projectID.
func (s *Service) ProjectWebTarget(ctx context.Context, projectID, applicationID string) (WebTarget, bool, error) {
	return s.webTargets.project(ctx, projectID, applicationID)
}

// WebTarget returns the web routing identity of one running installation.
func (s *Service) WebTarget(ctx context.Context, instanceID string) (WebTarget, bool, error) {
	return s.webTargets.instance(ctx, instanceID)
}

// ProjectWebTargetBySubdomain resolves a label only inside the selected project.
// Ambiguous labels fail closed instead of choosing an arbitrary installation.
func (s *Service) ProjectWebTargetBySubdomain(ctx context.Context, projectID, label string) (WebTarget, bool, error) {
	return s.webTargets.bySubdomain(ctx, projectID, label)
}

// ProjectSocketTarget resolves a project installation that declares a socket
// and is running. Authorization belongs to the transport.
func (s *Service) ProjectSocketTarget(ctx context.Context, instanceID string) (SocketTarget, bool, error) {
	return s.webTargets.socket(ctx, instanceID)
}

// RequireWebAccess guards current application launch, direct HTTP and WebSocket
// admission. Instance identity comes from the store, never a forwarded header.
// The actor is the one carried by ctx.
func (s *Service) RequireWebAccess(ctx context.Context, instanceID string) error {
	return s.webAccess.require(ctx, instanceID)
}

// AuthorizeWeb is RequireWebAccess with its permission failures marked with
// the module's access errors, so the transport can answer them without
// knowing the permission package.
func (s *Service) AuthorizeWeb(ctx context.Context, instanceID string) error {
	return classifyAccessError(s.webAccess.require(ctx, instanceID))
}

// ProjectVisibilityAvailable reports whether the service can tell which
// projects a caller sees, which the web and socket routes need.
func (s *Service) ProjectVisibilityAvailable() bool {
	return s.visibility.available()
}

// WebProjects returns the projects whose web applications caller may open.
// It returns applications.ErrNotRegistered for a caller who is not a
// registered user and applications.ErrProjectAccessUnavailable when the
// projects cannot be read.
func (s *Service) WebProjects(ctx context.Context, caller coreaccess.Caller) ([]WebProject, error) {
	return s.visibility.webProjects(ctx, caller)
}

// VisibleProjects returns the projects caller can see, or
// applications.ErrProjectAccessUnavailable when they cannot be read.
func (s *Service) VisibleProjects(ctx context.Context, caller coreaccess.Caller) ([]WebProject, error) {
	return s.visibility.visible(ctx, caller)
}

// DeveloperMode reads or changes the server-wide upload policy for administrators.
func (s *Service) DeveloperMode(caller coreaccess.Caller, enabled *bool) (DeveloperStatus, error) {
	if err := requireAdmin(caller); err != nil {
		return DeveloperStatus{}, err
	}
	c, ok := s.packages.catalog.(*Catalog)
	if !ok {
		return DeveloperStatus{}, applications.ErrPackagesUnavailable
	}
	if enabled != nil {
		s.packages.writes.Lock()
		defer s.packages.writes.Unlock()
		if err := c.SetDeveloperMode(*enabled); err != nil {
			return DeveloperStatus{}, err
		}
	}
	return DeveloperStatus{Enabled: c.DeveloperMode(), Target: runtime.GOOS + "-" + runtime.GOARCH, Legacy: c.LegacySources()}, nil
}

// UploadPrivate checks the signed namespace even for a first upload. If the
// catalog cannot be verified we cannot safely claim an application ID.
func (s *Service) UploadPrivate(ctx context.Context, caller coreaccess.Caller, archive io.Reader, size int64) (PackageView, error) {
	if err := requireAdmin(caller); err != nil {
		return PackageView{}, err
	}
	c, ok := s.packages.catalog.(*Catalog)
	if !ok {
		return PackageView{}, applications.ErrPackagesUnavailable
	}
	if !c.DeveloperMode() {
		return PackageView{}, fmt.Errorf("%w: enable Developer Mode first", applications.ErrAccessDenied)
	}
	if s.marketplace.client == nil {
		return PackageView{}, applications.ErrMarketplaceUnavailable
	}
	entries, err := s.marketplace.client.Entries(ctx)
	if err != nil {
		return PackageView{}, fmt.Errorf("%w: cannot verify reserved application IDs: %v", applications.ErrMarketplaceUnavailable, err)
	}
	reserved := make(map[string]bool, len(entries))
	for id := range entries {
		reserved[id] = true
	}
	s.packages.writes.Lock()
	defer s.packages.writes.Unlock()
	return s.packages.store(ctx, applications.PackageUpload{Archive: archive, ContentLength: size, Filename: "private.zip", Actor: caller.Email, PrivateReserved: reserved})
}
