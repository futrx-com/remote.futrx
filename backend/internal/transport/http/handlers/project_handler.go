package httphandlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	permission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"

	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
)

type ProjectHandler struct {
	projects           *projectservice.Service
	users              *userservice.Service
	auth               *serviceauth.Service
	usage              ProjectUsage
	apps               ProjectApplications
	applications       *applicationsservice.Service
	shares             ProjectShares
	publicHostname     string
	projectHostPattern *regexp.Regexp
}

// ProjectShares serves share routes after project membership has been checked.
type ProjectShares interface {
	HandleProject(w http.ResponseWriter, r *http.Request, id projectservice.ID, email string, resource []string) error
}

// ProjectApplications serves a project's application routes once the
// project route has authorized the caller. The applications feature's
// transport.Handler implements it.
type ProjectApplications interface {
	HandleProject(w http.ResponseWriter, r *http.Request, projectID string, parts []string)
}

// ProjectUsage serves a project's usage summary once the project route has
// authorized the caller. The usage feature's transport.Handler implements it.
type ProjectUsage interface {
	HandleProjectSummary(w http.ResponseWriter, r *http.Request, projectID string)
}

// NewProjectHandler builds the handler. apps may be nil, which leaves the
// per-project application routes reporting the feature unavailable.
func NewProjectHandler(
	projects *projectservice.Service,
	users *userservice.Service,
	auth *serviceauth.Service,
	publicHostname string,
	apps ProjectApplications,
) *ProjectHandler {
	publicHostname = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(publicHostname)), ".")
	escapedHostname := regexp.QuoteMeta(publicHostname)
	return &ProjectHandler{
		projects:       projects,
		users:          users,
		auth:           auth,
		apps:           apps,
		publicHostname: publicHostname,
		projectHostPattern: regexp.MustCompile(
			`^([a-z0-9][a-z0-9-]*)--(\d{4,5})\.dev\.` + escapedHostname + `$`,
		),
	}
}

// WithUsage attaches the usage handler so /api/projects/{id}/usage can be
// served from the existing project route, which already resolves the project
// and authorizes the caller.
func (h *ProjectHandler) WithUsage(usage ProjectUsage) *ProjectHandler {
	h.usage = usage
	return h
}

// WithApplications lets certificate requests for application web origins be
// admitted for running installations. Without it they are refused.
func (h *ProjectHandler) WithApplications(applications *applicationsservice.Service) *ProjectHandler {
	h.applications = applications
	return h
}

// WithShares enables the public preview link routes under
// /api/projects/{id}/shares. Without it those routes report 503.
func (h *ProjectHandler) WithShares(shares ProjectShares) *ProjectHandler {
	h.shares = shares
	return h
}

func (h *ProjectHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/projects", h.HandleCollection)
	mux.HandleFunc("/api/projects/reorder", h.HandleReorder)
	mux.HandleFunc("/api/projects/", h.HandleResource)
	mux.HandleFunc("/internal/tls-ask", h.HandleTLSAsk)
}

func (h *ProjectHandler) HandleCollection(w http.ResponseWriter, r *http.Request) {
	email, isAdmin, err := h.caller(r)
	if err != nil {
		// Auth middleware already gated /api/* — if we still fail here the
		// session must have been torn down between checks. Treat as 401.
		httptransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return
	}

	switch r.Method {
	case http.MethodGet:
		metas, err := h.projects.ListVisible(r.Context(), email, isAdmin)
		if err != nil {
			sendProjectError(w, err)
			return
		}
		if metas == nil {
			metas = []projectservice.Meta{}
		}
		httptransport.SendJSON(w, http.StatusOK, metas)

	case http.MethodPost:
		var body projectservice.CreateInput
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		m, err := h.projects.Create(r.Context(), body, email)
		if err != nil {
			sendProjectError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusCreated, m)

	default:
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *ProjectHandler) HandleReorder(w http.ResponseWriter, r *http.Request) {
	email, isAdmin, err := h.caller(r)
	if err != nil {
		httptransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if r.Method != http.MethodPost {
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	ids := make([]projectservice.ID, 0, len(body.IDs))
	for _, rawID := range body.IDs {
		id := projectservice.ID(strings.TrimSpace(rawID))
		if !projectservice.ValidID(id) {
			httptransport.SendErr(w, http.StatusBadRequest, "invalid project id")
			return
		}
		allowed, err := h.allowed(r.Context(), id, email, isAdmin)
		if err != nil {
			sendProjectError(w, err)
			return
		}
		if !allowed {
			httptransport.SendErr(w, http.StatusForbidden, "not a member of this project")
			return
		}
		ids = append(ids, id)
	}
	metas, err := h.projects.Reorder(r.Context(), ids)
	if err != nil {
		sendProjectError(w, err)
		return
	}
	if metas == nil {
		metas = []projectservice.Meta{}
	}
	httptransport.SendJSON(w, http.StatusOK, metas)
}

func (h *ProjectHandler) HandleResource(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/projects/")
	parts := strings.SplitN(rest, "/", 3)
	id := projectservice.ID(parts[0])
	if id == "" {
		httptransport.SendErr(w, http.StatusBadRequest, "missing id")
		return
	}

	email, isAdmin, err := h.caller(r)
	if err != nil {
		httptransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return
	}

	// Every /api/projects/{id}/... route requires either admin OR project
	// membership. Resolve once and short-circuit.
	allowed, err := h.allowed(r.Context(), id, email, isAdmin)
	if err != nil {
		sendProjectError(w, err)
		return
	}
	if !allowed {
		httptransport.SendErr(w, http.StatusForbidden, "not a member of this project")
		return
	}

	if len(parts) >= 2 && parts[1] == "secrets" {
		h.handleSecrets(w, r, id, parts)
		return
	}

	if len(parts) >= 2 && parts[1] == "access" {
		h.handleAccess(w, r, id, parts, isAdmin)
		return
	}

	if len(parts) >= 2 && parts[1] == "usage" {
		if h.usage == nil {
			httptransport.SendErr(w, http.StatusServiceUnavailable, "usage ledger unavailable")
			return
		}
		h.usage.HandleProjectSummary(w, r, string(id))
		return
	}
	if len(parts) >= 2 && parts[1] == projectshare.RouteSegment {
		if h.shares == nil {
			httptransport.SendErr(w, http.StatusServiceUnavailable, projectshare.ErrUnavailable.Error())
			return
		}
		if err := h.shares.HandleProject(w, r, id, email, parts[2:]); err != nil {
			sendProjectError(w, err)
		}
		return
	}

	if len(parts) >= 2 && parts[1] == "applications" {
		if h.apps == nil {
			httptransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
			return
		}
		h.apps.HandleProject(w, r, string(id), parts)
		return
	}

	if len(parts) >= 2 && parts[1] != "" {
		switch parts[1] {
		case "start":
			if r.Method != http.MethodPost {
				httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			m, err := h.projects.Start(r.Context(), id)
			if err != nil {
				sendProjectError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, m)
		case "stop":
			if r.Method != http.MethodPost {
				httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			m, err := h.projects.Stop(r.Context(), id)
			if err != nil {
				sendProjectError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, m)
		case "restart":
			if r.Method != http.MethodPost {
				httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			m, err := h.projects.Restart(r.Context(), id)
			if err != nil {
				sendProjectError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, m)
		case "repair-network":
			if r.Method != http.MethodPost {
				httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			info, err := h.projects.RepairNetwork(r.Context(), id)
			if err != nil {
				sendProjectError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, info)
		case "container":
			if r.Method != http.MethodGet {
				httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			info, err := h.projects.InspectContainer(r.Context(), id)
			if err != nil {
				sendProjectError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, info)
		case "limits":
			if r.Method != http.MethodPut {
				httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			if !isAdmin {
				httptransport.SendErr(w, http.StatusForbidden, "admin only")
				return
			}
			var body projectservice.ContainerLimits
			if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
				httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			info, err := h.projects.SetContainerLimits(r.Context(), id, body)
			if err != nil {
				sendProjectError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, info)
		case "apps":
			if r.Method != http.MethodGet {
				httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			apps, err := h.projects.ListContainerApps(r.Context(), id)
			if err != nil {
				sendProjectError(w, err)
				return
			}
			if apps == nil {
				apps = []projectservice.ContainerApp{}
			}
			httptransport.SendJSON(w, http.StatusOK, apps)
		default:
			httptransport.SendErr(w, http.StatusNotFound, "unknown action")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		m, err := h.projects.Get(r.Context(), id)
		if err != nil {
			sendProjectError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, m)

	case http.MethodPatch:
		var body projectservice.UpdateInput
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		m, err := h.projects.Update(r.Context(), id, body)
		if err != nil {
			sendProjectError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, m)

	case http.MethodDelete:
		if !isAdmin {
			httptransport.SendErr(w, http.StatusForbidden, "admin only")
			return
		}
		if err := h.projects.Delete(r.Context(), id); err != nil {
			sendProjectError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})

	default:
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// HandleTLSAsk admits certificates for existing project previews and running
// project web installations.
func (h *ProjectHandler) HandleTLSAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	if domain == "" {
		http.Error(w, "missing domain", http.StatusBadRequest)
		return
	}
	if httptransport.IsApplicationHost(domain, h.publicHostname) {
		if h.applications == nil {
			http.NotFound(w, r)
			return
		}
		// Named hosts get on-demand certificates like previews: admit only the
		// canonical host of a running installation.
		if label, slug, named := httptransport.ApplicationProject(domain, h.publicHostname); named {
			project, err := h.projects.GetBySlug(r.Context(), slug)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			target, available, err := h.applications.ProjectWebTargetBySubdomain(r.Context(), string(project.ID), label)
			if err != nil || !available ||
				!httptransport.MatchesApplicationHost(domain, project.Slug, target.Subdomain, h.publicHostname) {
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
		if err != nil || port < configconstants.ProjectPreviewMinPort || port > configconstants.ProjectPreviewMaxPort {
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

func (h *ProjectHandler) handleSecrets(w http.ResponseWriter, r *http.Request, id projectservice.ID, parts []string) {
	// /api/projects/{id}/secrets[/{key}]
	if len(parts) == 2 {
		if r.Method != http.MethodGet {
			httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		secrets, err := h.projects.ListSecrets(r.Context(), id)
		if err != nil {
			sendProjectError(w, err)
			return
		}
		if secrets == nil {
			secrets = []projectservice.Secret{}
		}
		httptransport.SendJSON(w, http.StatusOK, secrets)
		return
	}

	key := parts[2]
	if key == "" {
		httptransport.SendErr(w, http.StatusBadRequest, "missing secret key")
		return
	}

	switch r.Method {
	case http.MethodPut:
		var body struct {
			Value string `json:"value"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		s, err := h.projects.SetSecret(r.Context(), id, key, body.Value)
		if err != nil {
			sendProjectError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, s)
	case http.MethodDelete:
		if err := h.projects.DeleteSecret(r.Context(), id, key); err != nil {
			sendProjectError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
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
func (h *ProjectHandler) handleAccess(
	w http.ResponseWriter,
	r *http.Request,
	id projectservice.ID,
	parts []string,
	isAdmin bool,
) {
	// /api/projects/{id}/access
	if len(parts) == 2 {
		switch r.Method {
		case http.MethodGet:
			list, err := h.projects.ListAccess(r.Context(), id)
			if err != nil {
				sendProjectError(w, err)
				return
			}
			if list == nil {
				list = []string{}
			}
			httptransport.SendJSON(w, http.StatusOK, list)
			return
		case http.MethodPost:
			var body struct {
				Email string `json:"email"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
				httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			email := strings.ToLower(strings.TrimSpace(body.Email))
			if email == "" {
				httptransport.SendErr(w, http.StatusBadRequest, "missing email")
				return
			}
			// Only registered users can be added to a project's access list.
			if h.users != nil {
				registered, err := h.users.IsRegistered(r.Context(), email)
				if err != nil {
					sendProjectError(w, err)
					return
				}
				if !registered {
					httptransport.SendErr(w, http.StatusNotFound, "user not registered - add them in the users panel first")
					return
				}
			}
			if err := h.projects.AddAccess(r.Context(), id, email); err != nil {
				sendProjectError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, map[string]string{"email": email})
			return
		default:
			httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
	}

	// /api/projects/{id}/access/{email}
	if r.Method != http.MethodDelete {
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	emailRaw := parts[2]
	if emailRaw == "" {
		httptransport.SendErr(w, http.StatusBadRequest, "missing email")
		return
	}
	email, err := url.PathUnescape(emailRaw)
	if err != nil {
		httptransport.SendErr(w, http.StatusBadRequest, "invalid email path")
		return
	}
	email = strings.ToLower(strings.TrimSpace(email))

	// Guardrail: non-admins can't remove the last member.
	if !isAdmin {
		members, err := h.projects.ListAccess(r.Context(), id)
		if err != nil {
			sendProjectError(w, err)
			return
		}
		if len(members) <= 1 {
			httptransport.SendErr(w, http.StatusConflict, "cannot remove the last member - ask an admin")
			return
		}
	}
	if err := h.projects.RemoveAccess(r.Context(), id, email); err != nil {
		sendProjectError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// caller is a thin wrapper around callerStateFromRequest local to this
// handler, since the auth field is required for every route here.
func (h *ProjectHandler) caller(r *http.Request) (string, bool, error) {
	if h.auth == nil {
		return "", true, nil
	}
	return callerStateFromRequest(r.Context(), r, h.auth)
}

// allowed returns true if the caller can act on this project at all. Admins
// are always allowed. Members are allowed when their email is in the
// project's access list.
func (h *ProjectHandler) allowed(ctx context.Context, id projectservice.ID, email string, isAdmin bool) (bool, error) {
	if isAdmin {
		return true, nil
	}
	// Pre-flight: project must exist (so we return 404 vs 403 correctly).
	if _, err := h.projects.Get(ctx, id); err != nil {
		return false, err
	}
	if email == "" {
		return false, nil
	}
	return h.projects.HasAccess(ctx, id, email)
}

func sendProjectError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, permission.ErrDenied), errors.Is(err, permission.ErrActorRequired):
		httptransport.SendErr(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, project.ErrNameRequired),
		errors.Is(err, project.ErrReservedNameSeparator),
		errors.Is(err, project.ErrInvalidID),
		errors.Is(err, project.ErrInvalidSecretKey),
		errors.Is(err, project.ErrInvalidLimits):
		httptransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, project.ErrSecretsUnavailable):
		httptransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, project.ErrNameAlreadyExists):
		httptransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, project.ErrNotFound):
		httptransport.SendErr(w, http.StatusNotFound, "project not found")
	case errors.Is(err, project.ErrInsufficientStorage):
		httptransport.SendErr(w, http.StatusInsufficientStorage, err.Error())
	default:
		httptransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
