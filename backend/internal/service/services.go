package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/config/constants"
	servicepermission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/backendhost"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/hostports"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/hosttools"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/marketplace"
	serviceapplications "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	applicationsstorage "github.com/futrx-com/remote.futrx.com/internal/features/applications/storage"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	emailsmtp "github.com/futrx-com/remote.futrx.com/internal/features/email/integration/smtp"
	serviceemail "github.com/futrx-com/remote.futrx.com/internal/features/email/service"
	harnessprocess "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/process"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/skillfolders"
	harnessaccountaccess "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/accountaccess"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	harnesscapability "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/capability"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	harnessquota "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/quota"
	harnessskills "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/skills"
	previewaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
	pushwebpush "github.com/futrx-com/remote.futrx.com/internal/features/push/integration/webpush"
	servicepush "github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	pushstorage "github.com/futrx-com/remote.futrx.com/internal/features/push/storage"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/integration/hostinfo"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/integration/updatecli"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/integration/versiontelemetry"
	serverservice "github.com/futrx-com/remote.futrx.com/internal/features/server/service"
	serviceusage "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	serviceusersettings "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	workspacehubservice "github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type AuthStore interface {
	authservice.Store
}

// ChatStore is the complete persistence capability required at composition;
// individual services receive only the narrower contracts they consume.
type ChatStore interface {
	servicechat.Repository
	servicechat.TranscriptEventSource
	servicechat.TranscriptEventWindowSource
	servicechat.TranscriptReader
}

type Dependencies struct {
	PlatformInstructions      string
	ReadWorkspaceInstructions func(string) (string, error)

	Chats             ChatStore
	Projects          projectservice.Repository
	ProjectSecrets    projectservice.SecretsRepository
	ProjectAccess     projectservice.AccessRepository
	ProjectShares     projectshareservice.Repository
	Permissions       *servicepermission.Service
	Auth              *authservice.Service
	Users             userservice.Repository
	UserSettings      serviceusersettings.Repository
	Audit             serviceaudit.Store
	AuditRetention    int
	TwoFactor         authservice.TwoFactorStore
	SessionRegistry   authservice.SessionRegistryStore
	Push              *pushstorage.Store
	Usage             serviceusage.Repository
	Email             serviceemail.ConfigurationStore
	HarnessQuota      harnessquota.Repository
	AuthBaseURL       string
	ProjectContainers projectservice.ContainerDependencies
	HarnessContainers provisioning.ContainerDependencies
	HarnessModules    *harnessmodule.Catalog
	HarnessAPIKeys    harnessauth.APIKeyStore
	HarnessAccounts   harnessauth.AccountStore
	HarnessOptions    HarnessOptions

	// Installable-application capabilities. When AppStore and
	// AppRegistry are set the Applications service is enabled.
	AppTurns     serviceapplications.AgentTurnRepository
	AppStore     serviceapplications.Store
	AppRegistry  serviceapplications.Registry
	AppInstaller serviceapplications.Installer
	AppPorts     serviceapplications.PortAllocator
	// AppBackends runs the application backends applications ship in their backend/ directory.
	// Leaving it nil keeps every other application capability working and
	// reports backend calls as unavailable.
	AppBackends serviceapplications.BackendHost
	// AppPackages is the writable half of the application catalog: the store
	// of packages an administrator uploaded. Nil leaves the catalog to whatever
	// the binary was built with.
	AppPackages serviceapplications.PackageCatalog
	// ApplicationLifecycle receives successful application catalog and
	// installed-copy transitions. Subscribers are wired at the process root.
	ApplicationLifecycle serviceapplications.ApplicationLifecyclePublisher
	// ApplicationEvents is the process-wide validated event stream routed to
	// subscribed application backends.
	ApplicationEvents serviceapplications.EventSource

	// The server feature needs the running version and the checkout it
	// updates; its terminal update events go to UpdateLifecycle. Its
	// maintenance window, read through SelfUpdate, gates new prompts and setup
	// repairs. Server info reports DataDir and WorkspaceRoot, and the weekly
	// version report keeps its state in VersionTelemetry.
	CurrentVersion   string
	InstallDir       string
	DataDir          string
	WorkspaceRoot    string
	SelfUpdate       serverservice.RunStore
	VersionTelemetry serverservice.TelemetryStore
	UpdateLifecycle  serverservice.UpdateLifecyclePublisher
}

// HarnessOptions mirrors application-wide harness policy without coupling the
// service layer to the config package.
type HarnessOptions struct {
	CapabilityTimeout          time.Duration
	CapabilityCacheTTL         time.Duration
	DegradedCapabilityCacheTTL time.Duration
	CredentialSyncTimeout      time.Duration
	// Environ is the server's environment, which login commands start from.
	Environ []string
}

// AuthOptions mirrors application-wide account security policy without
// coupling the service layer to the config package.
type AuthOptions struct {
	PendingLoginTTL     time.Duration
	EnrollmentTTL       time.Duration
	RecoveryCodeCount   int
	SessionHistoryLimit int
	SetupTokenTTL       time.Duration
}

type Services struct {
	AccountAccess       *harnessaccountaccess.Service
	SetupRepair         *runservice.Repairer
	Chats               *servicechat.Service
	ChatAccess          *servicechat.AccessService
	Projects            *projectservice.Service
	Shares              *projectshareservice.Service
	Prompt              *runservice.Service
	Harnesses           *harnessmodule.Runtime
	HarnessCapabilities *harnesscapability.Service
	Runs                *runservice.Hub
	Workspace           *workspacehubservice.Service
	Auth                *authservice.Service
	Users               *userservice.Service
	Permissions         *servicepermission.Service
	UserSettings        *serviceusersettings.Service
	Skills              *harnessskills.Catalog
	PreviewAccess       *previewaccessservice.Service
	Applications        *serviceapplications.Service
	Push                *servicepush.Service
	Presence            *servicepush.Presence
	Usage               *serviceusage.Service
	Email               *serviceemail.Service
	// Mailer is the entry point every other service uses to send email. It
	// hides credentials, MIME and HTML email markup behind a builder; see
	// service/email.Mail.
	Mailer       *serviceemail.Mailer
	HarnessQuota *harnessquota.Service
	Audit        *serviceaudit.Service
	Server       *serverservice.Service
	// WorkspaceAccess guards the workspace tools and the IDE for transport
	// entry points: file routes, uploads, and preview ports.
	WorkspaceAccess *workspaceaccessservice.Service
}

func New(ctx context.Context, deps Dependencies) (Services, error) {
	if err := deps.HarnessContainers.Validate(); err != nil {
		return Services{}, fmt.Errorf("agent container dependencies: %w", err)
	}
	if deps.HarnessModules == nil {
		return Services{}, errors.New("agent module catalog is required")
	}
	if deps.Auth == nil {
		return Services{}, errors.New("authentication service is required")
	}
	if err := deps.HarnessModules.ValidateAccessGate(); err != nil {
		return Services{}, fmt.Errorf("agent module catalog: %w", err)
	}
	if deps.Permissions == nil {
		return Services{}, errors.New("permission service is required")
	}

	// The audit recorder is built first so every other service can take it.
	// The configured retention already defaults to 12 months; a value below 1
	// is the documented way to keep every audit file.
	auditLog := serviceaudit.New(deps.Audit, serviceaudit.WithRetentionMonths(deps.AuditRetention))
	auditLog.StartJanitor(ctx, 24*time.Hour)

	workspace := workspacehubservice.NewHub()
	var runs *runservice.Hub
	// Push depends on nothing else, so it is built before the chat
	// repository that hands it every stored event. Its chat alerts are
	// switched on below, once the project and user services exist.
	presenceService := servicepush.NewPresence(time.Now)
	pushService := newPush(deps.Push, deps.AuthBaseURL)
	chats := notifyingChatRepository{
		Repository: deps.Chats,
		workspace:  workspace,
		running: func(id servicechat.ID) bool {
			return runs != nil && runs.IsRunning(id)
		},
		push: pushService,
	}
	// Authentication and authorization are built by the composition root and
	// injected, so this layer knows neither their stores nor their adapters.
	authService := deps.Auth
	authservice.WithAudit(auditLog)(authService)
	permissionService := deps.Permissions
	workspaceAccess := workspaceaccessservice.New(permissionService)
	projects := notifyingProjectRepository{Repository: deps.Projects, workspace: workspace}
	projectService := projectservice.New(
		projects,
		deps.ProjectContainers,
		deps.ProjectSecrets,
		deps.ProjectAccess,
		projectservice.WithAuthorizer(permissionService),
		projectservice.WithAudit(auditLog),
		projectservice.WithChatCleanup(projectChatCleanup{
			chats: chats,
			cancel: func(ctx context.Context, id servicechat.ID) error {
				if runs == nil {
					return errors.New("run controller is unavailable")
				}
				return runs.Cancel(ctx, id)
			},
		}),
	)
	harnessRuntime, err := deps.HarnessModules.Build(harnessmodule.BuildDependencies{
		Projects:              harnessProjectResolver{projects: projectService},
		Containers:            deps.HarnessContainers,
		APIKeys:               deps.HarnessAPIKeys,
		Accounts:              harnessauth.NewAccountVault(deps.HarnessAccounts, permissionService).WithAudit(auditLog),
		AccountAuthorizer:     permissionService,
		CredentialSyncTimeout: deps.HarnessOptions.CredentialSyncTimeout,
		Launcher: harnessprocess.New(func() []string {
			return deps.HarnessOptions.Environ
		}),
	})
	if err != nil {
		return Services{}, fmt.Errorf("build agent modules: %w", err)
	}
	accountAccess := harnessaccountaccess.New(permissionService, harnessRuntime.Bindings())
	runs = runservice.NewHub(chats)
	runs.SetRunningSubscriber(func(id servicechat.ID, _ bool) {
		chats.publishChat(context.Background(), id)
	})

	chatService := servicechat.New(
		chats,
		chatProjectResolver{projects: projectService},
		runs,
		servicechat.WithAudit(auditLog),
		servicechat.WithTranscriptEventSource(deps.Chats),
		servicechat.WithTranscriptEventWindowSource(deps.Chats),
		servicechat.WithTranscriptReader(deps.Chats),
		servicechat.WithCopiedEventAppender(chats),
		servicechat.WithSessionPolicy(harnessRuntime),
		servicechat.WithProviderPolicy(harnessRuntime),
		servicechat.WithAuthorizer(permissionService),
		servicechat.WithAccountAccess(accountAccess),
	)
	if source, ok := deps.Chats.(servicechat.TranscriptSearchSource); ok {
		servicechat.WithTranscriptSearchSource(source)(chatService)
	}
	if source, ok := deps.Chats.(servicechat.BranchForker); ok {
		servicechat.WithBranchForker(notifyingBranchForker{source: source, chats: chats})(chatService)
	}
	if source, ok := deps.Chats.(servicechat.BranchRewinder); ok {
		servicechat.WithBranchRewinder(notifyingBranchRewinder{source: source, chats: chats, runs: runs})(chatService)
	}
	chatAccessService := servicechat.NewAccessService(chatService, projectService)
	userService := newUsers(deps.Users, deps.Auth, auditLog, userRemovalCleanup{
		projects:        projectService,
		permissions:     permissionService,
		subscriptions:   pushService,
		twoFactor:       deps.TwoFactor,
		sessionRegistry: deps.SessionRegistry,
	})
	// Chat alerts reach project members and registered users. The project
	// service is built on `chats`, which feeds push, and the user service on
	// the project service, so they are handed to push here rather than to
	// newPush.
	pushService.SetChatSources(servicepush.ChatSources{
		Chats:    deps.Chats,
		Projects: deps.Projects,
		Members:  projectService,
		Users:    userService,
		Presence: presenceService,
	})
	// The server feature is built before the prompt service because its
	// maintenance window is the prompt start gate.
	serverService := serverservice.New(
		serverservice.Config{
			Version:       deps.CurrentVersion,
			InstallDir:    deps.InstallDir,
			DataDir:       deps.DataDir,
			WorkspaceRoot: deps.WorkspaceRoot,
		},
		deps.SelfUpdate,
		updatecli.New(),
		deps.UpdateLifecycle,
		hostinfo.New(os.DirFS("/")),
		deps.VersionTelemetry,
		versiontelemetry.New(server.TelemetryEndpoint, server.TelemetryTimeout),
		serverservice.WithAudit(auditLog),
	)
	var usageService *serviceusage.Service
	promptOptions := []runservice.Option{
		runservice.WithAudit(auditLog),
		runservice.WithHarnessPolicy(harnessRuntime),
		runservice.WithProjectInstructions(deps.PlatformInstructions, deps.ReadWorkspaceInstructions),
		runservice.WithHomeDir(os.Getenv("HOME")),
	}
	if runtime, ok := deps.Chats.(servicechat.ConversationRuntime); ok {
		promptOptions = append(promptOptions, runservice.WithConversationRuntime(runtime))
	}
	promptOptions = append(promptOptions, runservice.WithStartGate(serverService))
	if deps.Usage != nil {
		usageService = serviceusage.New(deps.Usage, projectService, chats)
		promptOptions = append(promptOptions, runservice.WithUsageRecorder(usageService))
	}
	// The quota service is built even without a store: readings still show for
	// the life of the process, they just do not survive a restart.
	harnessQuotaService := harnessquota.New(ctx, deps.HarnessQuota, harnessRuntime.PlanUsageReaders()...)
	promptOptions = append(promptOptions, runservice.WithQuotaRecorder(harnessQuotaService))
	promptOptions = append(promptOptions, runservice.WithAccountAccess(accountAccess))
	harnessCapabilities := harnesscapability.New(
		harnessRuntime,
		projectService,
		authService,
		harnesscapability.Settings{
			CapabilityTimeout:          deps.HarnessOptions.CapabilityTimeout,
			CapabilityCacheTTL:         deps.HarnessOptions.CapabilityCacheTTL,
			DegradedCapabilityCacheTTL: deps.HarnessOptions.DegradedCapabilityCacheTTL,
		},
		harnesscapability.WithModulePolicy(harnessRuntime),
	)
	promptOptions = append(promptOptions, runservice.WithCompaction(runservice.NewCompaction(runservice.CompactionDependencies{Providers: harnessRuntime, Windows: harnessCapabilities, Projects: projectService, Accounts: accountAccess, Progress: runs})))
	promptService := runservice.New(
		chats,
		projectService,
		runs,
		harnessRuntime,
		promptOptions...,
	)
	userSettingsService := serviceusersettings.New(deps.UserSettings, harnessRuntime)
	skillCatalog := harnessskills.NewCatalog(harnessRuntime, skillfolders.Scanner{}, projectService, authService)

	var shareService *projectshareservice.Service
	if deps.ProjectShares != nil {
		shareService = projectshareservice.New(deps.ProjectShares, projectService,
			projectshareservice.WithProtectedPort(func(port int) bool {
				if deps.AppRegistry == nil {
					return false
				}
				for _, application := range deps.AppRegistry.List() {
					if (application.Web != nil && application.Web.Port == port) ||
						(application.Socket != nil && application.Socket.Port == port) {
						return true
					}
				}
				return false
			}),
		)
	}
	var previewAccess *previewaccessservice.Service
	if authService != nil {
		previewOptions := []previewaccessservice.Option{previewaccessservice.WithWorkspaceAccess(workspaceAccess)}
		if shareService != nil {
			previewOptions = append(previewOptions, previewaccessservice.WithShares(shareService))
		}
		previewAccess = previewaccessservice.New(authService, projectService, previewOptions...)
	}
	var applicationsService *serviceapplications.Service
	if deps.AppStore != nil && deps.AppRegistry != nil {
		applicationOptions := []serviceapplications.Option{
			serviceapplications.WithBackendHost(deps.AppBackends),
			serviceapplications.WithInstallRuns(ctx),
			serviceapplications.WithPackageCatalog(deps.AppPackages),
			serviceapplications.WithLifecyclePublisher(deps.ApplicationLifecycle),
			serviceapplications.WithEventSource(ctx, deps.ApplicationEvents),
			serviceapplications.WithAgentRuntime(ctx, serviceapplications.AgentDependencies{Chats: chatService, Projects: projectService, Identities: authService, Prompts: promptService, Turns: deps.AppTurns}),
			serviceapplications.WithAgentToolURL(deps.AuthBaseURL),
			serviceapplications.WithWorkspaceAccess(workspaceAccess),
			serviceapplications.WithAudit(auditLog),
			serviceapplications.WithMarketplace(marketplace.New(applications.MarketplaceReleasesURL)),
		}
		if authService != nil {
			applicationOptions = append(applicationOptions, serviceapplications.WithProjectVisibility(authService, projectService))
		}
		applicationsService = serviceapplications.New(
			deps.AppRegistry,
			deps.AppStore,
			deps.AppInstaller,
			projectContainersAdapter{projects: projectService},
			deps.AppPorts,
			applicationOptions...,
		)
		projectService.SetContainerRestorer(applicationsService.RestoreProject)
		projectService.SetContainerUpgrader(func(ctx context.Context, projectID string) {
			applicationsService.UpgradeProject(ctx, projectID)
		})
	}

	if applicationsService != nil {
		if host, ok := deps.AppBackends.(serviceapplications.AgentRuntimeHost); ok {
			host.SetAgentTurns(applicationsService)
		}
		promptService.SetApplicationToolIssuer(applicationsService)
		promptService.SetBrowserViewerResolver(applicationsService)
		applicationsService.StartBackground(ctx)
		// A Remote release may carry new container programs for copies that
		// are already running; bring them current instead of waiting for a
		// restart that may never come.
		go applicationsService.UpgradeOutdated(ctx)
	}

	// The admin settings handler takes the Service (it manages the
	// configuration); every feature that merely wants to send mail takes the
	// Mailer facade. smtp.Client satisfies emailoutbound.Sender directly, so
	// composition needs no adapter between the two.
	emailService := serviceemail.New(deps.Email, emailsmtp.New(constants.SMTPDialTimeout))
	mailer := serviceemail.NewMailer(emailService, serviceemail.NewUserDirectory(userService))

	return Services{
		AccountAccess:       accountAccess,
		SetupRepair:         runservice.NewRepairer(projectService, chats, authService, promptService, serverService),
		Chats:               chatService,
		ChatAccess:          chatAccessService,
		Projects:            projectService,
		Shares:              shareService,
		Prompt:              promptService,
		Harnesses:           harnessRuntime,
		HarnessCapabilities: harnessCapabilities,
		Runs:                runs,
		Workspace:           workspacehubservice.New(workspace, chatService, projectService),
		Auth:                authService,
		Users:               userService,
		Permissions:         permissionService,
		UserSettings:        userSettingsService,
		Skills:              skillCatalog,
		PreviewAccess:       previewAccess,
		Applications:        applicationsService,
		Push:                pushService,
		Presence:            presenceService,
		Usage:               usageService,
		Email:               emailService,
		Mailer:              mailer,
		HarnessQuota:        harnessQuotaService,
		Audit:               auditLog,
		Server:              serverService,
		WorkspaceAccess:     workspaceAccess,
	}, nil
}

// NewApplicationBackends builds the process host that compiles application
// backends from catalog and runs them as child processes, keeping binaries and
// per-instance data under root. goTool overrides where the Go toolchain is
// found; events receives the events backends publish, and nil refuses
// backends that declare publishers. The toolchain inherits this process's
// environment. The server's composition root and the application test
// helpers build their host through it.
func NewApplicationBackends(root string, catalog backendhost.Catalog, goTool string, events backendhost.EventSink) *backendhost.Host {
	return backendhost.New(root, catalog, backendhost.Options{GoTool: goTool, Environ: os.Environ, Events: events})
}

// NewApplicationCatalog loads the installable-application catalog: base, the
// catalog compiled into the binary, plus the packages administrators added,
// which live in the server's state directory rather than in the binary so an
// update, which replaces the program and its built-in catalog, never touches
// them or the copies installed from them.
func NewApplicationCatalog(base fs.FS, dataDir string) (*serviceapplications.Catalog, error) {
	packages, err := applicationsstorage.NewPackageStore(filepath.Join(dataDir, applications.PackageStoreDir))
	if err != nil {
		return nil, fmt.Errorf("open application packages: %w", err)
	}
	return serviceapplications.NewCatalog(base, packages)
}

// ApplicationContainers is the container side of the applications feature:
// the installer that realizes installed copies in LXD containers and the host
// port allocator for their proxy devices.
type ApplicationContainers struct {
	Installer *containerinstall.Installer
	Ports     *hostports.Allocator
}

// NewApplicationContainers builds the installer over runner, reading scripts
// and skills from catalog, with the host tools an application declares
// installed beneath dataDir rather than into the host's own package set, and
// the host port allocator.
func NewApplicationContainers(runner containerinstall.Runner, catalog *serviceapplications.Catalog, dataDir string) ApplicationContainers {
	hostTools := hosttools.New(dataDir, hosttools.NewDownloader(http.DefaultClient, applications.HostToolDownloadIdleTimeout))
	return ApplicationContainers{
		Installer: containerinstall.New(runner, catalog, hostTools),
		Ports:     hostports.New(),
	}
}

// NewWorkspaceApplications builds the applications service that
// cmd/upgrade-workspaces restores project applications with after it replaced
// their containers: the server's catalog, including its stored packages, the
// installed copies in store, and the container side over runner.
func NewWorkspaceApplications(dataDir string, runner containerinstall.Runner, store serviceapplications.Store) (*serviceapplications.Service, error) {
	catalog, err := NewApplicationCatalog(serviceapplications.EmbeddedCatalog(), dataDir)
	if err != nil {
		return nil, err
	}
	containers := NewApplicationContainers(runner, catalog, dataDir)
	return serviceapplications.New(catalog, store, containers.Installer, nil, containers.Ports), nil
}

// projectContainersAdapter lets the applications service resolve and ready a
// project's container without importing the project service's concrete types.
type projectContainersAdapter struct {
	projects *projectservice.Service
}

func (a projectContainersAdapter) ContainerName(ctx context.Context, projectID string) (string, error) {
	meta, err := a.projects.Get(ctx, projectservice.ID(projectID))
	if err != nil {
		return "", err
	}
	return meta.Slug, nil
}

// EnsureRunning readies a container on behalf of an installed application
// that a caller has already been admitted to use, so it is trusted internal
// work rather than an explicit lifecycle action by that caller.
func (a projectContainersAdapter) EnsureRunning(ctx context.Context, projectID string) error {
	_, err := a.projects.Start(servicepermission.ContextWithSystemActor(ctx), projectservice.ID(projectID))
	return err
}

// Running reports whether the project's container is up, so that upgrading
// application copies at startup never wakes an idle project.
func (a projectContainersAdapter) Running(ctx context.Context, projectID string) (bool, error) {
	meta, err := a.projects.Get(ctx, projectservice.ID(projectID))
	if err != nil {
		return false, err
	}
	return meta.Status == project.StatusRunning, nil
}

func (a projectContainersAdapter) ListProjectIDs(ctx context.Context) ([]string, error) {
	projects, err := a.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(projects))
	for _, project := range projects {
		ids = append(ids, string(project.ID))
	}
	return ids, nil
}

// newUsers builds the user directory over its store. It audits every change,
// asks auth who the local administrator is and whether Google sign-in is
// configured, and revokes a removed user's identity-keyed resources through
// cleanup first.
func newUsers(
	store userservice.Repository,
	auth *authservice.Service,
	auditLog serviceaudit.Recorder,
	cleanup userservice.RemovalCleanup,
) *userservice.Service {
	return userservice.New(
		store,
		userservice.WithAudit(auditLog),
		userservice.WithSignIn(auth),
		userservice.WithRemovalCleanup(cleanup),
	)
}

// newPush builds the Web Push service. A deployment without a usable VAPID key
// simply has notifications switched off; it is not a reason to refuse to boot.
func newPush(store *pushstorage.Store, baseURL string) *servicepush.Service {
	if store == nil {
		return servicepush.New(nil, nil)
	}
	private, public, err := store.VAPIDKeys(func() (string, string, error) {
		key, err := pushwebpush.GenerateVAPIDKey()
		if err != nil {
			return "", "", err
		}
		return key.PrivateKeyBase64(), key.PublicKeyBase64(), nil
	})
	if err != nil {
		log.Printf("push: notifications disabled: %v", err)
		return servicepush.New(store, nil)
	}
	key, err := pushwebpush.ParseVAPIDKey(private, public)
	if err != nil {
		log.Printf("push: notifications disabled: %v", err)
		return servicepush.New(store, nil)
	}
	client, err := pushwebpush.NewClient(key, baseURL, pushwebpush.NewSafeHTTPClient())
	if err != nil {
		log.Printf("push: notifications disabled: %v", err)
		return servicepush.New(store, nil)
	}
	return servicepush.New(store, client)
}

func (s Services) AuthEnabled() bool {
	return s.Auth != nil
}

func (s Services) Reconcile(ctx context.Context) error {
	if s.Projects == nil {
		return nil
	}
	return s.Projects.Reconcile(ctx)
}

type chatProjectResolver struct {
	projects *projectservice.Service
}

func (r chatProjectResolver) WorkspaceForProject(ctx context.Context, id servicechat.ProjectID) (string, error) {
	cwd, err := r.projects.WorkspaceForProject(ctx, projectservice.ID(id))
	// The chat service has its own name for a project that is gone, so it can
	// tell that apart from a workspace it failed to read without importing the
	// project package.
	if errors.Is(err, project.ErrNotFound) {
		return "", servicechat.ErrProjectNotFound
	}
	return cwd, err
}
