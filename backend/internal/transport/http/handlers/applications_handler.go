package httphandlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"syscall"

	serviceapplications "github.com/futrx-com/remote.futrx.com/internal/service/applications"
	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
)

// ApplicationsHandler serves the installable-apps API. Global routes
// (/api/applications/*) are admin-only because a global app is server-wide
// infrastructure. Per-project routes are delegated here by ProjectHandler,
// which has already enforced project membership.
type ApplicationsHandler struct {
	apps         *serviceapplications.Service
	auth         *serviceauth.Service
	projects     visibleProjects
	webHost      string
	webTransport http.RoundTripper
}

// WithWebHost enables manifest-defined project web origins.
func (h *ApplicationsHandler) WithWebHost(publicHost string) *ApplicationsHandler {
	h.webHost = publicHost
	return h
}

// NewApplicationsHandler builds the handler. apps may be nil when the server
// has no container runtime; routes then report the feature unavailable.
func NewApplicationsHandler(
	apps *serviceapplications.Service,
	auth *serviceauth.Service,
	projects visibleProjects,
) *ApplicationsHandler {
	return &ApplicationsHandler{apps: apps, auth: auth, projects: projects}
}

func (h *ApplicationsHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/applications", h.handleCollection)
	mux.HandleFunc("/api/applications/", h.handleResource)
	mux.HandleFunc("/apps/", h.serveWeb)
}

// installBody is the shared request shape for installing an app.
type installBody struct {
	ApplicationID string            `json:"applicationId"`
	Name          string            `json:"name"`
	Env           map[string]string `json:"env"`
	ExternalPort  int               `json:"externalPort"`
	BindAddress   string            `json:"bindAddress"`
}

type portBody struct {
	Port int `json:"port"`
}

// ---- global routes ---------------------------------------------------------

func (h *ApplicationsHandler) handleCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// List global instances (admin only).
		if !h.requireAdmin(w, r) {
			return
		}
		views, err := h.apps.ListGlobal(r.Context())
		if err != nil {
			sendAppError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, orEmpty(views))
	case http.MethodPost:
		if !h.requireAdmin(w, r) {
			return
		}
		h.install(w, r, serviceapplications.ScopeGlobal, "")
	default:
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *ApplicationsHandler) handleResource(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/applications/")
	if rest == "marketplace" || strings.HasPrefix(rest, "marketplace/") {
		if !h.requireAdmin(w, r) {
			return
		}
		if rest == "marketplace" && r.Method == http.MethodGet {
			listings, err := h.apps.Marketplace(r.Context())
			if err != nil {
				sendAppError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, listings)
			return
		}
		parts := strings.Split(rest, "/")
		if len(parts) == 3 && r.Method == http.MethodPost {
			email, _ := callerEmailFromRequest(r, h.auth)
			result, err := h.apps.ApplyMarketplace(r.Context(), parts[1], parts[2], email)
			if err != nil {
				sendAppError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, result)
			return
		}
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "unsupported marketplace operation")
		return
	}
	if rest == "installations" {
		if !h.requireAdmin(w, r) {
			return
		}
		h.handleInstallations(w, r, serviceapplications.ScopeGlobal, "")
		return
	}

	// /api/applications/ui lists the extensions this caller should load. It is
	// readable by any registered user because every user renders the UI of the
	// apps installed around them.
	if rest == "ui" {
		h.serveUIExtensions(w, r)
		return
	}

	// /api/applications/packages[/<id>] manages uploaded application packages.
	// It is checked before the instance parser below so "packages" can never be
	// read as an instance id.
	if rest == "packages" || strings.HasPrefix(rest, "packages/") {
		h.handlePackages(w, r, rest)
		return
	}

	// /api/applications/catalog/<applicationID>/ui/<path> serves the browser-side
	// extension an application ships. Same audience as the catalog it belongs to.
	if strings.HasPrefix(rest, "catalog/") {
		h.serveUIAsset(w, r, strings.TrimPrefix(rest, "catalog/"))
		return
	}

	// /api/applications/catalog is readable by any registered user, since the
	// project UI uses the same catalog.
	if rest == "catalog" {
		if r.Method != http.MethodGet {
			httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if !h.requireRegistered(w, r) {
			return
		}
		if h.apps == nil {
			httptransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
			return
		}
		httptransport.SendJSON(w, http.StatusOK, h.apps.Catalog())
		return
	}

	id, action := parseApplicationResource(rest)
	if id == "" {
		httptransport.SendErr(w, http.StatusBadRequest, "missing application id")
		return
	}

	// Calling a global instance's backend is the one thing on a global app that
	// is not administration: the backend is the server-side half of an
	// extension that renders for every signed-in user, so it is gated by the
	// application's own access level instead. Managing the app stays admin-only.
	if path, ok := isBackendPath(action); ok {
		if !h.requireRegistered(w, r) {
			return
		}
		if h.apps == nil {
			httptransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
			return
		}
		if !h.ensureGlobal(w, r, id) {
			return
		}
		h.serveBackend(w, r, id, path)
		return
	}

	// Everything else operates on a specific global instance: admin only.
	if !h.requireAdmin(w, r) {
		return
	}
	// Global instances only: reject ids that belong to a project.
	if !h.ensureGlobal(w, r, id) {
		return
	}
	h.instanceAction(w, r, id, action)
}

// ---- project routes (delegated by ProjectHandler) --------------------------

// HandleProject serves /api/projects/{projectID}/applications[/...]. The caller
// (ProjectHandler) has already verified project membership. parts is the
// project-path split: [projectID, "applications", "<rest>"].
func (h *ApplicationsHandler) HandleProject(w http.ResponseWriter, r *http.Request, projectID string, parts []string) {
	if h.apps == nil {
		httptransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return
	}
	sub := ""
	if len(parts) >= 3 {
		sub = parts[2]
	}
	if sub == "installations" {
		h.handleInstallations(w, r, serviceapplications.ScopeProject, projectID)
		return
	}
	if sub == "" {
		switch r.Method {
		case http.MethodGet:
			views, err := h.apps.ListProject(r.Context(), projectID)
			if err != nil {
				sendAppError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, orEmpty(views))
		case http.MethodPost:
			h.install(w, r, serviceapplications.ScopeProject, projectID)
		default:
			httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	id, action := parseApplicationResource(sub)
	if id == "" {
		httptransport.SendErr(w, http.StatusBadRequest, "missing application id")
		return
	}
	// Ownership guard: the instance must belong to this project so a member of
	// one project cannot control another project's app by guessing its id.
	if !h.ensureProject(w, r, id, projectID) {
		return
	}
	if path, ok := isBackendPath(action); ok {
		h.serveBackend(w, r, id, path)
		return
	}
	if path, ok := isSocketPath(action); ok {
		h.serveSocket(w, r, id, projectID, path)
		return
	}
	h.instanceAction(w, r, id, action)
}

// ---- shared install + lifecycle -------------------------------------------

func (h *ApplicationsHandler) install(w http.ResponseWriter, r *http.Request, scope serviceapplications.Scope, projectID string) {
	if h.apps == nil {
		httptransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return
	}
	var body installBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	view, err := h.apps.Install(r.Context(), serviceapplications.InstallRequest{
		ApplicationID: strings.TrimSpace(body.ApplicationID),
		Scope:         scope,
		ProjectID:     projectID,
		Name:          body.Name,
		Env:           body.Env,
		ExternalPort:  body.ExternalPort,
		BindAddress:   body.BindAddress,
	})
	if err != nil {
		sendAppError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusCreated, view)
}

// instanceAction dispatches start/stop/port and DELETE on a resolved instance.
func (h *ApplicationsHandler) instanceAction(w http.ResponseWriter, r *http.Request, id, action string) {
	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			view, ok, err := h.apps.Get(r.Context(), id)
			if err != nil {
				sendAppError(w, err)
				return
			}
			if !ok {
				httptransport.SendErr(w, http.StatusNotFound, "application not found")
				return
			}
			httptransport.SendJSON(w, http.StatusOK, view)
		case http.MethodDelete:
			if err := h.apps.Uninstall(r.Context(), id); err != nil {
				sendAppError(w, err)
				return
			}
			httptransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
		default:
			httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case "credentials":
		if r.Method != http.MethodGet {
			httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		creds, err := h.apps.Credentials(r.Context(), id)
		if err != nil {
			sendAppError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, creds)
	case "start":
		h.lifecycle(w, r, func() (serviceapplications.View, error) { return h.apps.Start(r.Context(), id) })
	case "stop":
		h.lifecycle(w, r, func() (serviceapplications.View, error) { return h.apps.Stop(r.Context(), id) })
	case "port":
		if r.Method != http.MethodPut {
			httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body portBody
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		view, err := h.apps.SetPort(r.Context(), id, body.Port)
		if err != nil {
			sendAppError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, view)
	default:
		httptransport.SendErr(w, http.StatusNotFound, "unknown action")
	}
}

func (h *ApplicationsHandler) lifecycle(w http.ResponseWriter, r *http.Request, fn func() (serviceapplications.View, error)) {
	if r.Method != http.MethodPost {
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	view, err := fn()
	if err != nil {
		sendAppError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, view)
}

// ---- guards ----------------------------------------------------------------

func (h *ApplicationsHandler) ensureGlobal(w http.ResponseWriter, r *http.Request, id string) bool {
	view, ok, err := h.apps.Get(r.Context(), id)
	if err != nil {
		sendAppError(w, err)
		return false
	}
	if !ok {
		httptransport.SendErr(w, http.StatusNotFound, "application not found")
		return false
	}
	if view.Scope != serviceapplications.ScopeGlobal {
		httptransport.SendErr(w, http.StatusNotFound, "application not found")
		return false
	}
	return true
}

func (h *ApplicationsHandler) ensureProject(w http.ResponseWriter, r *http.Request, id, projectID string) bool {
	view, ok, err := h.apps.Get(r.Context(), id)
	if err != nil {
		sendAppError(w, err)
		return false
	}
	if !ok || view.Scope != serviceapplications.ScopeProject || view.ProjectID != projectID {
		httptransport.SendErr(w, http.StatusNotFound, "application not found")
		return false
	}
	return true
}

func (h *ApplicationsHandler) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if h.apps == nil {
		httptransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return false
	}
	email, err := callerEmailFromRequest(r, h.auth)
	if err != nil || email == "" {
		httptransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return false
	}
	ok, _ := h.auth.IsAdmin(r.Context(), email)
	if !ok {
		httptransport.SendErr(w, http.StatusForbidden, "admin only")
		return false
	}
	return true
}

func (h *ApplicationsHandler) requireRegistered(w http.ResponseWriter, r *http.Request) bool {
	if h.auth == nil {
		return true
	}
	email, err := callerEmailFromRequest(r, h.auth)
	if err != nil || email == "" {
		httptransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return false
	}
	return true
}

// ---- helpers ---------------------------------------------------------------

func orEmpty[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

// parseApplicationResource splits the instance id from its optional action.
// Global and project routes deliberately share this parser so nested backend
// paths and id trimming cannot drift between the two URL shapes.
func parseApplicationResource(resource string) (id, action string) {
	id, action, _ = strings.Cut(resource, "/")
	return strings.TrimSpace(id), action
}

func sendAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, serviceapplications.ErrNotFound):
		httptransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, serviceapplications.ErrNoBackend):
		httptransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, serviceapplications.ErrPackageNotFound):
		httptransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, serviceapplications.ErrBackendAccess):
		httptransport.SendErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, serviceapplications.ErrAlreadyInstalled),
		errors.Is(err, serviceapplications.ErrInstallInProgress),
		errors.Is(err, serviceapplications.ErrInvalidState),
		errors.Is(err, serviceapplications.ErrNotRunning),
		errors.Is(err, serviceapplications.ErrPackageInUse),
		errors.Is(err, serviceapplications.ErrPackageReserved):
		httptransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, serviceapplications.ErrNotSupported),
		errors.Is(err, serviceapplications.ErrPackageInvalid):
		// The request is well formed and the caller is allowed to make it; the
		// application simply has nothing to apply it to — setting a port on an app
		// that binds none, say. That is the caller's mistake to see, not a
		// server fault.
		httptransport.SendErr(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		httptransport.SendErr(w, http.StatusInsufficientStorage, err.Error())
	case errors.Is(err, serviceapplications.ErrPackagesUnavailable):
		httptransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, serviceapplications.ErrUnknownApplication),
		errors.Is(err, serviceapplications.ErrScope),
		errors.Is(err, serviceapplications.ErrProjectneeded),
		errors.Is(err, serviceapplications.ErrRequiredEnv),
		errors.Is(err, serviceapplications.ErrInvalidEnv),
		errors.Is(err, serviceapplications.ErrPortRange):
		httptransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, serviceapplications.ErrUnavailable):
		httptransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	default:
		httptransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
