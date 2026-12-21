package tests

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/transport"
)

func TestPrivateAdmission(t *testing.T) {
	dir := t.TempDir()
	catalog, err := service.OpenCatalog(service.EmbeddedCatalog(), dir)
	if err != nil {
		t.Fatal(err)
	}
	client := &httpMarketplace{entries: map[string]service.MarketplaceEntry{}}
	mux := httpMux(transport.New(service.New(catalog, httpNewStore(), nil, nil, nil, service.WithPackageCatalog(catalog), service.WithMarketplace(client))))
	const route = "/api/applications/developer"
	request := func(method, path, email, body string, want int) string {
		t.Helper()
		r := httpRequest(method, route+path, body, email)
		if path != "" {
			r.Header.Set("Content-Type", "application/zip")
		} else {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httpServe(mux, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	for _, email := range []string{"", httpMember} {
		status := http.StatusForbidden
		if email == "" {
			status = 401
		}
		request("GET", "", email, "", status)
		request("PUT", "", email, `{"enabled":true}`, status)
		request("POST", "/upload", email, "x", status)
	}
	if !strings.Contains(request("GET", "", httpAdmin, "", 200), `"enabled":false`) {
		t.Fatal("enabled by default")
	}
	upload := func(zip string, want int) string { return request("POST", "/upload", httpAdmin, zip, want) }
	upload("x", 403)
	request("PUT", "", httpAdmin, `{"enabled":true}`, 200)
	upload("x", 422)
	zip := func(files map[string]string) string {
		b, err := io.ReadAll(zipOf(t, files))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	upload(zip(map[string]string{"application.json": uploadedManifest, "backend/main.go": "package main", applications.BinaryMarkerFile: "{}"}), 422)
	upload(zip(map[string]string{"application.json": uploadedManifest, "bin/host": "invalid"}), 422)
	binary := staticBackendFixture(t)
	files := map[string]string{"application.json": uploadedManifest, "bin/host": string(binary), applications.ReleaseMarkerFile: `["1"]`}
	archive := zip(files)
	client.err = context.DeadlineExceeded
	upload(archive, 503)
	client.err = nil
	client.entries["uploaded-app"] = svcRelease("Published", "1.0.0")
	upload(archive, 409)
	delete(client.entries, "uploaded-app")
	client.blocked = []applications.BlockedRelease{{ID: "uploaded-app"}}
	upload(archive, 409)
	client.blocked = nil
	if !strings.Contains(upload(archive, 200), `"private":true`) {
		t.Fatal("missing origin")
	}
	upload(archive, 409)
	files["application.json"] = strings.Replace(uploadedManifest, "1.0.0", "1.0.1", 1)
	upload(zip(files), 200)
	upload(archive, 409)
	client.entries["uploaded-app"] = svcRelease("Published", "1.0.1", "1.0.2")
	result := httpServe(mux, httpRequest("POST", "/api/applications/marketplace/uploaded-app/1.0.2", "", httpAdmin))
	if result.Code != 409 {
		t.Fatal(result.Code, result.Body)
	}
	request("PUT", "", httpAdmin, `{"enabled":false}`, 200)
	upload(archive, 403)
	reopened, err := service.OpenCatalog(service.EmbeddedCatalog(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if app, ok := reopened.Get("uploaded-app"); !ok || !app.Private || app.Version != "1.0.1" || reopened.DeveloperMode() {
		t.Fatal("incorrect persisted state", reopened.Packages())
	}
	removed := httpServe(mux, httpRequest("DELETE", "/api/applications/packages/uploaded-app", "", httpAdmin))
	if removed.Code != 200 {
		t.Fatal(removed.Body)
	}
}

func TestRestoreSkipsOnlyArchivedSources(t *testing.T) {
	dir := t.TempDir()
	catalog, err := service.OpenCatalog(service.EmbeddedCatalog(), dir)
	if err != nil {
		t.Fatal(err)
	}
	inst := applications.Instance{ID: "one", ApplicationID: "custom", Scope: applications.ScopeProject, ProjectID: "project", Status: applications.StatusRunning}
	svc := service.New(catalog, httpNewStore(inst), nil, nil, nil)
	restore := func() error { return svc.RestoreProject(t.Context(), "project") }
	if err = restore(); !errors.Is(err, applications.ErrUnknownApplication) {
		t.Fatalf("missing app: %v", err)
	}
	root := filepath.Join(dir, applications.PackageStoreDir)
	if err = os.MkdirAll(filepath.Join(root, applications.LegacyPackageDir, "custom"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = restore(); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(root, applications.PackageApplicationsDir, "custom"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = restore(); !errors.Is(err, applications.ErrUnknownApplication) {
		t.Fatalf("damaged replacement: %v", err)
	}
}
