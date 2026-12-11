package app

import (
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/gorilla/websocket"
)

// routes are the handlers the router mounts. A nil one is skipped.
type routes struct {
	Chats               routeRegistrar
	Projects            routeRegistrar
	Applications        routeRegistrar
	Users               routeRegistrar
	AgentAuth           routeRegistrar
	HarnessCapabilities routeRegistrar
	UserSettings        routeRegistrar
	Push                routeRegistrar
	EmailSettings       routeRegistrar
	Server              routeRegistrar
	Skills              routeRegistrar
	AgentApplications   routeRegistrar
	WorkspaceFiles      routeRegistrar
	ChatWS              socketRegistrar
	WorkspaceWS         socketRegistrar
	AgentAuthWS         socketRegistrar
	Auth                routeRegistrar
	Middleware          wrapper
	Static              http.Handler
	Usage               routeRegistrar
	HarnessQuota        routeRegistrar
	Permissions         routeRegistrar
	Audit               routeRegistrar
}

// routeRegistrar mounts HTTP routes: every feature's transport Handler.
type routeRegistrar interface {
	RegisterRoutes(*http.ServeMux)
}

// socketRegistrar mounts WebSocket routes with the server's upgrader.
type socketRegistrar interface {
	RegisterRoutes(*http.ServeMux, websocket.Upgrader)
}

// wrapper wraps the router, as the auth middleware does.
type wrapper interface {
	Wrap(http.Handler) http.Handler
}

// routeRegistrars mounts several registrars' routes as one.
type routeRegistrars []routeRegistrar

// newRouter mounts every route on one mux, with the static frontend at /,
// and wraps it in the middleware when there is one.
func newRouter(handlers routes) http.Handler {
	mux := http.NewServeMux()

	register := func(handler routeRegistrar) {
		if handler != nil {
			handler.RegisterRoutes(mux)
		}
	}

	register(handlers.Chats)
	register(handlers.Projects)
	register(handlers.Applications)
	register(handlers.Users)
	register(handlers.AgentAuth)
	register(handlers.HarnessCapabilities)
	register(handlers.UserSettings)
	register(handlers.Push)
	register(handlers.EmailSettings)
	register(handlers.Server)
	register(handlers.Skills)
	register(handlers.AgentApplications)
	register(handlers.Usage)
	register(handlers.HarnessQuota)
	register(handlers.Permissions)
	register(handlers.Audit)
	register(handlers.WorkspaceFiles)

	upgrader := coretransport.NewUpgrader()
	if handlers.ChatWS != nil {
		handlers.ChatWS.RegisterRoutes(mux, upgrader)
	}
	if handlers.WorkspaceWS != nil {
		handlers.WorkspaceWS.RegisterRoutes(mux, upgrader)
	}
	if handlers.AgentAuthWS != nil {
		handlers.AgentAuthWS.RegisterRoutes(mux, upgrader)
	}
	if handlers.Auth != nil {
		handlers.Auth.RegisterRoutes(mux)
	}
	if handlers.Static != nil {
		mux.Handle("/", handlers.Static)
	}

	var handler http.Handler = mux
	if handlers.Middleware != nil {
		handler = handlers.Middleware.Wrap(handler)
	}
	return handler
}

// RegisterRoutes mounts every registrar's routes on mux.
func (r routeRegistrars) RegisterRoutes(mux *http.ServeMux) {
	for _, registrar := range r {
		registrar.RegisterRoutes(mux)
	}
}
