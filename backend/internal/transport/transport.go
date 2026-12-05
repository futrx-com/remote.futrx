package transport

import (
	"context"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/rbac"
	"github.com/futrx-com/remote.futrx.com/internal/service/workspaceaccess"
	"io/fs"
	"net/http"

	service "github.com/futrx-com/remote.futrx.com/internal/service"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/service/audit"
	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	servicegithistory "github.com/futrx-com/remote.futrx.com/internal/service/githistory"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
	serviceprompt "github.com/futrx-com/remote.futrx.com/internal/service/prompt"
	serviceselfupdate "github.com/futrx-com/remote.futrx.com/internal/service/selfupdate"
	serviceserverinfo "github.com/futrx-com/remote.futrx.com/internal/service/serverinfo"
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
	ServerInfo     *serviceserverinfo.Service
	SelfUpdate     *serviceselfupdate.Service
	Files          *serviceworkspacefiles.Service
	GitHistory     *servicegithistory.Service
}

func NewHTTPHandler(deps Dependencies) (http.Handler, error) {
	var auditLog serviceaudit.Recorder = deps.Services.Audit
	agentAuthBindings := deps.Services.Harnesses.Bindings()
	var auth httptransport.RouteRegistrar
	var middleware httptransport.Middleware
	if deps.Services.Auth != nil {
		auth = httphandlers.NewAuthHandler(deps.Services.Auth, deps.Services.Access).
			WithShares(deps.Services.Shares)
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
		gate.authorizer = deps.Services.Permissions
	}

	uploads, err := httptransport.NewUploadHandlerWithGate(deps.Services.Chats, deps.DataDir, gate)
	if err != nil {
		return nil, err
	}
	uploads = uploads.WithAudit(auditLog)
	chatSocket := wstransport.NewChatSocket(deps.Services.Chats, deps.Services.Runs, deps.Services.Prompt)
	workspaceSocket := wstransport.NewWorkspaceSocket(
		deps.Services.Chats,
		deps.Services.Projects,
		deps.Services.Workspace,
	)
	if deps.Services.Auth != nil {
		chatSocket = chatSocket.WithAccessChecker(gate)
		workspaceSocket = workspaceSocket.WithVisibility(gate)
	}
	var agentApplications httphandlers.AgentApplications
	if deps.Services.Applications != nil {
		agentApplications = deps.Services.Applications
	}
	agentApplicationsHandler := httphandlers.NewAgentApplicationsHandler(agentApplications)
	usageHandler := httphandlers.NewUsageHandler(deps.Services.Usage, deps.Services.Auth)
	agentQuotaHandler := httphandlers.NewAgentQuotaHandler(deps.Services.HarnessQuota, deps.Services.Auth).WithAccountAccess(deps.Services.AccountAccess)
	chatHandler := httphandlers.NewChatHandler(
		deps.Services.Chats,
		deps.Services.ChatAccess,
		deps.Services.Auth,
		deps.Files,
		deps.GitHistory,
	).WithAudit(auditLog).WithSearchProjects(deps.Services.Projects)
	if queue := chatSocket.PromptQueue(); queue != nil {
		chatHandler.WithPromptQueue(queue)
	}

	applicationsHandler := httphandlers.NewApplicationsHandler(
		deps.Services.Applications,
		deps.Services.Auth,
		deps.Services.Projects,
	).WithWebHost(deps.PublicHostname)

	handler := httptransport.NewHandler(httptransport.Handlers{
		Chats: chatHandler,
		Projects: httphandlers.NewProjectHandler(
			deps.Services.Projects,
			deps.Services.Users,
			deps.Services.Auth,
			deps.PublicHostname,
			applicationsHandler,
		).WithUsage(usageHandler).WithShares(deps.Services.Shares),
		Applications: applicationsHandler,
		Users:        httphandlers.NewUsersHandler(deps.Services.Users, deps.Services.Auth),
		AgentAuth: httphandlers.NewAgentAuthHandler(
			agentAuthBindings,
			deps.Services.Auth,
			deps.Services.Harnesses,
		).WithAccountAccess(deps.Services.AccountAccess).WithAudit(auditLog),
		HarnessCapabilities: httphandlers.NewAgentCapabilitiesHandler(deps.Services.HarnessCapabilities),
		UserSettings: httphandlers.NewUserSettingsHandler(
			deps.Services.UserSettings,
			deps.Services.Auth,
		),
		Audit:    httphandlers.NewAuditHandler(deps.Services.Audit, deps.Services.Auth),
		Security: httphandlers.NewSecurityHandler(deps.Services.Auth),
		Push: httphandlers.NewPushHandler(
			deps.Services.Push,
			deps.Services.Auth,
			deps.Services.Presence,
		),
		EmailSettings:     httphandlers.NewEmailSettingsHandler(deps.Services.Email, deps.Services.Auth),
		ServerInfo:        httphandlers.NewServerInfoHandler(deps.ServerInfo),
		SelfUpdate:        httphandlers.NewSelfUpdateHandler(deps.SelfUpdate, deps.Services.Auth),
		Skills:            httphandlers.NewSkillHandler(deps.Services.Skills),
		BrowserInspector:  httphandlers.NewBrowserInspectorHandler(),
		AgentApplications: agentApplicationsHandler,
		Permissions:       httphandlers.NewPermissionsHandler(deps.Services.Permissions).WithAccounts(deps.Services.AccountAccess),
		Usage:             usageHandler,
		HarnessQuota:      agentQuotaHandler,
		Uploads:           uploads,
		ChatWS:            chatSocket,
		WorkspaceWS:       workspaceSocket,
		AgentAuthWS:       wstransport.NewAgentAuthSocket(agentAuthBindings).WithAccountAccess(deps.Services.AccountAccess),
		Auth:              auth,
		Workspace:         httpmiddleware.Workspace{Authorizer: deps.Services.Permissions, Chats: deps.Services.Chats},
		Middleware:        middleware,
		Static:            httptransport.NewStaticHandler(deps.Static),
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
	authorizer workspaceaccess.Authorizer
	auth       *serviceauth.Service
	principal  *httptransport.PrincipalResolver
	projects   *serviceproject.Service
	chats      chatProjectFinder
}

type chatProjectFinder interface {
	Get(ctx context.Context, id servicechat.ID) (servicechat.Meta, error)
}

func newAccessGate(auth *serviceauth.Service, projects *serviceproject.Service, chats chatProjectFinder) *accessGate {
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

func (g *accessGate) HasAccess(ctx context.Context, projectID serviceproject.ID, email string) (bool, error) {
	if g == nil || g.projects == nil {
		return false, nil
	}
	return g.projects.HasAccess(ctx, projectID, email)
}

// QueuedPromptActor checks the current identity and membership for a
// previously authorized queued prompt. Do not reuse its original admin bit.
func (g *accessGate) QueuedPromptActor(ctx context.Context, chatID servicechat.ID, email string) (serviceprompt.Actor, error) {
	actor := serviceprompt.Actor{Email: email}
	if g == nil || g.auth == nil || g.chats == nil || email == "" {
		return actor, errors.New("account is not authorized for queued prompts")
	}
	registered, err := g.auth.IsRegistered(ctx, email)
	if err != nil {
		return actor, err
	}
	if !registered {
		return actor, errors.New("account is not registered")
	}
	actor.IsAdmin, err = g.auth.IsAdmin(ctx, email)
	if err != nil {
		return actor, err
	}
	meta, err := g.chats.Get(ctx, chatID)
	if err != nil {
		return actor, err
	}
	if meta.ProjectID != "" && !actor.IsAdmin {
		allowed, err := g.HasAccess(ctx, serviceproject.ID(meta.ProjectID), email)
		if err != nil {
			return actor, err
		}
		if !allowed {
			return actor, servicechat.ErrProjectAccessDenied
		}
	}
	return actor, nil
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
		allowed, err := g.HasAccess(ctx, serviceproject.ID(meta.ProjectID), email)
		if err != nil || !allowed {
			return false, err
		}
	}
	err = workspaceaccess.Require(ctx, g.authorizer, "files", string(meta.ProjectID))
	if errors.Is(err, rbac.ErrDenied) || errors.Is(err, rbac.ErrActorRequired) {
		return false, nil
	}
	return err == nil, err
}
