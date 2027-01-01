// Package transport serves the harness module over HTTP and WebSocket: each
// provider's sign-in routes and status streams, the capability catalogs, the
// plan-limit readings, the skills a chat can select, and the provider
// accounts a permission can be assigned on.
package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/capability"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/options"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/skills"
)

// Handler serves the harness's HTTP routes. Each group of routes is its own
// type; Handler only builds them and mounts them together.
type Handler struct {
	options      *optionRoutes
	signIn       *signInRoutes
	capabilities *capabilityRoutes
	quota        *quotaRoutes
	resets       *limitResetRoutes
	skills       *skillRoutes
	accounts     *accountTargetRoutes
}

// Services are the harness services the routes call. A nil service answers
// its routes as unavailable, as each route group describes.
type Services struct {
	Options *options.Global
	// Bindings are the providers' sign-in bindings, in the catalog's order.
	Bindings []auth.Binding
	// Modules describes the configured harnesses for the sign-in catalog.
	Modules Modules
	// AccountAccess applies the permission policy to provider accounts.
	// Without it, every caller sees every account and its raw status.
	AccountAccess *accountaccess.Service
	// Capabilities lists the providers' capability catalogs.
	Capabilities Capabilities
	// Quota reports each provider account's last plan-limit reading.
	Quota Quota
	// Skills lists the skills a chat can select.
	Skills *skills.Catalog
}

// Modules describes the configured harnesses; module.Runtime is one.
type Modules interface {
	Descriptors() []module.Descriptor
}

// Capabilities lists the capability catalogs; capability.Service is one.
type Capabilities interface {
	List(context.Context, capability.ListQuery) ([]service.Capabilities, error)
}

// Quota reports each provider account's plan windows and limit resets, asking
// the providers again when its last answer is out of date, and uses a reset;
// quota.Service is one.
type Quota interface {
	Refresh(ctx context.Context)
	View() []quota.AccountView
	RefreshResets(ctx context.Context)
	Resets() []quota.AccountResets
	UseReset(ctx context.Context, provider service.ProviderID, accountID string, request service.LimitResetRequest) (service.LimitResetOutcome, error)
}

// Config says how the server authenticates.
type Config struct {
	// AuthenticationDisabled is set when the server runs without the auth
	// service: every caller is treated as an administrator.
	AuthenticationDisabled bool
	// SessionToken returns the token of the browser session a request
	// carries, from the auth module's session cookie, or "" when it
	// carries none. The capability and skill catalogs check a project's
	// access with it.
	SessionToken func(*http.Request) string
}

// New returns a Handler over services.
func New(services Services, config Config) *Handler {
	return &Handler{
		options:      &optionRoutes{options: services.Options},
		signIn:       newSignInRoutes(services.Bindings, services.Modules, services.AccountAccess, config),
		capabilities: &capabilityRoutes{catalog: services.Capabilities, config: config},
		quota:        &quotaRoutes{quota: services.Quota, accountAccess: services.AccountAccess, config: config},
		resets:       &limitResetRoutes{quota: services.Quota, config: config},
		skills:       &skillRoutes{skills: services.Skills, config: config},
		accounts:     &accountTargetRoutes{accounts: services.AccountAccess},
	}
}

// RegisterRoutes mounts every harness route on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	h.signIn.registerRoutes(mux)
	h.capabilities.registerRoutes(mux)
	h.quota.registerRoutes(mux)
	h.resets.registerRoutes(mux)
	h.skills.registerRoutes(mux)
	h.accounts.registerRoutes(mux)
	mux.HandleFunc("/api/harness-options/{provider}", h.options.handleOptions)
}

// requireSignedIn reports whether someone is signed in, answering 401 when
// nobody is. Every caller passes when authentication is off.
func (c Config) requireSignedIn(w http.ResponseWriter, r *http.Request) bool {
	if c.AuthenticationDisabled {
		return true
	}
	_, ok := coretransport.RequireCaller(w, r)
	return ok
}

// requireAdmin reports whether the caller is an administrator, answering
// 401 when nobody is signed in and 403 when the caller is not one. Every
// caller is one when authentication is off.
func (c Config) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if c.AuthenticationDisabled {
		return true
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return false
	}
	if !caller.IsAdmin {
		coretransport.SendErr(w, http.StatusForbidden, "admin only")
		return false
	}
	return true
}

// sessionToken returns the token of the browser session r carries, or "".
func (c Config) sessionToken(r *http.Request) string {
	if c.SessionToken == nil {
		return ""
	}
	return c.SessionToken(r)
}

// sendAccessError answers an error from the provider-account policy: 401
// when nobody was signed in to check, 403 for a denial, and 500 with the
// details kept in the server log otherwise.
func sendAccessError(w http.ResponseWriter, err error) {
	switch {
	case auth.IsAuthenticationRequired(err):
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
	case auth.IsPermissionDenied(err):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	default:
		// Policy and store failures can name files and internal state; keep
		// those details in the server log.
		log.Printf("permissions: %v", err)
		coretransport.SendErr(w, http.StatusInternalServerError, "internal server error")
	}
}

// readJSONBody decodes r's JSON body into v, reading at most
// harness.SignInBodyLimit bytes.
func readJSONBody(r *http.Request, v any) error {
	body := http.MaxBytesReader(nil, r.Body, harness.SignInBodyLimit)
	defer body.Close()
	if err := json.NewDecoder(body).Decode(v); err != nil {
		return fmt.Errorf("invalid json: %w", err)
	}
	return nil
}
