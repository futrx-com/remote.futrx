package transport

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

// Handler serves project management and delegates authorized project subroutes.
type Handler struct {
	projects           *service.Service
	config             Config
	publicHostname     string
	projectHostPattern *regexp.Regexp
	subroutes          map[string]subroute
}

// Config supplies the public domain, caller mode, and the child resources
// other modules serve under a project.
type Config struct {
	PublicHostname         string
	AuthenticationDisabled bool
	Members                service.RegisteredUsers
	// Usage serves /api/projects/{id}/usage. Without it the route answers 503.
	Usage UsageRoute
	// Applications serves /api/projects/{id}/applications/... Without it the
	// route answers 503.
	Applications ApplicationsRoute
	// Shares serves /api/projects/{id}/shares/... Without it the route
	// answers 503.
	Shares SharesRoute
	// Vault serves /api/projects/{id}/vault/... Without it the route answers
	// 503.
	Vault VaultRoute
	// ApplicationSubdomain resolves an application's web label within a
	// project for certificate admission and application hosts. Without it no
	// application host is admitted.
	ApplicationSubdomain func(context.Context, string, string) (string, bool, error)
}

// UsageRoute serves a project's usage ledger.
type UsageRoute interface {
	HandleProjectSummary(w http.ResponseWriter, r *http.Request, projectID string)
}

// ApplicationsRoute serves a project's application management.
type ApplicationsRoute interface {
	HandleProject(w http.ResponseWriter, r *http.Request, projectID string, parts []string)
}

// SharesRoute serves a project's public preview links.
type SharesRoute interface {
	HandleProject(w http.ResponseWriter, r *http.Request, id project.ID, email string, parts []string) error
}

// VaultRoute serves a project's protected secrets.
type VaultRoute interface {
	HandleProject(w http.ResponseWriter, r *http.Request, id project.ID, email string, parts []string) error
}

// subroute serves a child resource after the parent has checked project access.
type subroute func(w http.ResponseWriter, r *http.Request, id project.ID, email string, parts []string) error

// New binds project management to its public domain and child resources.
func New(projects *service.Service, config Config) *Handler {
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(config.PublicHostname)), ".")
	h := &Handler{
		projects:           projects,
		config:             config,
		publicHostname:     host,
		projectHostPattern: regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)--(\d{4,5})\.dev\.` + regexp.QuoteMeta(host) + `$`),
	}
	h.subroutes = map[string]subroute{
		project.UsageRouteSegment:        h.usage,
		project.ApplicationsRouteSegment: h.applications,
		project.SharesRouteSegment:       h.shares,
		project.VaultRouteSegment:        h.vault,
	}
	return h
}

// RegisterRoutes mounts the project collection, resources, and certificate admission endpoint.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(project.CollectionRoute, h.HandleCollection)
	mux.HandleFunc(project.ReorderRoute, h.HandleReorder)
	mux.HandleFunc(project.ResourceRoute, h.HandleResource)
	mux.HandleFunc(project.TLSAskRoute, h.HandleTLSAsk)
}

// HandleCollection lists visible projects or creates a project for the caller.
func (h *Handler) HandleCollection(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.caller(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		metas, err := h.projects.ListVisible(r.Context(), caller.Email, caller.IsAdmin)
		if err != nil {
			SendError(w, err)
			return
		}
		if metas == nil {
			metas = []project.Meta{}
		}
		coretransport.SendJSON(w, http.StatusOK, metas)

	case http.MethodPost:
		var body service.CreateInput
		if err := coretransport.DecodeJSON(r, project.RequestBodyLimit, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		m, err := h.projects.Create(r.Context(), body, caller.Email)
		if err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusCreated, m)

	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// HandleReorder checks access to every requested project before changing its order.
func (h *Handler) HandleReorder(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.caller(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := coretransport.DecodeJSON(r, project.RequestBodyLimit, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	ids := make([]project.ID, 0, len(body.IDs))
	for _, rawID := range body.IDs {
		id := project.ID(strings.TrimSpace(rawID))
		if !project.ValidID(id) {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid project id")
			return
		}
		if err := h.projects.AuthorizeResource(r.Context(), id, caller); err != nil {
			SendError(w, err)
			return
		}
		ids = append(ids, id)
	}
	metas, err := h.projects.Reorder(r.Context(), ids)
	if err != nil {
		SendError(w, err)
		return
	}
	if metas == nil {
		metas = []project.Meta{}
	}
	coretransport.SendJSON(w, http.StatusOK, metas)
}

// HandleResource dispatches operations on a single authorized project.
func (h *Handler) HandleResource(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, project.ResourceRoute)
	parts := strings.SplitN(rest, "/", 3)
	id := project.ID(parts[0])
	if id == "" {
		coretransport.SendErr(w, http.StatusBadRequest, "missing id")
		return
	}

	caller, ok := h.caller(w, r)
	if !ok {
		return
	}

	// Every /api/projects/{id}/... route requires either admin OR project
	// membership. Resolve once and short-circuit.
	if err := h.projects.AuthorizeResource(r.Context(), id, caller); err != nil {
		SendError(w, err)
		return
	}

	if len(parts) >= 2 && parts[1] == "secrets" {
		h.handleSecrets(w, r, id, parts)
		return
	}

	if len(parts) >= 2 && parts[1] == "access" {
		h.handleAccess(w, r, id, parts, caller)
		return
	}

	if len(parts) >= 2 {
		if handle := h.subroutes[parts[1]]; handle != nil {
			if err := handle(w, r, id, caller.Email, parts); err != nil {
				SendError(w, err)
			}
			return
		}
	}

	if len(parts) >= 2 && parts[1] != "" {
		switch parts[1] {
		case "start":
			if r.Method != http.MethodPost {
				coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			m, err := h.projects.Start(r.Context(), id)
			if err != nil {
				SendError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, m)
		case "stop":
			if r.Method != http.MethodPost {
				coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			m, err := h.projects.Stop(r.Context(), id)
			if err != nil {
				SendError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, m)
		case "restart":
			if r.Method != http.MethodPost {
				coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			m, err := h.projects.Restart(r.Context(), id)
			if err != nil {
				SendError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, m)
		case "repair-network":
			if r.Method != http.MethodPost {
				coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			info, err := h.projects.RepairNetwork(r.Context(), id)
			if err != nil {
				SendError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, info)
		case "container":
			if r.Method != http.MethodGet {
				coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			info, err := h.projects.InspectContainer(r.Context(), id)
			if err != nil {
				SendError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, info)
		case "limits":
			if r.Method != http.MethodPut {
				coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			if err := service.RequireAdmin(caller); err != nil {
				SendError(w, err)
				return
			}
			var body project.ContainerLimits
			if err := coretransport.DecodeJSON(r, project.RequestBodyLimit, &body); err != nil {
				coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			info, err := h.projects.SetContainerLimits(r.Context(), id, body)
			if err != nil {
				SendError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, info)
		case "apps":
			if r.Method != http.MethodGet {
				coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			apps, err := h.projects.ListContainerApps(r.Context(), id)
			if err != nil {
				SendError(w, err)
				return
			}
			if apps == nil {
				apps = []service.ContainerApp{}
			}
			coretransport.SendJSON(w, http.StatusOK, apps)
		default:
			coretransport.SendErr(w, http.StatusNotFound, "unknown action")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		m, err := h.projects.Get(r.Context(), id)
		if err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, m)

	case http.MethodPatch:
		var body service.UpdateInput
		if err := coretransport.DecodeJSON(r, project.RequestBodyLimit, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		m, err := h.projects.Update(r.Context(), id, body)
		if err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, m)

	case http.MethodDelete:
		if err := service.RequireAdmin(caller); err != nil {
			SendError(w, err)
			return
		}
		if err := h.projects.Delete(r.Context(), id); err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})

	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// HandleTLSAsk admits certificates for existing project previews and running
// project web installations.
func (h *Handler) HandleTLSAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	if domain == "" {
		http.Error(w, "missing domain", http.StatusBadRequest)
		return
	}
	if coretransport.IsApplicationHost(domain, h.publicHostname) {
		if h.config.ApplicationSubdomain == nil {
			http.NotFound(w, r)
			return
		}
		// Named hosts get on-demand certificates like previews: admit only the
		// canonical host of a running installation.
		if label, slug, named := coretransport.ApplicationProject(domain, h.publicHostname); named {
			project, err := h.projects.GetBySlug(r.Context(), slug)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			target, available, err := h.config.ApplicationSubdomain(r.Context(), string(project.ID), label)
			if err != nil || !available ||
				!coretransport.MatchesApplicationHost(domain, project.Slug, target, h.publicHostname) {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
		return
	}
	var slug string
	if mm := h.projectHostPattern.FindStringSubmatch(domain); mm != nil {
		slug = mm[1]
		port, err := strconv.Atoi(mm[2])
		if err != nil || port < project.PreviewMinPort || port > project.PreviewMaxPort {
			http.Error(w, "port out of range", http.StatusNotFound)
			return
		}
	} else {
		http.Error(w, "host not a recognized project domain", http.StatusNotFound)
		return
	}

	if _, err := h.projects.GetBySlug(r.Context(), slug); err != nil {
		http.Error(w, "no such project", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// handleSecrets lists, sets, or deletes environment variables for an authorized project.
func (h *Handler) handleSecrets(w http.ResponseWriter, r *http.Request, id project.ID, parts []string) {
	// /api/projects/{id}/secrets[/{key}]
	if len(parts) == 2 {
		if r.Method != http.MethodGet {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		secrets, err := h.projects.ListSecrets(r.Context(), id)
		if err != nil {
			SendError(w, err)
			return
		}
		if secrets == nil {
			secrets = []project.Secret{}
		}
		coretransport.SendJSON(w, http.StatusOK, secrets)
		return
	}

	key := parts[2]
	if key == "" {
		coretransport.SendErr(w, http.StatusBadRequest, "missing secret key")
		return
	}

	switch r.Method {
	case http.MethodPut:
		var body struct {
			Value string `json:"value"`
		}
		if err := coretransport.DecodeJSON(r, project.RequestBodyLimit, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		s, err := h.projects.SetSecret(r.Context(), id, key, body.Value)
		if err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, s)
	case http.MethodDelete:
		if err := h.projects.DeleteSecret(r.Context(), id, key); err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleAccess handles /api/projects/{id}/access[/{email}]. Any project
// member (admin or not) may list and edit the access list, with a guardrail:
// non-admins may not remove the last member of a project (which would
// orphan it from everyone but admins).
//
// Who is making the change is carried on the request context by the auth
// middleware and recorded by the project service, so it is not a parameter
// here.
func (h *Handler) handleAccess(
	w http.ResponseWriter,
	r *http.Request,
	id project.ID,
	parts []string,
	caller service.Caller,
) {
	// /api/projects/{id}/access
	if len(parts) == 2 {
		switch r.Method {
		case http.MethodGet:
			list, err := h.projects.ListAccess(r.Context(), id)
			if err != nil {
				SendError(w, err)
				return
			}
			if list == nil {
				list = []string{}
			}
			coretransport.SendJSON(w, http.StatusOK, list)
			return
		case http.MethodPost:
			var body struct {
				Email string `json:"email"`
			}
			if err := coretransport.DecodeJSON(r, project.RequestBodyLimit, &body); err != nil {
				coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			email := strings.ToLower(strings.TrimSpace(body.Email))
			if email == "" {
				coretransport.SendErr(w, http.StatusBadRequest, "missing email")
				return
			}
			if err := h.projects.AddMember(r.Context(), id, email, h.config.Members); err != nil {
				SendError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, map[string]string{"email": email})
			return
		default:
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
	}

	// /api/projects/{id}/access/{email}
	if r.Method != http.MethodDelete {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	emailRaw := parts[2]
	if emailRaw == "" {
		coretransport.SendErr(w, http.StatusBadRequest, "missing email")
		return
	}
	email, err := url.PathUnescape(emailRaw)
	if err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid email path")
		return
	}
	email = strings.ToLower(strings.TrimSpace(email))

	if err := h.projects.RemoveMember(r.Context(), id, email, caller); err != nil {
		SendError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// caller resolves the middleware identity or the server's explicitly unauthenticated mode.
func (h *Handler) caller(w http.ResponseWriter, r *http.Request) (service.Caller, bool) {
	if h.config.AuthenticationDisabled {
		return service.Caller{IsAdmin: true}, true
	}
	return coretransport.RequireCaller(w, r)
}

// SendError writes the project API response for a service error.
func SendError(w http.ResponseWriter, err error) {
	switch {
	case service.IsPermissionDenied(err):
		coretransport.SendErr(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, project.ErrNotMember), errors.Is(err, project.ErrAdminOnly):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, project.ErrUnregisteredMember):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, project.ErrLastMember):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, project.ErrNameRequired),
		errors.Is(err, project.ErrReservedNameSeparator),
		errors.Is(err, project.ErrInvalidID),
		errors.Is(err, project.ErrInvalidSecretKey),
		errors.Is(err, project.ErrInvalidLimits):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, project.ErrSecretsUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, project.ErrNameAlreadyExists), errors.Is(err, project.ErrSecretProtected):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, project.ErrNotFound):
		coretransport.SendErr(w, http.StatusNotFound, "project not found")
	case errors.Is(err, project.ErrInsufficientStorage):
		coretransport.SendErr(w, http.StatusInsufficientStorage, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}

// usage serves the project's usage ledger.
func (h *Handler) usage(w http.ResponseWriter, r *http.Request, id project.ID, _ string, _ []string) error {
	if h.config.Usage == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "usage ledger unavailable")
		return nil
	}
	h.config.Usage.HandleProjectSummary(w, r, string(id))
	return nil
}

// applications delegates project application management.
func (h *Handler) applications(w http.ResponseWriter, r *http.Request, id project.ID, _ string, parts []string) error {
	if h.config.Applications == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return nil
	}
	h.config.Applications.HandleProject(w, r, string(id), parts)
	return nil
}

// shares delegates public preview link management.
func (h *Handler) shares(w http.ResponseWriter, r *http.Request, id project.ID, email string, parts []string) error {
	if h.config.Shares == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, project.ErrSharesUnavailable.Error())
		return nil
	}
	return h.config.Shares.HandleProject(w, r, id, email, parts[2:])
}

// vault delegates the management of protected secrets.
func (h *Handler) vault(w http.ResponseWriter, r *http.Request, id project.ID, email string, parts []string) error {
	if h.config.Vault == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "protected secrets unavailable")
		return nil
	}
	return h.config.Vault.HandleProject(w, r, id, email, parts[2:])
}
