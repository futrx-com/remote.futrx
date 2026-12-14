package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	emailservice "github.com/futrx-com/remote.futrx.com/internal/features/email/service"
	harnessaccountaccess "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/accountaccess"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	harnesscapability "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/capability"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	harnessquota "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/quota"
	harnessskills "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/skills"
	previewaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
	pushservice "github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	serverservice "github.com/futrx-com/remote.futrx.com/internal/features/server/service"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	usersettingsservice "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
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

// ServiceDependencies are what NewServices builds the services from: the
// stores and services the command opened first, the container and harness
// capabilities, the application runtime, and the server's settings.
type ServiceDependencies struct {
	PlatformInstructions      string
	ReadWorkspaceInstructions func(string) (string, error)

	Chats ChatStore
	// Projects is the project service over its open files. The composition
	// root opens it before the permission service, which reads project
	// membership; New configures a sibling over the same files. Without it New
	// opens the files in DataDir with no container capabilities.
	Projects          *projectservice.Service
	Permissions       *coreaccess.Service
	Auth              *authservice.Service
	Users             *userservice.Service
	AuditRetention    int
	AuthBaseURL       string
	HarnessContainers harnessprovisioning.ContainerDependencies
	// ContainerStates reports project containers' runtime state, so model
	// catalogs read while a container is down are not kept for long.
	ContainerStates harnesscapability.ContainerStates
	HarnessModules  *harnessmodule.Catalog
	HarnessOptions  HarnessOptions

	// Installable-application capabilities. When AppRegistry is set the
	// Applications service is enabled over the files in DataDir.
	AppRegistry  applicationsservice.Registry
	AppInstaller applicationsservice.Installer
	AppPorts     applicationsservice.PortAllocator
	// AppBackends runs the application backends applications ship in their backend/ directory.
	// Leaving it nil keeps every other application capability working and
	// reports backend calls as unavailable.
	AppBackends applicationsservice.BackendHost
	// AppPackages is the writable half of the application catalog: the store
	// of packages an administrator uploaded. Nil leaves the catalog to whatever
	// the binary was built with.
	AppPackages applicationsservice.PackageCatalog
	// ApplicationPermissions receives the permissions installed applications
	// declare each time the catalog changes. Optional.
	ApplicationPermissions applicationsservice.ApplicationPermissionRegistry
	// ApplicationLifecycle receives successful application catalog and
	// installed-copy transitions. Subscribers are wired at the process root.
	ApplicationLifecycle applicationsservice.ApplicationLifecyclePublisher
	// ApplicationEvents is the process-wide validated event stream routed to
	// subscribed application backends.
	ApplicationEvents applicationsservice.EventSource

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
	// Home is the server user's home folder, where the agent CLIs keep their
	// sessions.
	Home string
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

// Services are every feature's service, built once by NewServices and shared
// by the HTTP handler, the background jobs, and the commands.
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
	Permissions         *coreaccess.Service
	UserSettings        *usersettingsservice.Service
	Skills              *harnessskills.Catalog
	PreviewAccess       *previewaccessservice.Service
	Applications        *applicationsservice.Service
	Push                *pushservice.Service
	Presence            *pushservice.Presence
	Usage               *usageservice.Service
	Email               *emailservice.Service
	// Mailer is the entry point every other service uses to send email. It
	// hides credentials, MIME and HTML email markup behind a builder; see
	// service/email.Mail.
	Mailer       *emailservice.Mailer
	HarnessQuota *harnessquota.Service
	Audit        *coreaudit.Service
	Server       *serverservice.Service
	// WorkspaceAccess guards the workspace tools and the IDE for transport
	// entry points: file routes, uploads, and preview ports.
	WorkspaceAccess *workspaceaccessservice.Service
}

// projectContainersAdapter lets the applications service resolve and ready a
// project's container without importing the project service's concrete types.
type projectContainersAdapter struct {
	projects *projectservice.Service
}

// chatProjectResolver gives the chat service a project's workspace folder.
type chatProjectResolver struct {
	projects *projectservice.Service
}

// NewServices builds every feature's service over deps and connects them:
// each service gets the narrow interfaces it needs from the others, through
// the adapters in this package. Background work it starts, such as the audit
// janitor and application upgrades, stops with ctx.
func NewServices(ctx context.Context, deps ServiceDependencies) (Services, error) {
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
	auditLog, err := coreaudit.Open(deps.DataDir, coreaudit.WithRetentionMonths(deps.AuditRetention))
	if err != nil {
		return Services{}, err
	}
	auditLog.StartJanitor(ctx, 24*time.Hour)

	workspace := workspacehubservice.NewHub()
	var runs *runservice.Hub
	// Push depends on nothing else, so it is built before the chat
	// repository that hands it every stored event. Its chat alerts are
	// switched on below, once the project and user services exist.
	presenceService := pushservice.NewPresence(time.Now)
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
	harnessCredentials := harnessauth.OpenCredentials(deps.DataDir)
	harnessRuntime, err := deps.HarnessModules.Build(harnessmodule.BuildDependencies{
		Projects:              harnessProjectResolver{projects: projectService},
		Containers:            deps.HarnessContainers,
		APIKeys:               harnessCredentials,
		Accounts:              harnessauth.NewAccountVault(harnessCredentials, permissionService).WithAudit(auditLog),
		AccountAuthorizer:     permissionService,
		CredentialSyncTimeout: deps.HarnessOptions.CredentialSyncTimeout,
		Launcher:              newHarnessLauncher(deps.HarnessOptions.Environ),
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
		chatservice.WithHomeDir(deps.Home),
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
		twoFactor:       securityStateFunc(deps.Auth.DeleteTwoFactorRecord),
		sessionRegistry: securityStateFunc(deps.Auth.DeleteSessionRecord),
	})
	// Chat alerts reach project members and registered users. The project
	// service is built on `chats`, which feeds push, and the user service on
	// the project service, so they are handed to push here rather than to
	// newPush.
	pushService.SetChatSources(pushservice.ChatSources{
		Chats:    deps.Chats,
		Projects: projectService,
		Members:  projectService,
		Users:    userService,
		Presence: presenceService,
	})
	// The server feature is built before the prompt service because its
	// maintenance window is the prompt start gate.
	serverService := newServerService(deps, auditLog)
	promptOptions := []runservice.Option{
		runservice.WithAudit(auditLog),
		runservice.WithHarnessPolicy(harnessRuntime),
		runservice.WithProjectInstructions(deps.PlatformInstructions, deps.ReadWorkspaceInstructions),
		runservice.WithHomeDir(deps.Home),
	}
	if runtime, ok := deps.Chats.(chatservice.ConversationRuntime); ok {
		promptOptions = append(promptOptions, runservice.WithConversationRuntime(runtime))
	}
	promptOptions = append(promptOptions, runservice.WithStartGate(serverService))
	usageService, err := usageservice.Open(deps.DataDir, projectService, chats)
	if err != nil {
		return Services{}, fmt.Errorf("init usage: %w", err)
	}
	promptOptions = append(promptOptions, runservice.WithUsageRecorder(usageService))
	harnessQuotaService, err := harnessquota.Open(ctx, deps.DataDir, harnessRuntime.PlanUsageReaders()...)
	if err != nil {
		return Services{}, fmt.Errorf("init agent quota: %w", err)
	}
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
	userSettingsService, err := usersettingsservice.Open(deps.DataDir, harnessRuntime)
	if err != nil {
		return Services{}, fmt.Errorf("init user settings: %w", err)
	}
	skillCatalog := newSkillCatalog(harnessRuntime, projectService, authService)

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
	var applicationsService *applicationsservice.Service
	if deps.AppRegistry != nil {
		applicationOptions := []applicationsservice.Option{
			applicationsservice.WithBackendHost(deps.AppBackends),
			applicationsservice.WithInstallRuns(ctx),
			applicationsservice.WithPackageCatalog(deps.AppPackages),
			applicationsservice.WithLifecyclePublisher(deps.ApplicationLifecycle),
			applicationsservice.WithEventSource(ctx, deps.ApplicationEvents),
			applicationsservice.WithAgentRuntime(ctx, applicationsservice.AgentDependencies{Chats: chatService, Projects: projectService, Identities: authService, Prompts: promptService}),
			applicationsservice.WithAgentToolURL(deps.AuthBaseURL),
			applicationsservice.WithWorkspaceAccess(workspaceAccess),
			applicationsservice.WithAudit(auditLog),
			applicationsservice.WithPermissionRegistry(deps.ApplicationPermissions),
			applicationsservice.WithAuthorizer(permissionService),
			applicationsMarketplace(),
		}
		if authService != nil {
			applicationOptions = append(applicationOptions, applicationsservice.WithProjectVisibility(authService, projectService))
		}
		applicationsService, err = applicationsservice.Open(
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
		if host, ok := deps.AppBackends.(applicationsservice.AgentRuntimeHost); ok {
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
	emailService := newEmailService(deps.DataDir)
	mailer := emailservice.NewMailer(emailService, emailservice.NewUserDirectory(userService))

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

// ContainerName returns the name of the project's container.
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
	_, err := a.projects.Start(coreaccess.ContextWithSystemActor(ctx), project.ID(projectID))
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

// ListProjectIDs returns the ID of every project.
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
	auditLog coreaudit.Recorder,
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

// AuthEnabled reports whether the server requires sign-in.
func (s Services) AuthEnabled() bool {
	return s.Auth != nil
}

// Reconcile updates every project's recorded status to match its container
// and applies the resource limits to every container that exists, as the
// server does at startup.
func (s Services) Reconcile(ctx context.Context) error {
	if s.Projects == nil {
		return nil
	}
	return s.Projects.Reconcile(ctx)
}

// WorkspaceForProject returns the workspace folder of project id, or
// chat.ErrProjectNotFound when the project is gone.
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
