package httphandlers

import (
	"net/http"
	"strings"

	serviceapplications "github.com/futrx-com/remote.futrx.com/internal/service/applications"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
)

// Stored application packages: /api/applications/packages[/{id}].
//
// Packages arrive only as marketplace releases (see the marketplace routes);
// these routes list and remove them. The catalog is server-wide, so every route
// here is admin-only — the same audience as installing a global application,
// and for the same reason: a package ships an install script, a browser
// extension and possibly a server backend, all of which run with the server's
// own privileges once installed.

func (h *ApplicationsHandler) handlePackages(w http.ResponseWriter, r *http.Request, rest string) {
	if !h.requireAdmin(w, r) {
		return
	}
	id := strings.TrimPrefix(rest, "packages")
	id = strings.TrimPrefix(id, "/")
	if id != "" {
		if r.Method != http.MethodDelete {
			httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		h.removePackage(w, r, id)
		return
	}

	if r.Method != http.MethodGet {
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	packages, err := h.apps.Packages(r.Context())
	if err != nil {
		sendAppError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, packages)
}

// removePackage deletes a package, optionally uninstalling the copies that are
// still installed. Cascading is opt-in through ?uninstall=true rather than the
// default, so a plain DELETE can never destroy a database's container as a side
// effect of tidying the catalog.
func (h *ApplicationsHandler) removePackage(w http.ResponseWriter, r *http.Request, id string) {
	uninstall := r.URL.Query().Get("uninstall") == "true"
	removed, err := h.apps.RemovePackage(r.Context(), serviceapplications.RemovePackageRequest{
		ID:                 id,
		UninstallInstalled: uninstall,
	})
	if err != nil {
		sendAppError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"uninstalled": orEmpty(removed),
	})
}
