package transport

import (
	"context"
	"errors"
	"io/fs"
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/app"
	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	accesshandler "github.com/futrx-com/remote.futrx.com/internal/core/access/handler"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	applicationstransport "github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	authtransport "github.com/futrx-com/remote.futrx.com/internal/features/auth/transport"
	emailtransport "github.com/futrx-com/remote.futrx.com/internal/features/email/transport"
	previewaccesstransport "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/transport"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projecttransport "github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
	projectsharetransport "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/transport"
	pushtransport "github.com/futrx-com/remote.futrx.com/internal/features/push/transport"
	servertransport "github.com/futrx-com/remote.futrx.com/internal/features/server/transport"
	usagetransport "github.com/futrx-com/remote.futrx.com/internal/features/usage/transport"
	usertransport "github.com/futrx-com/remote.futrx.com/internal/features/user/transport"
	usersettingstransport "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	workspacehubtransport "github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/transport"
	"github.com/futrx-com/remote.futrx.com/internal/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	serviceworkspacefiles "github.com/futrx-com/remote.futrx.com/internal/service/workspacefiles"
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
	Files          *serviceworkspacefiles.Service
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

	gate := newAccessGate(deps.Services.Auth, deps.Services.Projects, deps.Services.Chats)
	if gate != nil {
		gate.workspaceAccess = deps.Services.WorkspaceAccess
	}

	uploads, err := httptransport.NewUploadHandlerWithGate(deps.Services.Chats, deps.DataDir, gate)
	if err != nil {
		return nil, err
	}
	uploads = uploads.WithAudit(auditLog)
	chatSocket := wstransport.NewChatSocket(deps.Services.Chats, deps.Services.Runs, deps.Services.Prompt)
	if deps.Services.Auth != nil {
		chatSocket = chatSocket.WithAccessChecker(gate)
	}
	var agentApplications applicationstransport.AgentApplications
	if deps.Services.Applications != nil {
		agentApplications = deps.Services.Applications
	}
	agentApplicationsHandler := applicationstransport.NewAgentHandler(agentApplications)
	shareHandler := projectsharetransport.New(deps.Services.Shares, deps.PublicHostname)
	usageHandler := usagetransport.New(deps.Services.Usage)
	agentQuotaHandler := httphandlers.NewAgentQuotaHandler(deps.Services.HarnessQuota, deps.Services.Auth).WithAccountAccess(deps.Services.AccountAccess)
	chatHandler := httphandlers.NewChatHandler(
		deps.Services.Chats,
		deps.Services.ChatAccess,
		deps.Services.Auth,
		deps.Files,
	).WithAudit(auditLog).WithSearchProjects(deps.Services.Projects, projecttransport.SendError)

	// The launch route and application origins are served before the auth
	// middleware, so the handler gets the caller from Identify instead.
	applicationsWeb := applicationstransport.WebConfig{PublicHost: deps.PublicHostname}
	if deps.Services.Auth != nil {
		applicationsWeb.BaseURL = deps.Services.Auth.BaseURL()
		applicationsWeb.Identify = httpmiddleware.NewAuth(deps.Services.Auth).Identify
	}
	applicationsHandler := applicationstransport.New(deps.Services.Applications).WithWeb(applicationsWeb)

	projectRoutes := app.ProjectHTTP{
		PublicHostname:         deps.PublicHostname,
		AuthenticationDisabled: deps.Services.Auth == nil,
		Applications:           applicationsHandler,
		ApplicationTargets:     deps.Services.Applications,
		Usage:                  usageHandler,
		Shares:                 shareHandler,
	}

	if deps.Services.Users != nil {
		projectRoutes.Members = deps.Services.Users
	}
	handler := httptransport.NewHandler(httptransport.Handlers{
		Chats:        chatHandler,
		Projects:     app.NewProjectHandler(deps.Services.Projects, projectRoutes),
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
		Usage:        usageHandler,
		HarnessQuota: agentQuotaHandler,
		Uploads:      uploads,
		ChatWS:       chatSocket,
		WorkspaceWS:  workspacehubtransport.New(deps.Services.Workspace),
		AgentAuthWS:  wstransport.NewAgentAuthSocket(agentAuthBindings).WithAccountAccess(deps.Services.AccountAccess),
		Auth:         auth,
		Workspace:    httpmiddleware.Workspace{Access: deps.Services.WorkspaceAccess, Chats: deps.Services.Chats},
		Middleware:   middleware,
		Static:       httptransport.NewStaticHandler(deps.Static),
	})
	baseURL := "https://" + deps.PublicHostname
	if deps.Services.Auth != nil {
		baseURL = deps.Services.Auth.BaseURL()
	}
	return httpmiddleware.NewBrowserProtection(baseURL).Wrap(applicationsHandler.WebHandler(handler)), nil
}

func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return httptransport.NewServer(addr, handler)
}

// accessGate is the small adapter that satisfies the per-WS / per-upload
// gating interfaces. It centralizes "who is the caller?" and "can they
// reach this project?" lookups so each socket / upload site doesn't have
// to wire up the auth + project + chat services itself.
type accessGate struct {
	workspaceAccess *workspaceaccessservice.Service
	auth            *authservice.Service
	principal       *httptransport.PrincipalResolver
	projects        *projectservice.Service
	chats           chatProjectFinder
}

type chatProjectFinder interface {
	Get(ctx context.Context, id servicechat.ID) (servicechat.Meta, error)
}

func newAccessGate(auth *authservice.Service, projects *projectservice.Service, chats chatProjectFinder) *accessGate {
	if auth == nil {
		return nil
	}
	return &accessGate{
		auth: auth, principal: httptransport.NewPrincipalResolver(auth),
		projects: projects, chats: chats,
	}
}

func (g *accessGate) CallerAndAdmin(ctx context.Context, r *http.Request) (string, bool, error) {
	if g == nil || g.auth == nil {
		return "", true, nil
	}
	session, err := g.principal.Session(r)
	if err != nil || session == nil {
		return "", false, err
	}
	isAdmin, _ := g.auth.IsAdmin(ctx, session.Email)
	return session.Email, isAdmin, nil
}

func (g *accessGate) HasAccess(ctx context.Context, projectID projectservice.ID, email string) (bool, error) {
	if g == nil || g.projects == nil {
		return false, nil
	}
	return g.projects.HasAccess(ctx, projectID, email)
}

func (g *accessGate) CanUploadToChat(ctx context.Context, r *http.Request, chatID servicechat.ID) (bool, error) {
	if g == nil {
		return true, nil
	}
	email, isAdmin, err := g.CallerAndAdmin(ctx, r)
	if err != nil || email == "" {
		return false, err
	}
	if g.chats == nil {
		return false, nil
	}
	meta, err := g.chats.Get(ctx, chatID)
	if err != nil {
		return false, err
	}
	if !isAdmin && meta.ProjectID != "" {
		allowed, err := g.HasAccess(ctx, projectservice.ID(meta.ProjectID), email)
		if err != nil || !allowed {
			return false, err
		}
	}
	err = g.workspaceAccess.RequireTool(ctx, workspaceaccess.Files, string(meta.ProjectID))
	if errors.Is(err, rbac.ErrDenied) || errors.Is(err, rbac.ErrActorRequired) {
		return false, nil
	}
	return err == nil, err
}

// routeRegistrars mounts several registrars' routes as one.
type routeRegistrars []httptransport.RouteRegistrar

// RegisterRoutes mounts every registrar's routes on mux.
func (r routeRegistrars) RegisterRoutes(mux *http.ServeMux) {
	for _, registrar := range r {
		registrar.RegisterRoutes(mux)
	}
}
