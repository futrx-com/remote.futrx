package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	"net/http"
	"os"
	"strings"
	"time"

	servicepermission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/backendhost"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/hostports"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/hosttools"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/marketplace"
	serviceapplications "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	emailsmtp "github.com/futrx-com/remote.futrx.com/internal/features/email/integration/smtp"
	serviceemail "github.com/futrx-com/remote.futrx.com/internal/features/email/service"
	harnessbuiltin "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/builtin"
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
	workspacefilesservice "github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
	workspacehubservice "github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
)

// ChatStore is the complete persistence capability required at composition;
// individual services receive only the narrower contracts they consume.
type ChatStore interface {
	chatservice.Repository
	chatservice.TranscriptEventSource
	chatservice.TranscriptEventWindowSource
	chatservice.TranscriptReader
}

type Dependencies struct {
	PlatformInstructions      string
	ReadWorkspaceInstructions func(string) (string, error)

	Chats ChatStore
	// Projects is the project service over its open files. The composition
	// root opens it before the permission service, which reads project
	// membership; New configures a sibling over the same files. Without it New
	// opens the files in DataDir with no container capabilities.
	Projects          *projectservice.Service
	Permissions       *servicepermission.Service
	Auth              *authservice.Service
	Users             *userservice.Service
	AuditRetention    int
	HarnessQuota      harnessquota.Repository
	AuthBaseURL       string
	HarnessContainers provisioning.ContainerDependencies
	// ContainerStates reports project containers' runtime state, so model
	// catalogs read while a container is down are not kept for long.
	ContainerStates harnesscapability.ContainerStates
	HarnessModules  *harnessmodule.Catalog
	HarnessAPIKeys  harnessauth.APIKeyStore
	HarnessAccounts harnessauth.AccountStore
	HarnessOptions  HarnessOptions

	// Installable-application capabilities. When AppRegistry is set the
	// Applications service is enabled over the files in DataDir.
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
	// updates; its terminal update events go to UpdateLifecycle. It keeps its
	// update runs and weekly version-report state under DataDir, and its
	// maintenance window gates new prompts and setup repairs. Server info
	// reports DataDir and WorkspaceRoot. The other features that keep files
	// open their stores under DataDir too.
	CurrentVersion  string
	InstallDir      string
	DataDir         string
	WorkspaceRoot   string
	UpdateLifecycle serverservice.UpdateLifecyclePublisher
}

// HarnessOptions mirrors application-wide harness policy without coupling the
// service layer to the config package.
type HarnessOptions struct {
	CapabilityTimeout          time.Duration
	CapabilityCacheTTL         time.Duration
	DegradedCapabilityCacheTTL time.Duration
	CredentialSyncTimeout      time.Duration
	// TransientCapabilityCacheTTL keeps catalogs read while a project's
	// container was not running, or by a probe that ran out of time, for
	// only a moment.
	TransientCapabilityCacheTTL time.Duration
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
	Chats               *chatservice.Service
	ChatAccess          *chatservice.AccessService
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

// CompiledHarnesses returns the catalog of the harness CLIs compiled into
// Remote for host. cmd/remote builds the server's own; tests of other
// features use this one, as they may not import the harness integrations.
func CompiledHarnesses(host coreconfig.Host) (*harnessmodule.Catalog, error) {
	return harnessbuiltin.NewCatalog(host)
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
	auditLog, err := serviceaudit.Open(deps.DataDir, serviceaudit.WithRetentionMonths(deps.AuditRetention))
	if err != nil {
		return Services{}, err
	}
	auditLog.StartJanitor(ctx, 24*time.Hour)

	workspace := workspacehubservice.NewHub()
	var runs *runservice.Hub
	// Push depends on nothing else, so it is built before the chat
	// repository that hands it every stored event. Its chat alerts are
	// switched on below, once the project and user services exist.
	presenceService := servicepush.NewPresence(time.Now)
	pushService, err := newPush(deps.DataDir, deps.AuthBaseURL)
	if err != nil {
		return Services{}, fmt.Errorf("init push: %w", err)
	}
	chats := notifyingChatRepository{
		Repository: deps.Chats,
		workspace:  workspace,
		running: func(id chat.ID) bool {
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
	openProjects := deps.Projects
	if openProjects == nil {
		openProjects, err = projectservice.Open(deps.DataDir, project.WorkspaceRoot, projectservice.ContainerDependencies{})
		if err != nil {
			return Services{}, err
		}
	}
	projectService := openProjects.With(
		projectservice.WithStoreWrapper(func(repo projectservice.Repository) projectservice.Repository {
			return notifyingProjectRepository{Repository: repo, workspace: workspace}
		}),
		projectservice.WithAuthorizer(permissionService),
		projectservice.WithAudit(auditLog),
		projectservice.WithBuildVersion(deps.CurrentVersion),
		projectservice.WithChatCleanup(projectChatCleanup{
			chats: chats,
			cancel: func(ctx context.Context, id chat.ID) error {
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
	runs.SetRunningSubscriber(func(id chat.ID, _ bool) {
		chats.publishChat(context.Background(), id)
	})

	chatService := chatservice.New(
		chats,
		chatProjectResolver{projects: projectService},
		runs,
		chatservice.WithAudit(auditLog),
		chatservice.WithTranscriptEventSource(deps.Chats),
		chatservice.WithTranscriptEventWindowSource(deps.Chats),
		chatservice.WithTranscriptReader(deps.Chats),
		chatservice.WithCopiedEventAppender(chats),
		chatservice.WithSessionPolicy(harnessRuntime),
		chatservice.WithProviderPolicy(harnessRuntime),
		chatservice.WithAuthorizer(permissionService),
		chatservice.WithAccountAccess(accountAccess),
		chatservice.WithHomeDir(os.Getenv("HOME")),
	)
	if source, ok := deps.Chats.(chatservice.TranscriptSearchSource); ok {
		chatservice.WithTranscriptSearchSource(source)(chatService)
	}
	if source, ok := deps.Chats.(chatservice.BranchForker); ok {
		chatservice.WithBranchForker(notifyingBranchForker{source: source, chats: chats})(chatService)
	}
	if source, ok := deps.Chats.(chatservice.BranchRewinder); ok {
		chatservice.WithBranchRewinder(notifyingBranchRewinder{source: source, chats: chats, runs: runs})(chatService)
	}
	chatAccessService := chatservice.NewAccessService(chatService, projectService)
	userService := newUsers(deps.Users, deps.Auth, auditLog, userRemovalCleanup{
		projects:        projectService,
		permissions:     permissionService,
		subscriptions:   pushService,
		credentials:     securityStateFunc(deps.Auth.DeleteAccountCredential),
		twoFactor:       securityStateFunc(deps.Auth.DeleteTwoFactorRecord),
		sessionRegistry: securityStateFunc(deps.Auth.DeleteSessionRecord),
	})
	// Chat alerts reach project members and registered users. The project
	// service is built on `chats`, which feeds push, and the user service on
	// the project service, so they are handed to push here rather than to
	// newPush.
	pushService.SetChatSources(servicepush.ChatSources{
		Chats:    deps.Chats,
		Projects: projectService,
		Members:  projectService,
		Users:    userService,
		Presence: presenceService,
	})
	// The server feature is built before the prompt service because its
	// maintenance window is the prompt start gate.
	serverService := serverservice.Open(
		serverservice.Config{
			Version:       deps.CurrentVersion,
			InstallDir:    deps.InstallDir,
			DataDir:       deps.DataDir,
			WorkspaceRoot: deps.WorkspaceRoot,
		},
		updatecli.New(),
		deps.UpdateLifecycle,
		hostinfo.New(os.DirFS("/")),
		versiontelemetry.New(server.TelemetryEndpoint, server.TelemetryTimeout),
		serverservice.WithAudit(auditLog),
	)
	promptOptions := []runservice.Option{
		runservice.WithAudit(auditLog),
		runservice.WithHarnessPolicy(harnessRuntime),
		runservice.WithProjectInstructions(deps.PlatformInstructions, deps.ReadWorkspaceInstructions),
		runservice.WithHomeDir(os.Getenv("HOME")),
	}
	if runtime, ok := deps.Chats.(chatservice.ConversationRuntime); ok {
		promptOptions = append(promptOptions, runservice.WithConversationRuntime(runtime))
	}
	promptOptions = append(promptOptions, runservice.WithStartGate(serverService))
	usageService, err := serviceusage.Open(deps.DataDir, projectService, chats)
	if err != nil {
		return Services{}, fmt.Errorf("init usage: %w", err)
	}
	promptOptions = append(promptOptions, runservice.WithUsageRecorder(usageService))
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

			TransientCacheTTL: deps.HarnessOptions.TransientCapabilityCacheTTL,
		},
		harnesscapability.WithModulePolicy(harnessRuntime),
		harnesscapability.WithContainerStates(deps.ContainerStates),
	)
	// Handoffs save the images they take out of history in the chat's
	// uploads folder, the way the workspace files feature saves uploads.
	handoffMedia, err := workspacefilesservice.Open(deps.DataDir, workspacefilesservice.Config{}, workspacefilesservice.Dependencies{Chats: chatService})
	if err != nil {
		return Services{}, fmt.Errorf("init handoff media: %w", err)
	}
	promptOptions = append(promptOptions, runservice.WithCompaction(runservice.NewCompaction(runservice.CompactionDependencies{Providers: harnessRuntime, Windows: harnessCapabilities, Projects: projectService, Accounts: accountAccess, Progress: runs, Media: handoffMedia})))
	promptService := runservice.New(
		chats,
		projectService,
		runs,
		harnessRuntime,
		promptOptions...,
	)
	userSettingsService, err := serviceusersettings.Open(deps.DataDir, harnessRuntime)
	if err != nil {
		return Services{}, fmt.Errorf("init user settings: %w", err)
	}
	skillCatalog := harnessskills.NewCatalog(harnessRuntime, skillfolders.Scanner{}, projectService, authService)

	shareService, err := projectshareservice.Open(deps.DataDir, projectService,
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
	if err != nil {
		return Services{}, err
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
	if deps.AppRegistry != nil {
		applicationOptions := []serviceapplications.Option{
			serviceapplications.WithBackendHost(deps.AppBackends),
			serviceapplications.WithInstallRuns(ctx),
			serviceapplications.WithPackageCatalog(deps.AppPackages),
			serviceapplications.WithLifecyclePublisher(deps.ApplicationLifecycle),
			serviceapplications.WithEventSource(ctx, deps.ApplicationEvents),
			serviceapplications.WithAgentRuntime(ctx, serviceapplications.AgentDependencies{Chats: chatService, Projects: projectService, Identities: authService, Prompts: promptService}),
			serviceapplications.WithAgentToolURL(deps.AuthBaseURL),
			serviceapplications.WithWorkspaceAccess(workspaceAccess),
			serviceapplications.WithAudit(auditLog),
			serviceapplications.WithMarketplace(marketplace.New(applications.MarketplaceReleasesURL)),
		}
		if authService != nil {
			applicationOptions = append(applicationOptions, serviceapplications.WithProjectVisibility(authService, projectService))
		}
		applicationsService, err = serviceapplications.Open(
			deps.DataDir,
			deps.AppRegistry,
			deps.AppInstaller,
			projectContainersAdapter{projects: projectService},
			deps.AppPorts,
			applicationOptions...,
		)
		if err != nil {
			return Services{}, err
		}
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
	emailService := serviceemail.Open(deps.DataDir, emailsmtp.New(email.SMTPDialTimeout))
	mailer := serviceemail.NewMailer(emailService, serviceemail.NewUserDirectory(userService))
	userService = userService.With(userservice.WithInvitations(authService, invitationDelivery(mailer, authService.BaseURL())))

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
// installed copies in dataDir, and the container side over runner.
func NewWorkspaceApplications(dataDir string, runner containerinstall.Runner) (*serviceapplications.Service, error) {
	catalog, err := serviceapplications.OpenCatalog(serviceapplications.EmbeddedCatalog(), dataDir)
	if err != nil {
		return nil, err
	}
	containers := NewApplicationContainers(runner, catalog, dataDir)
	return serviceapplications.Open(dataDir, catalog, containers.Installer, nil, containers.Ports)
}

// projectContainersAdapter lets the applications service resolve and ready a
// project's container without importing the project service's concrete types.
type projectContainersAdapter struct {
	projects *projectservice.Service
}

func (a projectContainersAdapter) ContainerName(ctx context.Context, projectID string) (string, error) {
	meta, err := a.projects.Get(ctx, project.ID(projectID))
	if err != nil {
		return "", err
	}
	return meta.Slug, nil
}

// EnsureRunning readies a container on behalf of an installed application
// that a caller has already been admitted to use, so it is trusted internal
// work rather than an explicit lifecycle action by that caller.
func (a projectContainersAdapter) EnsureRunning(ctx context.Context, projectID string) error {
	_, err := a.projects.Start(servicepermission.ContextWithSystemActor(ctx), project.ID(projectID))
	return err
}

// Running reports whether the project's container is up, so that upgrading
// application copies at startup never wakes an idle project.
func (a projectContainersAdapter) Running(ctx context.Context, projectID string) (bool, error) {
	meta, err := a.projects.Get(ctx, project.ID(projectID))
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

// newUsers configures the user directory main opened. It audits every change,
// asks auth who the local administrator is and whether Google sign-in is
// configured, and revokes a removed user's identity-keyed resources through
// cleanup first.
func newUsers(
	users *userservice.Service,
	auth *authservice.Service,
	auditLog serviceaudit.Recorder,
	cleanup userservice.RemovalCleanup,
) *userservice.Service {
	options := []userservice.Option{
		userservice.WithAudit(auditLog),
		userservice.WithSignIn(auth),
		userservice.WithRemovalCleanup(cleanup),
	}
	if users == nil {
		return userservice.New(nil, options...)
	}
	return users.With(options...)
}

// newPush builds the Web Push service over its store in dataDir. A deployment
// without a usable VAPID key simply has notifications switched off; it is not
// a reason to refuse to boot.
func newPush(dataDir, baseURL string) (*servicepush.Service, error) {
	return servicepush.Open(
		dataDir,
		func() (string, string, error) {
			key, err := pushwebpush.GenerateVAPIDKey()
			if err != nil {
				return "", "", err
			}
			return key.PrivateKeyBase64(), key.PublicKeyBase64(), nil
		},
		func(private, public string) (servicepush.Sender, error) {
			key, err := pushwebpush.ParseVAPIDKey(private, public)
			if err != nil {
				return nil, err
			}
			return pushwebpush.NewClient(key, baseURL, pushwebpush.NewSafeHTTPClient())
		},
	)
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

func (r chatProjectResolver) WorkspaceForProject(ctx context.Context, id chat.ProjectID) (string, error) {
	cwd, err := r.projects.WorkspaceForProject(ctx, project.ID(id))
	// The chat service has its own name for a project that is gone, so it can
	// tell that apart from a workspace it failed to read without importing the
	// project package.
	if errors.Is(err, project.ErrNotFound) {
		return "", chat.ErrProjectNotFound
	}
	return cwd, err
}

// Fixed, safe descriptions of a failed delivery. The raw transport error is
// never shown: it can carry server banners, addresses and internal paths.
const (
	deliveryErrorRejected    = "The SMTP server rejected the message"
	deliveryErrorUnreachable = "Could not reach the SMTP server"
	deliveryErrorGeneric     = "The email could not be sent"
)

// invitationDelivery connects the user's invitation flow to the configured mailer.
func invitationDelivery(mailer *serviceemail.Mailer, baseURL string) userservice.InvitationDelivery {
	return func(ctx context.Context, address, password string, reset bool) (userservice.Delivery, string) {
		if !mailer.Enabled(ctx) {
			return user.DeliveryNotConfigured, ""
		}
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		subject, intro := "You've been invited to Remote",
			"An administrator created a Remote account for you. Sign in with your email address and the temporary password below."
		if reset {
			subject, intro = "Your Remote password was reset",
				"An administrator reset your Remote password. Sign in with your email address and the temporary password below."
		}
		err := mailer.Mail().
			To(address).
			Required().
			Subject(subject).
			Heading(subject).
			Text(intro).
			KeyValues([2]string{"Sign-in URL", baseURL}, [2]string{"Email", address}).
			Code(password).
			Button("Sign in", baseURL).
			Note("You'll be asked to choose a new password the first time you sign in. If you didn't expect this, ignore this email.").Send(ctx)
		if err == nil {
			return user.DeliverySent, ""
		}
		if errors.Is(err, email.ErrNotConfigured) {
			return user.DeliveryNotConfigured, ""
		}
		return user.DeliveryFailed, classifyDeliveryError(err)
	}
}

// classifyDeliveryError maps a transport failure to one of three fixed
// descriptions. The transport wraps its cause as text, so the stage is read
// from the message; the message itself is never passed on.
func classifyDeliveryError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return deliveryErrorUnreachable
	}
	text := err.Error()
	for _, stage := range []string{"smtp: dial", "smtp: set deadline", "smtp: new client", "smtp: hello", "smtp: starttls", "i/o timeout", "deadline exceeded"} {
		if strings.Contains(text, stage) {
			return deliveryErrorUnreachable
		}
	}
	if errors.Is(err, email.ErrSendFailed) {
		for _, stage := range []string{"smtp: mail from", "smtp: rcpt to", "smtp: data", "smtp: write body", "smtp: close data"} {
			if strings.Contains(text, stage) {
				return deliveryErrorRejected
			}
		}
	}
	return deliveryErrorGeneric
}
