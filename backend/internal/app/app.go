// Package app is the server's HTTP composition root: it builds every
// feature's routes and sockets from the services, mounts them on one router,
// and wraps the router in the platform middleware. Each feature is built in
// the file named after it, the only file that may import that feature's
// transport/, storage/, or integration/. internal/service and
// internal/stores still build the services and stores.
package app

import (
	"io/fs"
	"net/http"

	accesshandler "github.com/futrx-com/remote.futrx.com/internal/core/access/handler"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	coremiddleware "github.com/futrx-com/remote.futrx.com/internal/core/transport/middleware"
	"github.com/futrx-com/remote.futrx.com/internal/service"
	httphandlers "github.com/futrx-com/remote.futrx.com/internal/transport/http/handlers"
	wstransport "github.com/futrx-com/remote.futrx.com/internal/transport/ws"
)

// Dependencies are what the server's HTTP handler is built from: the
// services, the built frontend, the data directory, the public hostname,
// and the upload size cap.
type Dependencies struct {
	Services       service.Services
	Static         fs.FS
	DataDir        string
	PublicHostname string
	// UploadMaxBytes is UPLOAD_MAX_BYTES as the command read it from the
	// environment; empty means the default cap.
	UploadMaxBytes string
}

// NewHTTPHandler returns the server's HTTP handler: every feature's routes
// and sockets on one router, behind the auth middleware when there is an
// auth service, with application origins and browser protection in front.
// Without the auth service, every caller is treated as an administrator.
func NewHTTPHandler(deps Dependencies) (http.Handler, error) {
	var auditLog coreaudit.Recorder = deps.Services.Audit
	agentAuthBindings := deps.Services.Harnesses.Bindings()
	var authRoutes routeRegistrar
	var middleware wrapper
	if deps.Services.Auth != nil {
		authRoutes = routeRegistrars{
			newAuthRoutes(deps.Services.Auth),
			newPreviewAccessRoutes(deps.Services.PreviewAccess),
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
		middleware = newAuthMiddleware(deps.Services.Auth).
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
	agentApplicationsHandler := newAgentApplicationRoutes(deps)
	shareHandler := newShareRoutes(deps)
	usageHandler := newUsageRoutes(deps)
	agentQuotaHandler := httphandlers.NewAgentQuotaHandler(deps.Services.HarnessQuota, deps.Services.Auth).WithAccountAccess(deps.Services.AccountAccess)

	// The launch route and application origins are served before the auth
	// middleware, so the handler gets the caller from Identify instead.
	var identify func(http.Handler) http.Handler
	if deps.Services.Auth != nil {
		identify = newAuthMiddleware(deps.Services.Auth).Identify
	}
	applicationsHandler := newApplicationRoutes(deps, identify)

	handler := newRouter(routes{
		Chats:        chatHandler,
		Projects:     newProjectRoutes(deps, applicationsHandler, usageHandler, shareHandler),
		Applications: applicationsHandler,
		Users:        newUserRoutes(deps),
		AgentAuth: httphandlers.NewAgentAuthHandler(
			agentAuthBindings,
			deps.Services.Auth,
			deps.Services.Harnesses,
		).WithAccountAccess(deps.Services.AccountAccess).WithAudit(auditLog),
		HarnessCapabilities: httphandlers.NewAgentCapabilitiesHandler(deps.Services.HarnessCapabilities),
		UserSettings:        newUserSettingsRoutes(deps),
		Audit:               coreaudit.NewHandler(deps.Services.Audit, coreaudit.HandlerConfig{AuthenticationDisabled: deps.Services.Auth == nil}),
		Push:                newPushRoutes(deps),
		EmailSettings:       newEmailRoutes(deps),
		Server:              newServerRoutes(deps),
		Skills:              httphandlers.NewSkillHandler(deps.Services.Skills),
		AgentApplications:   agentApplicationsHandler,
		Permissions: routeRegistrars{
			accesshandler.New(deps.Services.Permissions),
			httphandlers.NewPermissionAccountsHandler(deps.Services.AccountAccess),
		},
		Usage:          usageHandler,
		HarnessQuota:   agentQuotaHandler,
		WorkspaceFiles: workspaceFiles,
		ChatWS:         chatSocket,
		WorkspaceWS:    newWorkspaceSocket(deps),
		AgentAuthWS:    wstransport.NewAgentAuthSocket(agentAuthBindings).WithAccountAccess(deps.Services.AccountAccess),
		Auth:           authRoutes,
		Middleware:     middleware,
		Static:         coretransport.NewStaticHandler(deps.Static),
	})
	baseURL := "https://" + deps.PublicHostname
	if deps.Services.Auth != nil {
		baseURL = deps.Services.Auth.BaseURL()
	}
	return coremiddleware.NewBrowserProtection(baseURL).Wrap(applicationsHandler.WebHandler(handler)), nil
}
