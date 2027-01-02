// Package transport is the installable applications module's HTTP API: the
// global and per-project applications routes, the backend, socket, and UI
// extension routes they lead to, the agent tool API, and the web origins of
// project applications.
package transport

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"syscall"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// Handler serves the installable-apps API. Global routes
// (/api/applications/*) are admin-only because a global app is server-wide
// infrastructure. Per-project routes are delegated here by the project
// handler, which has already enforced project membership. The handler works
// out who is calling, reads the request, and asks the service, which decides
// what the caller may do.
type Handler struct {
	service *service.Service
	backend *backendProxy
	ui      *uiRoutes
	socket  *socketRelay
	web     *webGateway
}

// installBody is the shared request shape for installing an app.
type installBody struct {
	ApplicationID string            `json:"applicationId"`
	Name          string            `json:"name"`
	Env           map[string]string `json:"env"`
	ExternalPort  int               `json:"externalPort"`
	BindAddress   string            `json:"bindAddress"`
}

// portBody is the PUT .../port request body.
type portBody struct {
	Port int `json:"port"`
}

// New builds the handler. svc may be nil when the server has no container
// runtime; routes then report the module unavailable.
func New(svc *service.Service) *Handler {
	backend := &backendProxy{service: svc}
	web := &webGateway{service: svc, backend: backend}
	return &Handler{
		service: svc,
		backend: backend,
		ui:      &uiRoutes{service: svc},
		socket:  &socketRelay{service: svc, web: web},
		web:     web,
	}
}

// WithWeb enables manifest-defined project web origins.
func (h *Handler) WithWeb(config WebConfig) *Handler {
	h.web.config = config
	return h
}

// RegisterRoutes mounts the applications routes and the launch route on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(applications.CollectionRoute, h.handleCollection)
	mux.HandleFunc(applications.ResourceRoute, h.handleResource)
	mux.HandleFunc(applications.LaunchRoute, h.web.serveLaunch)
}

// WebHandler dispatches by Host before platform path routing. Even /api/,
// /auth/, and /internal/ on an app origin can only reach that app's upstream.
func (h *Handler) WebHandler(platform http.Handler) http.Handler {
	return h.web.handler(platform)
}

// HandleProject serves /api/projects/{projectID}/applications[/...]. The caller
// (the project handler) has already verified project membership. parts is the
// project-path split: [projectID, "applications", "<rest>"].
func (h *Handler) HandleProject(w http.ResponseWriter, r *http.Request, projectID string, parts []string) {
	if h.service == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return
	}
	sub := ""
	if len(parts) >= 3 {
		sub = parts[2]
	}
	if sub == "installations" {
		h.handleInstallations(w, r, applications.ScopeProject, projectID)
		return
	}
	if sub == "" {
		switch r.Method {
		case http.MethodGet:
			views, err := h.service.ListProject(r.Context(), projectID)
			if err != nil {
				sendAppError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, orEmpty(views))
		case http.MethodPost:
			h.install(w, r, applications.ScopeProject, projectID)
		default:
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	id, action := parseApplicationResource(sub)
	if id == "" {
		coretransport.SendErr(w, http.StatusBadRequest, "missing application id")
		return
	}
	// Ownership guard: the instance must belong to this project so a member of
	// one project cannot control another project's app by guessing its id.
	if !h.ensureProject(w, r, id, projectID) {
		return
	}
	if path, ok := isBackendPath(action); ok {
		h.backend.serve(w, r, id, path)
		return
	}
	if path, ok := isSocketPath(action); ok {
		h.socket.serve(w, r, id, projectID, path)
		return
	}
	h.instanceAction(w, r, id, action)
}

// ---- global routes ---------------------------------------------------------

// handleCollection lists (GET) and installs (POST) global applications.
func (h *Handler) handleCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// List global instances (admin only).
		if !h.requireAdmin(w, r) {
			return
		}
		views, err := h.service.ListGlobal(r.Context())
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, orEmpty(views))
	case http.MethodPost:
		if !h.requireAdmin(w, r) {
			return
		}
		h.install(w, r, applications.ScopeGlobal, "")
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleResource serves every route under /api/applications/.
func (h *Handler) handleResource(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, applications.ResourceRoute)
	if rest == "developer" || rest == "developer/upload" {
		h.handleDeveloper(w, r, rest)
		return
	}
	if rest == "marketplace" || strings.HasPrefix(rest, "marketplace/") {
		h.handleMarketplace(w, r, rest)
		return
	}
	if rest == "installations" {
		if !h.requireAdmin(w, r) {
			return
		}
		h.handleInstallations(w, r, applications.ScopeGlobal, "")
		return
	}

	// /api/applications/ui lists the extensions this caller should load. It is
	// readable by any registered user because every user renders the UI of the
	// apps installed around them.
	if rest == "ui" {
		h.ui.serveExtensions(w, r)
		return
	}

	// Match package listing and removal before parsing instance routes so
	// packages can never be mistaken for an instance ID.
	if rest == "packages" || strings.HasPrefix(rest, "packages/") {
		h.handlePackages(w, r, rest)
		return
	}

	// /api/applications/catalog/<applicationID>/ui/<path> serves the browser-side
	// extension an application ships. Same audience as the catalog it belongs to.
	if strings.HasPrefix(rest, "catalog/") {
		h.ui.serveAsset(w, r, strings.TrimPrefix(rest, "catalog/"))
		return
	}

	// /api/applications/catalog is readable by any registered user, since the
	// project UI uses the same catalog.
	if rest == "catalog" {
		if r.Method != http.MethodGet {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if _, ok := coretransport.RequireCaller(w, r); !ok {
			return
		}
		if h.service == nil {
			coretransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
			return
		}
		coretransport.SendJSON(w, http.StatusOK, h.service.Catalog())
		return
	}

	id, action := parseApplicationResource(rest)
	if id == "" {
		coretransport.SendErr(w, http.StatusBadRequest, "missing application id")
		return
	}

	// Calling a global instance's backend is the one thing on a global app that
	// is not administration: the backend is the server-side half of an
	// extension that renders for every signed-in user, so it is gated by the
	// application's own access level instead. Managing the app stays admin-only.
	if path, ok := isBackendPath(action); ok {
		if _, ok := coretransport.RequireCaller(w, r); !ok {
			return
		}
		if h.service == nil {
			coretransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
			return
		}
		if !h.ensureGlobal(w, r, id) {
			return
		}
		h.backend.serve(w, r, id, path)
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

// handleMarketplace lists the marketplace (GET marketplace) and installs or
// updates a release (POST marketplace/<id>/<version>). Both are admin-only.
func (h *Handler) handleMarketplace(w http.ResponseWriter, r *http.Request, rest string) {
	if !h.requireAdmin(w, r) {
		return
	}
	if rest == "marketplace" && r.Method == http.MethodGet {
		listings, err := h.service.Marketplace(r.Context())
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, listings)
		return
	}
	parts := strings.Split(rest, "/")
	if len(parts) == 3 && r.Method == http.MethodPost {
		caller, ok := coretransport.RequireCaller(w, r)
		if !ok {
			return
		}
		result, err := h.service.ApplyMarketplace(finishing(r), caller, parts[1], parts[2])
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, result)
		return
	}
	coretransport.SendErr(w, http.StatusMethodNotAllowed, "unsupported marketplace operation")
}

// handlePackages serves the stored application packages:
// /api/applications/packages[/{id}].
//
// Marketplace and private admissions use separate routes above.
// these routes list and remove them. The catalog is server-wide, so every route
// here is admin-only — the same audience as installing a global application,
// and for the same reason: a package ships an install script, a browser
// extension and possibly a server backend, all of which run with the server's
// own privileges once installed.
func (h *Handler) handlePackages(w http.ResponseWriter, r *http.Request, rest string) {
	if !h.requireAdmin(w, r) {
		return
	}
	id := strings.TrimPrefix(rest, "packages")
	id = strings.TrimPrefix(id, "/")
	if id != "" {
		if r.Method != http.MethodDelete {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		h.removePackage(w, r, id)
		return
	}

	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	packages, err := h.service.Packages(r.Context())
	if err != nil {
		sendAppError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, packages)
}

// removePackage deletes a package, optionally uninstalling the copies that are
// still installed. Cascading is opt-in through ?uninstall=true rather than the
// default, so a plain DELETE can never destroy a database's container as a side
// effect of tidying the catalog.
func (h *Handler) removePackage(w http.ResponseWriter, r *http.Request, id string) {
	uninstall := r.URL.Query().Get("uninstall") == "true"
	removed, err := h.service.RemovePackage(r.Context(), service.RemovePackageRequest{
		ID:                 id,
		UninstallInstalled: uninstall,
	})
	if err != nil {
		sendAppError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"uninstalled": orEmpty(removed),
	})
}

// ---- shared install + lifecycle -------------------------------------------

// install installs an application synchronously at scope.
func (h *Handler) install(w http.ResponseWriter, r *http.Request, scope applications.Scope, projectID string) {
	if h.service == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return
	}
	var body installBody
	if err := coretransport.DecodeJSON(r, applications.MaxRequestBytes, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	view, err := h.service.Install(r.Context(), service.InstallRequest{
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
	coretransport.SendJSON(w, http.StatusCreated, view)
}

// handleInstallations lists (GET) and starts (POST) observed installs.
// Installation state is authorized by its requested scope before dispatch:
// global routes require an admin; project routes require project membership.
func (h *Handler) handleInstallations(w http.ResponseWriter, r *http.Request, scope applications.Scope, project string) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		runs, err := h.service.Installations(r.Context(), scope, project)
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, runs)
	case http.MethodPost:
		var body installBody
		if err := coretransport.DecodeJSON(r, applications.MaxRequestBytes, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		run, err := h.service.StartInstall(r.Context(), service.InstallRequest{
			ApplicationID: strings.TrimSpace(body.ApplicationID), Scope: scope, ProjectID: project,
			Name: body.Name, Env: body.Env, ExternalPort: body.ExternalPort, BindAddress: body.BindAddress,
		})
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusAccepted, run)
	default:
		coretransport.SendErr(w, http.StatusNotFound, "installation not found")
	}
}

// instanceAction dispatches start/stop/port and DELETE on a resolved instance.
func (h *Handler) instanceAction(w http.ResponseWriter, r *http.Request, id, action string) {
	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			view, ok, err := h.service.Get(r.Context(), id)
			if err != nil {
				sendAppError(w, err)
				return
			}
			if !ok {
				coretransport.SendErr(w, http.StatusNotFound, "application not found")
				return
			}
			coretransport.SendJSON(w, http.StatusOK, view)
		case http.MethodDelete:
			if err := h.service.Uninstall(finishing(r), id); err != nil {
				sendAppError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
		default:
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case "credentials":
		if r.Method != http.MethodGet {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		creds, err := h.service.Credentials(r.Context(), id)
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, creds)
	case "logs":
		if r.Method != http.MethodGet {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		logs, err := h.service.FutrxAppLogs(r.Context(), id)
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]string{"logs": logs})
	case "start":
		h.lifecycle(w, r, func() (service.View, error) { return h.service.Start(finishing(r), id) })
	case "stop":
		h.lifecycle(w, r, func() (service.View, error) { return h.service.Stop(r.Context(), id) })
	case "port":
		if r.Method != http.MethodPut {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body portBody
		if err := coretransport.DecodeJSON(r, applications.MaxRequestBytes, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		view, err := h.service.SetPort(r.Context(), id, body.Port)
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, view)
	default:
		coretransport.SendErr(w, http.StatusNotFound, "unknown action")
	}
}

// lifecycle runs a POST-only start or stop and answers with the instance.
func (h *Handler) lifecycle(w http.ResponseWriter, r *http.Request, fn func() (service.View, error)) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	view, err := fn()
	if err != nil {
		sendAppError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, view)
}

// ---- guards ----------------------------------------------------------------

// ensureGlobal answers 404 unless id is a global instance.
func (h *Handler) ensureGlobal(w http.ResponseWriter, r *http.Request, id string) bool {
	view, ok, err := h.service.Get(r.Context(), id)
	if err != nil {
		sendAppError(w, err)
		return false
	}
	if !ok {
		coretransport.SendErr(w, http.StatusNotFound, "application not found")
		return false
	}
	if view.Scope != applications.ScopeGlobal {
		coretransport.SendErr(w, http.StatusNotFound, "application not found")
		return false
	}
	return true
}

// ensureProject answers 404 unless id is an instance in projectID.
func (h *Handler) ensureProject(w http.ResponseWriter, r *http.Request, id, projectID string) bool {
	view, ok, err := h.service.Get(r.Context(), id)
	if err != nil {
		sendAppError(w, err)
		return false
	}
	if !ok || view.Scope != applications.ScopeProject || view.ProjectID != projectID {
		coretransport.SendErr(w, http.StatusNotFound, "application not found")
		return false
	}
	return true
}

// requireAdmin answers 503 without a service, 401 without a caller, and 403
// when the service does not let the caller administer applications.
func (h *Handler) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if h.service == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return false
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return false
	}
	if err := h.service.AuthorizeAdmin(caller); err != nil {
		coretransport.SendErr(w, http.StatusForbidden, "admin only")
		return false
	}
	return true
}

// ---- helpers ---------------------------------------------------------------

// orEmpty answers an empty list as [] rather than null.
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

// sendAppError answers a service error with its status and message.
func sendAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, applications.ErrAccessUnauthenticated):
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
	case errors.Is(err, applications.ErrNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, applications.ErrNoBackend):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, applications.ErrPackageNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, applications.ErrBackendAccess), errors.Is(err, applications.ErrAdminRequired), errors.Is(err, applications.ErrAccessDenied):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, applications.ErrAlreadyInstalled),
		errors.Is(err, applications.ErrInstallInProgress),
		errors.Is(err, applications.ErrFutrxAppAddress),
		errors.Is(err, applications.ErrInvalidState),
		errors.Is(err, applications.ErrNotRunning),
		errors.Is(err, applications.ErrPackageInUse),
		errors.Is(err, applications.ErrPackageReserved):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, applications.ErrNotSupported),
		errors.Is(err, applications.ErrPackageInvalid):
		// The request is well formed and the caller is allowed to make it; the
		// application simply has nothing to apply it to — setting a port on an app
		// that binds none, say. That is the caller's mistake to see, not a
		// server fault.
		coretransport.SendErr(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		coretransport.SendErr(w, http.StatusInsufficientStorage, err.Error())
	case errors.Is(err, applications.ErrPackagesUnavailable),
		errors.Is(err, applications.ErrMarketplaceUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, applications.ErrAccessInvalid), errors.Is(err, applications.ErrUnknownApplication),
		errors.Is(err, applications.ErrScope),
		errors.Is(err, applications.ErrProjectneeded),
		errors.Is(err, applications.ErrRequiredEnv),
		errors.Is(err, applications.ErrInvalidEnv),
		errors.Is(err, applications.ErrPortRange):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, applications.ErrUnavailable), errors.Is(err, applications.ErrProjectAccessUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}

// handleDeveloper handles administrator opt-in and raw ZIP uploads.
func (h *Handler) handleDeveloper(w http.ResponseWriter, r *http.Request, rest string) {
	if !h.requireAdmin(w, r) {
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	if rest == "developer/upload" {
		if r.Method != http.MethodPost {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "expected POST")
			return
		}
		if r.Header.Get("Content-Type") != "application/zip" {
			coretransport.SendErr(w, http.StatusUnsupportedMediaType, "expected a compiled ZIP")
			return
		}
		body := http.MaxBytesReader(w, r.Body, applications.MaxBinaryArchiveBytes+1)
		pkg, err := h.service.UploadPrivate(finishing(r), caller, body, r.ContentLength)
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, pkg)
		return
	}
	var update struct {
		Enabled *bool `json:"enabled"`
	}
	switch r.Method {
	case http.MethodGet:
	case http.MethodPut:
		if coretransport.DecodeJSON(r, 1024, &update) != nil || update.Enabled == nil {
			coretransport.SendErr(w, http.StatusBadRequest, "expected enabled boolean")
			return
		}
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "expected GET or PUT")
		return
	}
	status, err := h.service.DeveloperMode(caller, update.Enabled)
	if err != nil {
		sendAppError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, status)
}

// finishing is the request's context for work that must not stop halfway when
// the caller leaves: a replaced container would keep parts of two versions.
func finishing(r *http.Request) context.Context {
	return context.WithoutCancel(r.Context())
}
