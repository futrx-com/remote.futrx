package tests

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
)

// Applications reach a server only as marketplace releases. The package routes
// list and remove what is stored; there is no way left to upload one.
func TestPackageRoutesListAndRemoveButRefuseUploads(t *testing.T) {
	registry := httpNewRegistry(service.Application{ID: "editor", Scopes: []applications.Scope{applications.ScopeProject}})
	mux := httpMux(transport.New(service.New(registry, httpNewStore(), nil, nil, nil)))

	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, "/api/applications/packages", http.StatusMethodNotAllowed},
		{http.MethodPut, "/api/applications/packages", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/applications/packages/app", http.StatusMethodNotAllowed},
		// The fixture server has no package store, so the surviving routes
		// reach the service and report that, rather than refusing the method.
		{http.MethodGet, "/api/applications/packages", http.StatusServiceUnavailable},
		{http.MethodDelete, "/api/applications/packages/app", http.StatusServiceUnavailable},
	} {
		recorder := httpServe(mux, httpRequest(tc.method, tc.path, "", httpAdmin))
		if recorder.Code != tc.want {
			t.Errorf("%s %s: status = %d, want %d: %s", tc.method, tc.path, recorder.Code, tc.want, recorder.Body)
		}
	}
}

// With a package store the routes list packages with their copies and remove
// them, uninstalling the copies only when asked to.
func TestHTTPPackageRoutesWithAPackageStore(t *testing.T) {
	registry := httpNewRegistry(service.Application{ID: "notes", Name: "Notes", Scopes: []applications.Scope{applications.ScopeGlobal}})
	store := httpNewStore(applications.Instance{ID: "n1", ApplicationID: "notes", Name: "Notes", Scope: applications.ScopeGlobal, Status: applications.StatusRunning})
	packages := &httpPackages{packages: []service.PackageView{{Package: applications.Package{ID: "notes", Name: "Notes", Version: "1"}}}}
	mux := httpMux(transport.New(service.New(registry, store, nil, nil, nil, service.WithPackageCatalog(packages))))

	listed := httpServe(mux, httpRequest(http.MethodGet, "/api/applications/packages", "", httpAdmin))
	var views []service.PackageView
	if err := json.Unmarshal(listed.Body.Bytes(), &views); err != nil || listed.Code != http.StatusOK ||
		len(views) != 1 || len(views[0].Installs) != 1 || views[0].Installs[0].InstanceID != "n1" {
		t.Fatalf("list = %d %s (%v)", listed.Code, listed.Body, err)
	}

	for _, tc := range []struct {
		name, method, path, email string
		want                      int
	}{
		{"member lists", http.MethodGet, "/api/applications/packages", httpMember, http.StatusForbidden},
		{"anonymous removes", http.MethodDelete, "/api/applications/packages/notes", "", http.StatusUnauthorized},
		{"in use", http.MethodDelete, "/api/applications/packages/notes", httpAdmin, http.StatusConflict},
	} {
		httpCheckStatus(t, tc.name, httpServe(mux, httpRequest(tc.method, tc.path, "", tc.email)), tc.want)
	}

	removed := httpServe(mux, httpRequest(http.MethodDelete, "/api/applications/packages/notes?uninstall=true", "", httpAdmin))
	var body struct {
		OK          bool                     `json:"ok"`
		Uninstalled []service.PackageInstall `json:"uninstalled"`
	}
	if err := json.Unmarshal(removed.Body.Bytes(), &body); err != nil || removed.Code != http.StatusOK || !body.OK ||
		len(body.Uninstalled) != 1 || body.Uninstalled[0].InstanceID != "n1" {
		t.Fatalf("remove with uninstall = %d %s (%v)", removed.Code, removed.Body, err)
	}
	if _, ok := store.instance("n1"); ok {
		t.Error("the installed copy survived its package")
	}

	// Nothing installed: the removed list is [] rather than null.
	empty := httpServe(mux, httpRequest(http.MethodDelete, "/api/applications/packages/other", "", httpAdmin))
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"uninstalled":[]`) {
		t.Errorf("remove unused = %d %s", empty.Code, empty.Body)
	}

	packages.removeErr = applications.ErrPackageNotFound
	httpCheckStatus(t, "unknown package", httpServe(mux, httpRequest(http.MethodDelete, "/api/applications/packages/gone", "", httpAdmin)), http.StatusNotFound)

	store.failLists(errors.New("store offline"))
	httpCheckStatus(t, "list failure", httpServe(mux, httpRequest(http.MethodGet, "/api/applications/packages", "", httpAdmin)), http.StatusInternalServerError)
	httpCheckStatus(t, "no service", httpServe(httpMux(transport.New(nil)), httpRequest(http.MethodGet, "/api/applications/packages", "", httpAdmin)), http.StatusServiceUnavailable)
}

// The marketplace is administration too: listing it and applying a release.
func TestHTTPMarketplaceRoutes(t *testing.T) {
	registry := httpNewRegistry(service.Application{ID: "notes", Name: "Notes", Version: "2", Scopes: []applications.Scope{applications.ScopeGlobal}})
	client := &httpMarketplace{entries: map[string]service.MarketplaceEntry{
		"notes": {Name: "Notes", Versions: []service.MarketplaceRelease{{Version: "1"}, {Version: "2"}}},
		"wiki":  {Name: "Wiki", Versions: []service.MarketplaceRelease{{Version: "1"}}},
	}}
	store := httpNewStore()
	mux := httpMux(transport.New(service.New(registry, store, nil, nil, nil,
		service.WithMarketplace(client), service.WithPackageCatalog(&httpPackages{}))))

	listed := httpServe(mux, httpRequest(http.MethodGet, "/api/applications/marketplace", "", httpAdmin))
	var listings []service.MarketplaceListing
	if err := json.Unmarshal(listed.Body.Bytes(), &listings); err != nil || listed.Code != http.StatusOK || len(listings) != 2 ||
		listings[0].ID != "notes" || listings[0].Available || listings[1].ID != "wiki" || !listings[1].Available {
		t.Fatalf("marketplace = %d %s (%v)", listed.Code, listed.Body, err)
	}

	applied := httpServe(mux, httpRequest(http.MethodPost, "/api/applications/marketplace/notes/2", "", httpAdmin))
	var view service.PackageView
	if err := json.Unmarshal(applied.Body.Bytes(), &view); err != nil || applied.Code != http.StatusOK || view.ID != "notes" || view.Version != "2" {
		t.Fatalf("apply = %d %s (%v)", applied.Code, applied.Body, err)
	}

	for _, tc := range []struct {
		name, method, path, email string
		want                      int
	}{
		{"member lists", http.MethodGet, "/api/applications/marketplace", httpMember, http.StatusForbidden},
		{"anonymous applies", http.MethodPost, "/api/applications/marketplace/notes/2", "", http.StatusUnauthorized},
		{"stale release", http.MethodPost, "/api/applications/marketplace/notes/1", httpAdmin, http.StatusConflict},
		{"unknown release", http.MethodPost, "/api/applications/marketplace/missing/1", httpAdmin, http.StatusBadRequest},
		{"download failure", http.MethodPost, "/api/applications/marketplace/wiki/1", httpAdmin, http.StatusInternalServerError},
		{"listing is read only", http.MethodPost, "/api/applications/marketplace", httpAdmin, http.StatusMethodNotAllowed},
		{"releases are applied with POST", http.MethodGet, "/api/applications/marketplace/notes/2", httpAdmin, http.StatusMethodNotAllowed},
		{"unknown shape", http.MethodPost, "/api/applications/marketplace/notes", httpAdmin, http.StatusMethodNotAllowed},
	} {
		httpCheckStatus(t, tc.name, httpServe(mux, httpRequest(tc.method, tc.path, "", tc.email)), tc.want)
	}

	client.err = errors.New("index unreachable")
	httpCheckStatus(t, "index failure", httpServe(mux, httpRequest(http.MethodGet, "/api/applications/marketplace", "", httpAdmin)), http.StatusInternalServerError)

	unconfigured := httpMux(transport.New(service.New(registry, store, nil, nil, nil)))
	httpCheckStatus(t, "no marketplace", httpServe(unconfigured, httpRequest(http.MethodGet, "/api/applications/marketplace", "", httpAdmin)), http.StatusServiceUnavailable)
	httpCheckStatus(t, "no package store", httpServe(unconfigured, httpRequest(http.MethodPost, "/api/applications/marketplace/notes/2", "", httpAdmin)), http.StatusServiceUnavailable)
	httpCheckStatus(t, "no service", httpServe(httpMux(transport.New(nil)), httpRequest(http.MethodGet, "/api/applications/marketplace", "", httpAdmin)), http.StatusServiceUnavailable)
}
