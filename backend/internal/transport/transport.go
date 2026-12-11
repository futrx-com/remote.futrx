package transport

import (
	"context"
	"io/fs"
	"net/http"
	"os"

	accesshandler "github.com/futrx-com/remote.futrx.com/internal/core/access/handler"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	applicationstransport "github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
	authtransport "github.com/futrx-com/remote.futrx.com/internal/features/auth/transport"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	chattransport "github.com/futrx-com/remote.futrx.com/internal/features/chat/transport"
	emailtransport "github.com/futrx-com/remote.futrx.com/internal/features/email/transport"
	previewaccesstransport "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/transport"
	projecttransport "github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
	projectsharetransport "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/transport"
	pushtransport "github.com/futrx-com/remote.futrx.com/internal/features/push/transport"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	servertransport "github.com/futrx-com/remote.futrx.com/internal/features/server/transport"
	usagetransport "github.com/futrx-com/remote.futrx.com/internal/features/usage/transport"
	usertransport "github.com/futrx-com/remote.futrx.com/internal/features/user/transport"
	usersettingstransport "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	workspacefilesservice "github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
	workspacefilesstorage "github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/storage"
	workspacefilestransport "github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/transport"
	workspacehubtransport "github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/transport"
	"github.com/futrx-com/remote.futrx.com/internal/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
	httphandlers "github.com/futrx-com/remote.futrx.com/internal/transport/http/handlers"
	httpmiddleware "github.com/futrx-com/remote.futrx.com/internal/transport/http/middleware"
	wstransport "github.com/futrx-com/remote.futrx.com/internal/transport/ws"
)

type Dependencies struct {
	Services       service.Services
	Static         fs.FS
	DataDir        string
	PublicHostname string
}

func NewHTTPHandler(deps Dependencies) (http.Handler, error) {
	var auditLog serviceaudit.Recorder = deps.Services.Audit
	agentAuthBindings := deps.Services.Harnesses.Bindings()
	var auth httptransport.RouteRegistrar
	var middleware httptransport.Middleware
	if deps.Services.Auth != nil {
		auth = routeRegistrars{
			authtransport.New(deps.Services.Auth),
			previewaccesstransport.New(deps.Services.PreviewAccess),
		}
		providerAuthPrefixes := make([]string, 0, len(agentAuthBindings)*2)
		for _, binding := range agentAuthBindings {
			provider := string(binding.ID())
			providerAuthPrefixes = append(
				providerAuthPrefixes,
				"/api/"+provider+"/",
				"/ws/"+provider+"/auth-status",
			)
		}
		providerAuthPrefixes = append(providerAuthPrefixes, "/api/agent-auth", "/ws/agent-auth/")
		middleware = httpmiddleware.NewAuth(deps.Services.Auth).
			RequireLocalAdminSetup(deps.Services.Auth.LocalAdminConfigured).
			RequireProviderLogin(
				deps.Services.Harnesses.AccessReady,
				providerAuthPrefixes...,
			)
	}

	workspaceFiles, err := newWorkspaceFiles(deps, auditLog)
	if err != nil {
		return nil, err
	}
	chatHandler, chatSocket := newChats(deps, auditLog)
	var agentApplications applicationstransport.AgentApplications
	if deps.Services.Applications != nil {
		agentApplications = deps.Services.Applications
	}
	agentApplicationsHandler := applicationstransport.NewAgentHandler(agentApplications)
	shareHandler := projectsharetransport.New(deps.Services.Shares, deps.PublicHostname)
	usageHandler := usagetransport.New(deps.Services.Usage)
	agentQuotaHandler := httphandlers.NewAgentQuotaHandler(deps.Services.HarnessQuota, deps.Services.Auth).WithAccountAccess(deps.Services.AccountAccess)

	// The launch route and application origins are served before the auth
	// middleware, so the handler gets the caller from Identify instead.
	applicationsWeb := applicationstransport.WebConfig{PublicHost: deps.PublicHostname}
	if deps.Services.Auth != nil {
		applicationsWeb.BaseURL = deps.Services.Auth.BaseURL()
		applicationsWeb.Identify = httpmiddleware.NewAuth(deps.Services.Auth).Identify
	}
	applicationsHandler := applicationstransport.New(deps.Services.Applications).WithWeb(applicationsWeb)

	projectRoutes := projecttransport.Config{
		PublicHostname:         deps.PublicHostname,
		AuthenticationDisabled: deps.Services.Auth == nil,
		Applications:           applicationsHandler,
		Usage:                  usageHandler,
		Shares:                 shareHandler,
	}
	if deps.Services.Applications != nil {
		applications := deps.Services.Applications
		projectRoutes.ApplicationSubdomain = func(ctx context.Context, id, label string) (string, bool, error) {
			target, available, err := applications.ProjectWebTargetBySubdomain(ctx, id, label)
			return target.Subdomain, available, err
		}
	}

	if deps.Services.Users != nil {
		projectRoutes.Members = deps.Services.Users
	}
	handler := httptransport.NewHandler(httptransport.Handlers{
		Chats:        chatHandler,
		Projects:     projecttransport.New(deps.Services.Projects, projectRoutes),
		Applications: applicationsHandler,
		Users:        usertransport.New(deps.Services.Users),
		AgentAuth: httphandlers.NewAgentAuthHandler(
			agentAuthBindings,
			deps.Services.Auth,
			deps.Services.Harnesses,
		).WithAccountAccess(deps.Services.AccountAccess).WithAudit(auditLog),
		HarnessCapabilities: httphandlers.NewAgentCapabilitiesHandler(deps.Services.HarnessCapabilities),
		UserSettings:        usersettingstransport.New(deps.Services.UserSettings),
		Audit:               serviceaudit.NewHandler(deps.Services.Audit, serviceaudit.HandlerConfig{AuthenticationDisabled: deps.Services.Auth == nil}),
		Push: pushtransport.New(
			deps.Services.Push,
			deps.Services.Presence,
		),
		EmailSettings:     emailtransport.New(deps.Services.Email),
		Server:            servertransport.New(deps.Services.Server),
		Skills:            httphandlers.NewSkillHandler(deps.Services.Skills),
		AgentApplications: agentApplicationsHandler,
		Permissions: routeRegistrars{
			accesshandler.New(deps.Services.Permissions),
			httphandlers.NewPermissionAccountsHandler(deps.Services.AccountAccess),
		},
		Usage:          usageHandler,
		HarnessQuota:   agentQuotaHandler,
		WorkspaceFiles: workspaceFiles,
		ChatWS:         chatSocket,
		WorkspaceWS:    workspacehubtransport.New(deps.Services.Workspace),
		AgentAuthWS:    wstransport.NewAgentAuthSocket(agentAuthBindings).WithAccountAccess(deps.Services.AccountAccess),
		Auth:           auth,
		Middleware:     middleware,
		Static:         httptransport.NewStaticHandler(deps.Static),
	})
	baseURL := "https://" + deps.PublicHostname
	if deps.Services.Auth != nil {
		baseURL = deps.Services.Auth.BaseURL()
	}
	return httpmiddleware.NewBrowserProtection(baseURL).Wrap(applicationsHandler.WebHandler(handler)), nil
}

// newWorkspaceFiles builds the workspace files feature: its host file store,
// its upload folder under the data directory, and its routes. The upload cap
// comes from UPLOAD_MAX_BYTES. Without the auth service the routes treat
// every caller as an administrator and uploads skip the upload gate.
func newWorkspaceFiles(deps Dependencies, recorder serviceaudit.Recorder) (*workspacefilestransport.Handler, error) {
	uploads, err := workspacefilesstorage.NewUploads(deps.DataDir)
	if err != nil {
		return nil, err
	}
	services := workspacefilesservice.Dependencies{
		Chats:           deps.Services.Chats,
		ChatAccess:      deps.Services.ChatAccess,
		WorkspaceAccess: deps.Services.WorkspaceAccess,
	}
	if deps.Services.Projects != nil {
		services.Projects = deps.Services.Projects
	}
	files := workspacefilesservice.New(
		workspacefilesservice.Config{
			UploadMaxBytes: workspacefilesservice.ParseUploadMaxBytes(os.Getenv(workspacefiles.UploadMaxBytesEnv)),
		},
		workspacefilesstorage.New(),
		uploads,
		services,
		workspacefilesservice.WithAudit(recorder),
	)
	return workspacefilestransport.New(files, workspacefilestransport.Config{
		AuthenticationDisabled: deps.Services.Auth == nil,
	})
}

// newChats builds the chat routes and the chat socket. Without the auth
// service every caller is treated as an administrator.
func newChats(deps Dependencies, recorder serviceaudit.Recorder) (*chattransport.Handler, *chattransport.Socket) {
	authenticationDisabled := deps.Services.Auth == nil
	chatHandler := chattransport.New(deps.Services.Chats, deps.Services.ChatAccess, chattransport.Config{
		AuthenticationDisabled: authenticationDisabled,
		SendProjectError:       projecttransport.SendError,
	})
	live := chatservice.NewLive(chatRuns{hub: deps.Services.Runs, runs: deps.Services.Prompt})
	chatSocket := chattransport.NewSocket(deps.Services.Chats, deps.Services.ChatAccess, live, chattransport.SocketConfig{
		AuthenticationDisabled: authenticationDisabled,
		RunContext:             chatRunContext,
	})
	return chatHandler, chatSocket
}

// chatRunContext returns the context a run started from the chat socket
// begins with: rooted in Background, since the run outlives the request that
// opened the socket, and carrying that request's audit caller with email and
// isAdmin as the actor and the session subject the auth middleware recorded.
// Without email it keeps the recorded actor.
func chatRunContext(r *http.Request, email string, isAdmin bool) context.Context {
	caller := serviceaudit.RequestCaller(r)
	caller.Actor = serviceaudit.Actor{Email: email, IsAdmin: isAdmin}
	if resolved, ok := serviceaudit.CallerFrom(r.Context()); ok {
		caller.Actor.Sub = resolved.Actor.Sub
		if caller.Actor.Email == "" {
			caller.Actor = resolved.Actor
		}
	}
	return serviceaudit.WithCaller(context.Background(), caller)
}

// chatRuns adapts the run feature's hub and service to the chat socket's
// live runs.
type chatRuns struct {
	hub  *runservice.Hub
	runs *runservice.Service
}

// Follow subscribes to the chat's events after afterSeq.
func (c chatRuns) Follow(ctx context.Context, id chatservice.ID, afterSeq int64) (chatservice.Feed, error) {
	subscription, err := c.hub.SubscribeAfter(ctx, id, afterSeq)
	if err != nil {
		return nil, err
	}
	return subscription, nil
}

// Start starts a run of the prompt as the input's caller.
func (c chatRuns) Start(input chatservice.PromptInput, transient func(chatservice.Event)) error {
	_, err := c.runs.Start(runservice.StartInput{
		ChatID:        input.ChatID,
		Prompt:        input.Prompt,
		Actor:         runservice.Actor{Email: input.Email, IsAdmin: input.IsAdmin},
		ParentContext: input.ParentContext,
		BrowserDevice: input.BrowserDevice,
	}, transient)
	return err
}

// CancelPrompt asks the chat's run to stop.
func (c chatRuns) CancelPrompt(ctx context.Context, id chatservice.ID) bool {
	return c.runs.CancelPrompt(ctx, id)
}

// RespondInteraction hands an answer to the chat's run.
func (c chatRuns) RespondInteraction(id chatservice.ID, response harness.InteractionResponse) error {
	return c.runs.RespondInteraction(id, response)
}

func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return httptransport.NewServer(addr, handler)
}

// routeRegistrars mounts several registrars' routes as one.
type routeRegistrars []httptransport.RouteRegistrar

// RegisterRoutes mounts every registrar's routes on mux.
func (r routeRegistrars) RegisterRoutes(mux *http.ServeMux) {
	for _, registrar := range r {
		registrar.RegisterRoutes(mux)
	}
}
