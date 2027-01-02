package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	authservice "github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	emailservice "github.com/futrx-com/remote.futrx.com/internal/modules/email/service"
	harnessaccountaccess "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	harnesscapability "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/capability"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	harnessoptions "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/options"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
	harnessquota "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
	harnessskills "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/skills"
	previewaccessservice "github.com/futrx-com/remote.futrx.com/internal/modules/previewaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/modules/projectshare/service"
	pushservice "github.com/futrx-com/remote.futrx.com/internal/modules/push/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	serverservice "github.com/futrx-com/remote.futrx.com/internal/modules/server/service"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/modules/usage/service"
	userservice "github.com/futrx-com/remote.futrx.com/internal/modules/user/service"
	usersettingsservice "github.com/futrx-com/remote.futrx.com/internal/modules/usersettings/service"
	vaultservice "github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/modules/workspaceaccess/service"
	workspacefilesservice "github.com/futrx-com/remote.futrx.com/internal/modules/workspacefiles/service"
	workspacehubservice "github.com/futrx-com/remote.futrx.com/internal/modules/workspacehub/service"
)

// chatStore is the complete persistence capability required at composition;
// individual services receive only the narrower contracts they consume.
type chatStore interface {
	chatservice.Repository
	chatservice.TranscriptEventSource
	chatservice.TranscriptEventWindowSource
	chatservice.TranscriptReader
}

// serviceDependencies are what newServices builds the services from: the
// stores and services the command opened first, the container and harness
// capabilities, the application runtime, and the server's settings.
type serviceDependencies struct {
	PlatformInstructions      string
	ReadWorkspaceInstructions func(string) (string, error)

	Chats    chatStore
	AppChats *chatservice.AppDatabases
	// Projects is the project service over its open files. The composition
	// root opens it before the permission service, which reads project
	// membership. newServices creates a sibling over the same files. If nil, it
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
	HarnessOptions  harnessOptions

	// Installable-application capabilities. When AppRegistry is set the
	// Applications service is enabled over the files in DataDir.
	AppRegistry  applicationsservice.Registry
	AppInstaller applicationsservice.Installer
	AppPorts     applicationsservice.PortAllocator
	// AppBackends runs verified bin/host executables. Without a host, backend
	// calls are unavailable.
	AppBackends applicationsservice.BackendHost
	// AppPackages manages the releases stored on this server. Leave it nil to
	// disable package management.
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

	// The server module needs the running version and the checkout it
	// updates; its terminal update events go to UpdateLifecycle. It keeps its
	// update runs and weekly version-report state under DataDir, and its
	// maintenance window gates new prompts and setup repairs. Server info
	// reports DataDir and WorkspaceRoot. The other modules that keep files
	// open their stores under DataDir too.
	CurrentVersion string
	InstallDir     string
	DataDir        string
	// VaultKeyFile holds the key protected secrets are encrypted with.
	VaultKeyFile    string
	WorkspaceRoot   string
	UpdateLifecycle serverservice.UpdateLifecyclePublisher
	// Home is the server user's home folder, where the agent CLIs keep their
	// sessions.
	Home string
}

// harnessOptions mirrors application-wide harness policy without coupling the
// service layer to the config package.
type harnessOptions struct {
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

// authOptions mirrors application-wide account security policy without
// coupling the service layer to the config package.
type authOptions struct {
	PendingLoginTTL     time.Duration
	EnrollmentTTL       time.Duration
	RecoveryCodeCount   int
	SessionHistoryLimit int
	SetupTokenTTL       time.Duration
}

// serverServices are every module's service, built once by newServices and shared
// by the HTTP handler, the background jobs, and the commands.
type serverServices struct {
	AccountAccess       *harnessaccountaccess.Service
	SetupRepair         *runservice.Repairer
	Chats               *chatservice.Service
	ChatAccess          *chatservice.AccessService
	FutrxChats          *runservice.PrivateChats
	Projects            *projectservice.Service
	Shares              *projectshareservice.Service
	Prompt              *runservice.Service
	Harnesses           *harnessmodule.Runtime
	GlobalOptions       *harnessoptions.Global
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
	// Vault keeps the secrets agents can use but not read.
	Vault *vaultservice.Service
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

// applicationCleanupAdapter connects project deletion to the application
// service, which is constructed after the project service.
type applicationCleanupAdapter struct {
	applications **applicationsservice.Service
}

// DeleteProjectApplications removes a project's application records when the
// application service is enabled.
func (adapter applicationCleanupAdapter) DeleteProjectApplications(ctx context.Context, id project.ID) error {
	if adapter.applications == nil || *adapter.applications == nil {
		return nil
	}
	return applicationsservice.NewProjectCleanup(*adapter.applications).DeleteProjectApplications(ctx, id)
}

// newServices builds every module's service over deps and connects them:
// each service gets the narrow interfaces it needs from the others, through
// the adapters in this package. Background work it starts, such as the audit
// janitor and application upgrades, stops with ctx.
func newServices(ctx context.Context, deps serviceDependencies) (serverServices, error) {
	if err := deps.HarnessContainers.Validate(); err != nil {
		return serverServices{}, fmt.Errorf("agent container dependencies: %w", err)
	}
	if deps.HarnessModules == nil {
		return serverServices{}, errors.New("agent module catalog is required")
	}
	if deps.Auth == nil {
		return serverServices{}, errors.New("authentication service is required")
	}
	if err := deps.HarnessModules.ValidateAccessGate(); err != nil {
		return serverServices{}, fmt.Errorf("agent module catalog: %w", err)
	}
	if deps.Permissions == nil {
		return serverServices{}, errors.New("permission service is required")
	}

	if deps.AppChats == nil || deps.AppChats.Installed == nil || deps.AppChats.Futrx == nil {
		return serverServices{}, errors.New("private app stores are required")
	}
	installedHub := runservice.NewHub(deps.AppChats.Installed)
	futrxHub := runservice.NewHub(deps.AppChats.Futrx)

	// The audit recorder is built first so every other service can take it.
	// The configured retention already defaults to 12 months; a value below 1
	// is the documented way to keep every audit file.
	auditLog, err := coreaudit.Open(deps.DataDir, coreaudit.WithRetentionMonths(deps.AuditRetention))
	if err != nil {
		return serverServices{}, err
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
		return serverServices{}, fmt.Errorf("init push: %w", err)
	}
	chats := notifyingChatRepository{
		Repository: deps.Chats,
		workspace:  workspace,
		running: func(id chat.ID) bool {
			return runs != nil && runs.IsRunning(id)
		},
		push: pushService,
	}
	pushService.SetLiveDelivery(func(email string, n pushservice.Notification) bool {
		return workspace.PublishNotification(email, workspacehubservice.Notification{
			ChatID: n.ChatID, Title: n.Title, Body: n.Body,
		})
	})
	// Authentication and authorization are built by the composition root and
	// injected, so this layer knows neither their stores nor their adapters.
	authService := deps.Auth
	authservice.WithAudit(auditLog)(authService)
	permissionService := deps.Permissions
	workspaceAccess := workspaceaccessservice.New(permissionService)
	var applicationsService *applicationsservice.Service
	openProjects := deps.Projects
	if openProjects == nil {
		openProjects, err = projectservice.Open(deps.DataDir, project.WorkspaceRoot, projectservice.ContainerDependencies{})
		if err != nil {
			return serverServices{}, err
		}
	}
	projectService := openProjects.With(
		projectservice.WithLifecycleContext(ctx),
		projectservice.WithStoreWrapper(func(repo projectservice.Repository) projectservice.Repository {
			return notifyingProjectRepository{Repository: repo, workspace: workspace}
		}),
		projectservice.WithAuthorizer(permissionService),
		projectservice.WithAudit(auditLog),
		projectservice.WithBuildVersion(deps.CurrentVersion),
		projectservice.WithChatCleanup(projectservice.ChatStores{
			{Chats: deps.AppChats.Installed, Cancel: installedHub.Cancel},
			{Chats: deps.AppChats.Futrx, Cancel: futrxHub.Cancel},
			{
				Chats: chats,
				Cancel: func(ctx context.Context, id chat.ID) error {
					if runs == nil {
						return errors.New("run controller is unavailable")
					}
					return runs.Cancel(ctx, id)
				}},
		}),
		projectservice.WithApplicationCleanup(applicationCleanupAdapter{applications: &applicationsService}),
	)
	harnessCredentials, err := harnessauth.OpenOwnership(deps.DataDir, permissionService, deps.Users, auditLog)
	if err != nil {
		return serverServices{}, fmt.Errorf("open harness assignments: %w", err)
	}
	globalOptions := harnessoptions.OpenGlobal(deps.DataDir, deps.HarnessModules, permissionService)
	harnessRuntime, err := deps.HarnessModules.Build(harnessmodule.BuildDependencies{
		GlobalOptions:         globalOptions.LaunchValues,
		Projects:              harnessProjectResolver{projects: projectService},
		Containers:            deps.HarnessContainers,
		APIKeys:               harnessCredentials,
		Accounts:              harnessauth.NewAccountVault(harnessCredentials, harnessCredentials).WithAudit(auditLog),
		AccountAuthorizer:     harnessCredentials,
		CredentialSyncTimeout: deps.HarnessOptions.CredentialSyncTimeout,
		Launcher:              newHarnessLauncher(deps.HarnessOptions.Environ),
	})
	if err != nil {
		return serverServices{}, fmt.Errorf("build agent modules: %w", err)
	}
	accountAccess := harnessaccountaccess.New(harnessCredentials, harnessRuntime.Bindings())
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
	userService := newUsers(deps.Users, deps.Auth, auditLog, userservice.AccountCleanup{
		Accounts:        harnessCredentials,
		Projects:        projectService,
		Permissions:     permissionService,
		Subscriptions:   pushService,
		DeleteTwoFactor: deps.Auth.DeleteTwoFactorRecord,
		DeleteSession:   deps.Auth.DeleteSessionRecord,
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
	// The server module is built before the prompt service because its
	// maintenance window is the prompt start gate.
	serverService := newServerService(deps, auditLog)
	promptOptions := []runservice.Option{
		runservice.WithAudit(auditLog),
		runservice.WithHarnessPolicy(harnessRuntime),
		runservice.WithProjectInstructions(deps.PlatformInstructions, deps.ReadWorkspaceInstructions),
		runservice.WithSecretGuide(projectService.SecretGuide),
		runservice.WithHomeDir(deps.Home),
	}
	if runtime, ok := deps.Chats.(chatservice.ConversationRuntime); ok {
		promptOptions = append(promptOptions, runservice.WithConversationRuntime(runtime))
	}
	promptOptions = append(promptOptions, runservice.WithStartGate(serverService))
	usageService, err := usageservice.Open(deps.DataDir, projectService, chats)
	if err != nil {
		return serverServices{}, fmt.Errorf("init usage: %w", err)
	}
	promptOptions = append(promptOptions, runservice.WithUsageRecorder(usageService))
	harnessQuotaService, err := harnessquota.Open(ctx, deps.DataDir, harnessRuntime.PlanUsageReaders()...)
	if err != nil {
		return serverServices{}, fmt.Errorf("init agent quota: %w", err)
	}
	harnessQuotaService.WithAudit(auditLog)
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
		harnesscapability.WithAccountScope(harnessCredentials.CacheScope),
		harnesscapability.WithContainerStates(deps.ContainerStates),
	)
	// Handoffs save the images they take out of history in the chat's
	// uploads folder, the way the workspace files module saves uploads.
	handoffMedia, err := workspacefilesservice.Open(deps.DataDir, workspacefilesservice.Config{}, workspacefilesservice.Dependencies{Chats: chatService})
	if err != nil {
		return serverServices{}, fmt.Errorf("init handoff media: %w", err)
	}
	promptOptions = append(promptOptions, runservice.WithCLICatalog(harnessCapabilities, accountAccess))
	promptOptions = append(promptOptions, runservice.WithCompaction(runservice.NewCompaction(runservice.CompactionDependencies{Providers: harnessRuntime, Windows: harnessCapabilities, Projects: projectService, Accounts: accountAccess, Progress: runs, Media: handoffMedia})))
	promptService := runservice.New(
		chats,
		projectService,
		runs,
		harnessRuntime,
		promptOptions...,
	)
	vaultService, err := newVault(deps, projectService, permissionService, auditLog)
	if err != nil {
		return serverServices{}, err
	}
	projectService.SetProtectedSecrets(vaultService)
	// The private channels share the engine, account checks and project
	// admission. Only the public store has a notifying repository or a
	// workspace subscriber. Use the channel's own store for native sessions.
	private := func(db chatservice.Database, hub *runservice.Hub) (*runservice.PrivateChats, *runservice.Service, error) {
		service := chatservice.New(db, chatProjectResolver{projects: projectService}, hub,
			chatservice.WithSessionPolicy(harnessRuntime), chatservice.WithProviderPolicy(harnessRuntime),
			chatservice.WithAuthorizer(permissionService), chatservice.WithAccountAccess(accountAccess),
			chatservice.WithHomeDir(deps.Home))
		media, err := workspacefilesservice.Open(deps.DataDir, workspacefilesservice.Config{}, workspacefilesservice.Dependencies{Chats: service})
		if err != nil {
			return nil, nil, err
		}
		compaction := runservice.NewCompaction(runservice.CompactionDependencies{
			Providers: harnessRuntime, Windows: harnessCapabilities, Projects: projectService,
			Accounts: accountAccess, Progress: hub, Media: media,
		})
		telemetry := appRunTelemetry{audit: auditLog, usage: usageService}
		engine := runservice.New(db, projectService, hub, harnessRuntime,
			runservice.WithSharedAdmissions(promptService), runservice.WithStartGate(serverService),
			runservice.WithHarnessPolicy(harnessRuntime), runservice.WithCLICatalog(harnessCapabilities, accountAccess),
			runservice.WithAccountAccess(accountAccess), runservice.WithQuotaRecorder(harnessQuotaService),
			runservice.WithProjectInstructions(deps.PlatformInstructions, deps.ReadWorkspaceInstructions),
			runservice.WithSecretGuide(projectService.SecretGuide),
			runservice.WithHomeDir(deps.Home), runservice.WithCompaction(compaction),
			runservice.WithAudit(telemetry), runservice.WithUsageRecorder(telemetry))
		return runservice.NewPrivateChats(service, engine), engine, nil
	}
	installedChats, installedRuns, err := private(deps.AppChats.Installed, installedHub)
	if err != nil {
		return serverServices{}, fmt.Errorf("installed app conversations: %w", err)
	}
	futrxChats, _, err := private(deps.AppChats.Futrx, futrxHub)
	if err != nil {
		return serverServices{}, fmt.Errorf("Futrx app conversations: %w", err)
	}
	userSettingsService, err := usersettingsservice.Open(deps.DataDir, harnessRuntime, usersettingsservice.WithProjects(projectService))
	if err != nil {
		return serverServices{}, fmt.Errorf("init user settings: %w", err)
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
			return applicationsService != nil && applicationsService.UsesFutrxAppPort(ctx, port)
		}),
	)
	if err != nil {
		return serverServices{}, err
	}
	var previewAccess *previewaccessservice.Service
	if authService != nil {
		previewOptions := []previewaccessservice.Option{previewaccessservice.WithWorkspaceAccess(workspaceAccess)}
		if shareService != nil {
			previewOptions = append(previewOptions, previewaccessservice.WithShares(shareService))
		}
		if deps.AppRegistry != nil {
			previewOptions = append(previewOptions, previewaccessservice.WithApplications(previewApplications{&applicationsService}))
		}
		previewAccess = previewaccessservice.New(authService, projectService, previewOptions...)
	}
	if deps.AppRegistry != nil {
		applicationOptions := []applicationsservice.Option{
			applicationsservice.WithBackendHost(deps.AppBackends),
			applicationsservice.WithInstallRuns(ctx),
			applicationsservice.WithPackageCatalog(deps.AppPackages),
			applicationsservice.WithLifecyclePublisher(deps.ApplicationLifecycle),
			applicationsservice.WithEventSource(ctx, deps.ApplicationEvents),
			applicationsservice.WithAgentRuntime(ctx, applicationsservice.AgentDependencies{Chats: chatService, Private: installedChats, Projects: projectService, Identities: authService, Prompts: installedRuns}),
			applicationsservice.WithAgentToolURL(deps.AuthBaseURL),
			applicationsservice.WithWorkspaceAccess(workspaceAccess),
			applicationsservice.WithAudit(auditLog),
			applicationsservice.WithPermissionRegistry(deps.ApplicationPermissions),
			applicationsservice.WithAuthorizer(permissionService),
			applicationsservice.WithLaunchURL(applicationLaunchURL(deps.AuthBaseURL)),
			applicationsMarketplace(),
		}
		if authService != nil {
			applicationOptions = append(applicationOptions,
				applicationsservice.WithProjectVisibility(authService, projectService),
				applicationsservice.WithProjectLookups(authService, projectService, chatService),
			)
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
			return serverServices{}, err
		}
		projectService.SetApplicationRecovery(applicationsService)
	}

	if applicationsService != nil {
		if host, ok := deps.AppBackends.(applicationsservice.AgentRuntimeHost); ok {
			host.SetAgentTurns(applicationsService)
		}
		promptService.SetApplicationToolIssuer(applicationsService)
		installedRuns.SetApplicationToolIssuer(applicationsService)
		applicationsService.StartBackground(ctx)
		// Project reconciliation checks running workspaces against LXD.
		// Only global copies need an independent upgrade pass here.
		go applicationsService.UpgradeGlobals(ctx)
	}

	// The admin settings handler takes the Service (it manages the
	// configuration); every module that merely wants to send mail takes the
	// Mailer facade. smtp.Client satisfies emailoutbound.Sender directly, so
	// composition needs no adapter between the two.
	emailService := newEmailService(deps.DataDir)
	mailer := emailservice.NewMailer(emailService, emailservice.NewUserDirectory(userService))

	return serverServices{
		AccountAccess:       accountAccess,
		SetupRepair:         runservice.NewRepairer(projectService, chats, authService, promptService, serverService),
		Chats:               chatService,
		ChatAccess:          chatAccessService,
		FutrxChats:          futrxChats,
		Projects:            projectService,
		Shares:              shareService,
		Prompt:              promptService,
		Harnesses:           harnessRuntime,
		GlobalOptions:       globalOptions,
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
		Vault:               vaultService,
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

// Running checks upgrade readiness without starting the workspace.
func (a projectContainersAdapter) Running(ctx context.Context, projectID string) (bool, error) {
	return a.projects.ReadyForApplicationUpgrade(ctx, project.ID(projectID))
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
func (s serverServices) AuthEnabled() bool {
	return s.Auth != nil
}

// Reconcile updates every project's recorded status to match its container
// and applies the resource limits to every container that exists, as the
// server does at startup.
func (s serverServices) Reconcile(ctx context.Context) error {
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
