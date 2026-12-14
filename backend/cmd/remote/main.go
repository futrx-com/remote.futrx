// remote.futrx is the self-hosted control plane for configured coding agents
// and their isolated project workspaces.
//
// Backend serves:
//   - Static SPA (Preact/Vite bundle) embedded via go:embed
//   - HTTP APIs for users, agents, chats, projects, files, and operations
//   - WebSockets for workspace state, agent runs, and auth status

package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	remote "github.com/futrx-com/remote.futrx.com"
	"github.com/futrx-com/remote.futrx.com/internal/config"
	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	coreevents "github.com/futrx-com/remote.futrx.com/internal/core/events"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	harnessbuiltin "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/builtin"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/integration/hostfs"
	"github.com/futrx-com/remote.futrx.com/internal/integration/lxc"
	"github.com/futrx-com/remote.futrx.com/internal/service"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileagentquota"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileauth"

	"github.com/futrx-com/remote.futrx.com/internal/app"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
)

func main() {
	// This executable is the process composition root. The sections below
	// follow dependency direction from configuration and outbound adapters to
	// application policy, inbound transport, and process-owned runtime work.

	////////////////////////////////////////
	// Configuration
	////////////////////////////////////////
	ctx, cancel := context.WithCancel(context.Background())
	cfg := config.Load()

	if runCLICommand(ctx, cfg, os.Args) {
		cancel()
		return
	}
	// Maintenance serves HTTP without initializing chat stores, workers or auth.
	if err := serveMigrationScreen(cfg.Addr(), cfg.DataDir); err != nil {
		log.Fatalf("migration screen: %v", err)
	}
	publicHostname, err := config.PublicHostname(cfg.BaseURL)
	if err != nil {
		log.Fatalf("configure public hostname: %v", err)
	}

	////////////////////////////////////////
	// Container and workspace capabilities
	////////////////////////////////////////
	host := coreconfig.LoadHost()
	harnessModules, err := harnessbuiltin.NewCatalog(host)
	if err != nil {
		log.Fatalf("configure agent modules: %v", err)
	}
	// Application packages — marketplace releases an administrator added —
	// live in the server's state directory, not in the binary and not in the
	// checkout. That is what makes them survive an
	// update: updating replaces the program and its built-in catalog, and never
	// touches this directory or the instances installed from it.
	appRegistry, err := applicationsservice.OpenCatalog(applicationsservice.EmbeddedCatalog(), cfg.DataDir)
	if err != nil {
		log.Fatalf("load application catalog: %v", err)
	}
	// This dynamic bus is the one process-wide boundary shared by core lifecycle
	// publishers and manifest-declared application publishers/subscribers.
	applicationEvents := coreevents.NewApplicationBus(ctx)
	// Application backends are compiled from the catalog's embedded Go source and
	// run as child processes. Their binaries and per-instance data live beside
	// the rest of the server's state so an uninstall leaves nothing behind.
	appBackends := service.NewApplicationBackends(
		filepath.Join(cfg.DataDir, applications.StoreDir),
		appRegistry,
		cfg.Applications.GoTool,
		applicationEvents,
	)
	// Backends a previous server left running (it crashed or was killed before
	// it could stop them) are unreachable now; stop them before any launches.
	if stopped := appBackends.StopLeftovers(); stopped > 0 {
		log.Printf("applications: stopped %d backend processes a previous server left running", stopped)
	}
	// systemd stops only this process (KillMode=process), so the backends are
	// stopped here when the server is told to stop.
	stopBackendsOnSignal(appBackends, applications.BackendShutdownTimeout)
	// Service-owned workers are closed after construction below. These defers
	// then cancel the shared lifecycle, wait for dynamic dispatch, and finally
	// stop child backends. Defers run in last-in, first-out order.
	defer appBackends.Shutdown()
	defer applicationEvents.Close()
	defer cancel()

	lxcRunner := lxc.New()
	containerStack := config.NewContainerStack(
		lxcRunner,
		harnessModules.Profiles(),
		config.ContainerStackOptions{},
	)
	// Applications are installed through the same lxc runner, and an
	// application that needs a host-side executable has it installed beneath
	// the server's state directory, never into the host's own package set.
	appContainers := service.NewApplicationContainers(lxcRunner, appRegistry, cfg.DataDir)

	////////////////////////////////////////
	// Persistence
	////////////////////////////////////////
	// Each service opens its own files below. The conversation database is
	// opened first and held here because run, usage, and push still read and
	// write chats through it. The harness's credential and quota files stay
	// in internal/stores until the harness is a feature that opens them.
	chats, err := chatservice.OpenDatabase(ctx, cfg.DataDir)
	if err != nil {
		log.Fatalf("init stores: %v", err)
	}
	defer chats.Close()
	harnessQuota, err := fileagentquota.New(cfg.DataDir)
	if err != nil {
		log.Fatalf("init stores: init agent quota store: %v", err)
	}
	harnessCredentials := fileauth.New(cfg.DataDir)

	////////////////////////////////////////
	// Application services
	////////////////////////////////////////
	// Lifecycle publishers are process-wide. Producers receive only the
	// publishing capability declared by their own service contract.
	updateLifecycle := coreevents.NewUpdatePublisher()
	applicationLifecycle := coreevents.NewApplicationPublisher()
	applicationEventBridge := coreevents.NewApplicationEventBridge(applicationEvents)
	unsubscribeApplicationCatalog := applicationLifecycle.SubscribeCatalog(applicationEventBridge)
	defer unsubscribeApplicationCatalog()
	unsubscribeApplicationInstances := applicationLifecycle.SubscribeInstances(applicationEventBridge)
	defer unsubscribeApplicationInstances()

	// Identity and policy are composed here, the one place that knows every
	// concrete type. Auth reads users through a view without removal cleanup:
	// cleanup needs the project service, which needs authorization, which
	// needs auth. Only removal differs between the two views, and auth never
	// removes users; the user service that service.New builds keeps cleanup.
	// The project service opens its files here because the permission service
	// reads project membership through it, and every project-scoped check in
	// the project service then goes through the permission service: service.New
	// configures a sibling over the same files with that authorizer.
	projects, err := projectservice.Open(cfg.DataDir, project.WorkspaceRoot, containerStack.ProjectDependencies())
	if err != nil {
		log.Fatalf("init projects: %v", err)
	}
	users, err := userservice.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("init users: %v", err)
	}
	authService, err := newAuthService(ctx, cfg, users)
	if err != nil {
		log.Fatalf("init auth: %v", err)
	}
	permissionService, err := newPermissionService(
		ctx,
		cfg.DataDir,
		authService,
		projectMembership{projects: projects},
	)
	if err != nil {
		log.Fatalf("init permissions: %v", err)
	}
	// The catalog's declared permissions are registered before anything serves
	// a request; later catalog changes keep them current through the
	// applications service.
	if err := registerApplicationPermissions(permissionService, appRegistry); err != nil {
		log.Fatalf("register application permissions: %v", err)
	}

	serviceSet, err := service.New(ctx, service.Dependencies{
		PlatformInstructions:      string(harnessprovisioning.InstructionsTemplate(publicHostname)),
		ReadWorkspaceInstructions: hostfs.ReadWorkspaceInstructions,

		Chats:             chats,
		Projects:          projects,
		Permissions:       permissionService,
		Auth:              authService,
		Users:             users,
		AuditRetention:    cfg.Audit.RetentionMonths,
		HarnessQuota:      harnessQuota,
		AuthBaseURL:       cfg.BaseURL,
		HarnessContainers: containerStack.HarnessDependencies(),
		ContainerStates:   containerStack.Lifecycle,
		HarnessModules:    harnessModules,
		HarnessAPIKeys:    harnessCredentials,
		HarnessAccounts:   harnessCredentials,
		HarnessOptions: service.HarnessOptions{
			CapabilityTimeout:          cfg.Harness.CapabilityTimeout,
			CapabilityCacheTTL:         cfg.Harness.CapabilityCacheTTL,
			DegradedCapabilityCacheTTL: cfg.Harness.DegradedCapabilityCacheTTL,
			CredentialSyncTimeout:      cfg.Harness.CredentialSyncTimeout,

			TransientCapabilityCacheTTL: cfg.Harness.TransientCapabilityCacheTTL,
			Environ:                     host.Environ,
		},
		AppRegistry:            appRegistry,
		AppInstaller:           appContainers.Installer,
		AppPorts:               appContainers.Ports,
		AppBackends:            appBackends,
		AppPackages:            appRegistry,
		ApplicationPermissions: permissionService,
		ApplicationLifecycle:   applicationLifecycle,
		ApplicationEvents:      applicationEvents,
		CurrentVersion:         buildVersion,
		InstallDir:             cfg.InstallDir,
		DataDir:                cfg.DataDir,
		WorkspaceRoot:          project.WorkspaceRoot,
		UpdateLifecycle:        updateLifecycle,
	})
	if err != nil {
		log.Fatalf("init services: %v", err)
	}
	// This defer is registered after the bus/host defers above, so routing fully
	// unsubscribes and exits before the bus closes and backend children stop.
	if serviceSet.Applications != nil {
		defer serviceSet.Applications.Close()
	}
	// Terminal self-update events are reconciled from disk so a backend
	// replacement can deliver the completion started by its predecessor.
	if err := serviceSet.Server.StartLifecycleReconciler(ctx); err != nil {
		log.Printf("self-update: lifecycle reconcile warning: %v", err)
	}
	serviceSet.Server.StartTelemetry(ctx)
	log.Printf(
		"auth: local admin enabled; Google OAuth configured=%t; BASE_URL=%s",
		serviceSet.Auth.GoogleOAuthEnabled(),
		cfg.BaseURL,
	)
	// On a first boot nobody exists to authorise the local-admin claim, so the
	// setup token is minted and printed here and nowhere else: the operator's
	// terminal is the one channel a passer-by loading the page cannot reach.
	// Issuing on every gated start also rotates it, so a token that leaked
	// before a restart is already dead.
	announceSetupToken(ctx, serviceSet.Auth, cfg.BaseURL, log.Writer())
	if err := serviceSet.Reconcile(ctx); err != nil {
		log.Printf("services: reconcile warning: %v", err)
	}
	go serviceSet.SetupRepair.Run(ctx)

	////////////////////////////////////////
	// HTTP transport
	////////////////////////////////////////
	static, err := fs.Sub(remote.PublicFS, "public")
	if err != nil {
		log.Fatal(err)
	}
	handler, err := app.NewHTTPHandler(app.Dependencies{
		Services:       serviceSet,
		Static:         static,
		DataDir:        cfg.DataDir,
		PublicHostname: publicHostname,
		UploadMaxBytes: os.Getenv(workspacefiles.UploadMaxBytesEnv),
	})
	if err != nil {
		log.Fatalf("init http handler: %v", err)
	}

	////////////////////////////////////////
	// Process runtime
	////////////////////////////////////////
	address := cfg.Addr()
	server := coretransport.NewServer(address, handler)

	// systemd stops the service with SIGTERM and, with KillMode=process,
	// signals only this process. Shutting down lets main return so its
	// deferred cleanup runs; exiting on the signal instead left every
	// application backend running after each restart.
	stopping := make(chan os.Signal, 1)
	signal.Notify(stopping, syscall.SIGTERM, os.Interrupt)
	go func() {
		<-stopping
		log.Printf("remote.futrx shutting down")
		shutdownCtx, release := context.WithTimeout(context.Background(), shutdownTimeout)
		defer release()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("http shutdown: %v", err)
		}
	}()

	log.Printf("remote.futrx listening on %s", address)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// shutdownTimeout bounds how long a stopping server waits for in-flight HTTP
// requests before its cleanup runs. Hijacked WebSocket connections are not
// waited for.
const shutdownTimeout = 5 * time.Second

// newAuthService composes the runtime auth service over the auth files in the
// data directory and the deployment's account-security policy. It reads users through a view with no
// removal cleanup; see the note where main calls it.
func newAuthService(ctx context.Context, cfg config.Config, users *userservice.Service) (*authservice.Service, error) {
	return service.NewAuth(
		ctx,
		cfg.DataDir,
		users,
		cfg.BaseURL,
		service.AuthOptions{
			PendingLoginTTL:     cfg.Auth.PendingLoginTTL,
			EnrollmentTTL:       cfg.Auth.EnrollmentTTL,
			RecoveryCodeCount:   cfg.Auth.RecoveryCodeCount,
			SessionHistoryLimit: cfg.Auth.SessionHistoryLimit,
			SetupTokenTTL:       cfg.Auth.SetupTokenTTL,
		},
	)
}

// permissionDefinitions is the complete code-owned permission catalog. Each
// owning service exports its definitions from a permissions.go file; add its
// group here so the registry validates them together.
func permissionDefinitions() [][]rbac.Definition {
	return [][]rbac.Definition{
		rbac.ManagementDefinitions(),
		projectservice.PermissionDefinitions(),
		workspaceaccessservice.PermissionDefinitions(),
		chatservice.PermissionDefinitions(),
		harnessauth.PermissionDefinitions(),
	}
}

// registerApplicationPermissions registers the permissions every application
// in the catalog declares.
func registerApplicationPermissions(
	target applicationsservice.ApplicationPermissionRegistry,
	catalog applicationsservice.Registry,
) error {
	list := catalog.List()
	definitions := applicationsservice.PermissionDefinitions(list)
	if err := target.ReplaceApplicationDefinitions(definitions); err != nil {
		return err
	}
	declaring := 0
	for _, application := range list {
		if len(application.Permissions) > 0 {
			declaring++
		}
	}
	log.Printf("applications: registered %d permission keys from %d applications declaring permissions", len(definitions), declaring)
	return nil
}

// newPermissionService builds the permission service from the code-owned
// registry, the persisted policy, and the identity and membership ports. It
// fails on a policy that is unreadable or names an unregistered permission.
func newPermissionService(
	ctx context.Context,
	dataDir string,
	identity rbac.IdentityDirectory,
	members rbac.ProjectMembership,
) (*rbac.Service, error) {
	registry, err := rbac.NewRegistry(permissionDefinitions()...)
	if err != nil {
		return nil, err
	}
	return rbac.OpenService(
		ctx, dataDir, registry, identity, members,
		rbac.WithBuiltinAdminRole(),
		rbac.WithBuiltinMemberRole(harnessauth.PermissionAccountUse),
	)
}

// projectMembership adapts the project service's membership read to the
// permission layer's membership port, so the evaluator does not import the
// project service.
type projectMembership struct {
	projects projectMembers
}

// projectMembers says whether an email is on a project's membership list. The
// project service implements it without an authorization check.
type projectMembers interface {
	HasAccess(ctx context.Context, id project.ID, email string) (bool, error)
}

func (m projectMembership) HasAccess(ctx context.Context, projectID string, email string) (bool, error) {
	if m.projects == nil {
		return false, nil
	}
	email = rbac.NormalizeEmail(email)
	if email == "" {
		return false, nil
	}
	return m.projects.HasAccess(ctx, project.ID(projectID), email)
}
