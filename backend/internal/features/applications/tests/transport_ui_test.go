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
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// httpUIMux serves the catalog of one application, "plug", whose ui/ holds
// assets.
func httpUIMux(assets map[string][]byte) (*http.ServeMux, *httpRegistry) {
	registry := httpNewRegistry(service.Application{ID: "plug", Scopes: []service.Scope{applications.ScopeGlobal}, UI: &service.ApplicationUI{Entry: "scripts/main.js"}})
	for path, data := range assets {
		registry.setAsset("plug", path, data)
	}
	return httpMux(transport.New(service.New(registry, httpNewStore(), nil, nil, nil))), registry
}

// httpAsset fetches one ui/ asset of plug as a signed-in member.
func httpAsset(mux *http.ServeMux, method, asset, ifNoneMatch string) (int, http.Header, string) {
	request := httpRequest(method, "/api/applications/catalog/plug/ui/"+asset, "", httpMember)
	if ifNoneMatch != "" {
		request.Header.Set("If-None-Match", ifNoneMatch)
	}
	recorder := httpServe(mux, request)
	return recorder.Code, recorder.Header(), recorder.Body.String()
}

// The response type is derived from the extension, never sniffed, so a catalog
// asset cannot be reinterpreted by the browser as something more dangerous
// than what its extension says.
func TestUIAssetContentType(t *testing.T) {
	cases := []struct {
		asset string
		want  string
	}{
		{"scripts/main.js", "text/javascript; charset=utf-8"},
		{"scripts/popup.MJS", "text/javascript; charset=utf-8"},
		{"style/style.css", "text/css; charset=utf-8"},
		{"views/popup.html", "text/html; charset=utf-8"},
		{"data/schema.json", "application/json; charset=utf-8"},
		{"icons/plug.svg", "image/svg+xml"},
		{"icons/logo.png", "image/png"},
		{"icons/photo.webp", "image/webp"},
		{"fonts/body.woff2", "font/woff2"},
		{"install.sh", "application/octet-stream"},
		{"noextension", "application/octet-stream"},
	}
	assets := map[string][]byte{}
	for _, tc := range cases {
		assets[tc.asset] = []byte("content of " + tc.asset)
	}
	mux, _ := httpUIMux(assets)
	for _, tc := range cases {
		status, header, body := httpAsset(mux, http.MethodGet, tc.asset, "")
		if got := header.Get("Content-Type"); status != http.StatusOK || got != tc.want {
			t.Errorf("%s: status %d, Content-Type %q, want %q", tc.asset, status, got, tc.want)
		}
		if header.Get("X-Content-Type-Options") != "nosniff" || body != "content of "+tc.asset {
			t.Errorf("%s: nosniff=%q body=%q", tc.asset, header.Get("X-Content-Type-Options"), body)
		}
	}
}

// Extension assets are embedded in the binary, so a timed cache would serve a
// stale extension for its whole lifetime after a rebuild — with no URL change
// to signal it. Revalidation is what makes an edit to ui/ visible on reload,
// so the conditional-request handling is worth pinning.
func TestUIAssetETagMatching(t *testing.T) {
	mux, _ := httpUIMux(map[string][]byte{"main.js": []byte("console.log(1)")})
	status, header, _ := httpAsset(mux, http.MethodGet, "main.js", "")
	etag := header.Get("ETag")
	if status != http.StatusOK || etag == "" || header.Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("first fetch: status %d, ETag %q, Cache-Control %q", status, etag, header.Get("Cache-Control"))
	}
	for _, tc := range []struct {
		name   string
		header string
		want   bool
	}{
		{"exact", etag, true},
		{"wildcard", "*", true},
		{"weak validator", "W/" + etag, true},
		{"among several", `"other", ` + etag, true},
		{"padded", "  " + etag + "  ", true},
		{"absent", "", false},
		{"different asset", `"0123456789abcdef0123456789abcdef"`, false},
		{"prefix of the real one", etag[:8] + `"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, header, body := httpAsset(mux, http.MethodGet, "main.js", tc.header)
			if got := status == http.StatusNotModified; got != tc.want {
				t.Errorf("If-None-Match %q: status %d, matched = %v, want %v", tc.header, status, got, tc.want)
			}
			if tc.want && (body != "" || header.Get("ETag") != etag) {
				t.Errorf("304 carried body %q, ETag %q", body, header.Get("ETag"))
			}
		})
	}
}

// The validator has to follow the bytes, or a rebuild would keep answering 304.
func TestUIAssetETagFollowsContent(t *testing.T) {
	mux, registry := httpUIMux(map[string][]byte{"main.js": []byte("export default function () {}")})
	etagOf := func() string {
		t.Helper()
		status, header, _ := httpAsset(mux, http.MethodGet, "main.js", "")
		if status != http.StatusOK {
			t.Fatalf("status %d", status)
		}
		return header.Get("ETag")
	}
	before := etagOf()
	registry.setAsset("plug", "main.js", []byte("export default function () { /* edited */ }"))
	after := etagOf()
	if before == after {
		t.Error("editing an asset did not change its ETag")
	}
	registry.setAsset("plug", "main.js", []byte("export default function () {}"))
	if before != etagOf() {
		t.Error("the same bytes produced two different ETags")
	}
	if len(before) < 3 || before[0] != '"' || before[len(before)-1] != '"' {
		t.Errorf("ETag %s is not a quoted strong validator", before)
	}
	// A rebuild is visible on reload: the old validator no longer matches.
	if status, _, body := httpAsset(mux, http.MethodGet, "main.js", after); status != http.StatusOK || body != "export default function () {}" {
		t.Errorf("stale validator: status %d body %q", status, body)
	}
}

// Every answer of the asset route other than the asset itself.
func TestHTTPUIAssetRoute(t *testing.T) {
	mux, _ := httpUIMux(map[string][]byte{"main.js": []byte("console.log(1)")})
	status, header, body := httpAsset(mux, http.MethodHead, "main.js", "")
	if status != http.StatusOK || body != "" || header.Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Errorf("HEAD: status %d body %q type %q", status, body, header.Get("Content-Type"))
	}
	for _, tc := range []struct {
		name, method, target, email string
		want                        int
	}{
		{"write", http.MethodPost, "/api/applications/catalog/plug/ui/main.js", httpMember, http.StatusMethodNotAllowed},
		{"anonymous", http.MethodGet, "/api/applications/catalog/plug/ui/main.js", "", http.StatusUnauthorized},
		{"missing asset", http.MethodGet, "/api/applications/catalog/plug/ui/other.js", httpMember, http.StatusNotFound},
		{"not under ui/", http.MethodGet, "/api/applications/catalog/plug/main.js", httpMember, http.StatusNotFound},
		{"no application", http.MethodGet, "/api/applications/catalog/%20/ui/main.js", httpMember, http.StatusNotFound},
	} {
		httpCheckStatus(t, tc.name, httpServe(mux, httpRequest(tc.method, tc.target, "", tc.email)), tc.want)
	}
	unavailable := httpMux(transport.New(nil))
	httpCheckStatus(t, "no service", httpServe(unavailable, httpRequest(http.MethodGet, "/api/applications/catalog/plug/ui/main.js", "", httpMember)), http.StatusServiceUnavailable)
}

// Every registered user reads the catalog and the extensions installed around
// them: the global ones and those of the projects they can see.
func TestHTTPCatalogAndExtensionRoutes(t *testing.T) {
	scopes := []service.Scope{applications.ScopeGlobal, applications.ScopeProject}
	ui := &service.ApplicationUI{Entry: "main.js"}
	registry := httpNewRegistry(
		service.Application{ID: "clock", Name: "Clock", Scopes: scopes, UI: ui},
		service.Application{ID: "board", Name: "Board", Scopes: scopes, UI: ui},
	)
	store := httpNewStore(
		service.Instance{ID: "c1", ApplicationID: "clock", Scope: applications.ScopeGlobal, Status: applications.StatusRunning},
		service.Instance{ID: "b1", ApplicationID: "board", Scope: applications.ScopeProject, ProjectID: "p", Status: applications.StatusRunning},
	)
	projects := &httpProjects{projects: []projectservice.Meta{{ID: "p", Slug: "proj"}}, members: map[string]bool{httpMember: true}}
	mux := httpMux(transport.New(service.New(registry, store, nil, nil, nil, service.WithProjectVisibility(&httpAccounts{}, projects))))

	catalog := httpServe(mux, httpRequest(http.MethodGet, "/api/applications/catalog", "", httpMember))
	var listed []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(catalog.Body.Bytes(), &listed); err != nil || catalog.Code != http.StatusOK || len(listed) != 2 {
		t.Fatalf("catalog = %d %s (%v)", catalog.Code, catalog.Body, err)
	}

	extensionsOf := func(email string) []string {
		t.Helper()
		recorder := httpServe(mux, httpRequest(http.MethodGet, "/api/applications/ui", "", email))
		var extensions []service.UIExtension
		if err := json.Unmarshal(recorder.Body.Bytes(), &extensions); err != nil || recorder.Code != http.StatusOK {
			t.Fatalf("extensions of %s = %d %s (%v)", email, recorder.Code, recorder.Body, err)
		}
		var ids []string
		for _, extension := range extensions {
			ids = append(ids, extension.Application.ID)
		}
		return ids
	}
	if got := strings.Join(extensionsOf(httpMember), ","); got != "clock,board" {
		t.Errorf("member extensions = %s, want clock,board", got)
	}
	if got := strings.Join(extensionsOf(httpOther), ","); got != "clock" {
		t.Errorf("outsider extensions = %s, want clock", got)
	}

	for _, tc := range []struct {
		name, method, target, email string
		want                        int
	}{
		{"catalog is read only", http.MethodPost, "/api/applications/catalog", httpAdmin, http.StatusMethodNotAllowed},
		{"anonymous catalog", http.MethodGet, "/api/applications/catalog", "", http.StatusUnauthorized},
		{"extensions are read only", http.MethodPost, "/api/applications/ui", httpMember, http.StatusMethodNotAllowed},
		{"anonymous extensions", http.MethodGet, "/api/applications/ui", "", http.StatusUnauthorized},
	} {
		httpCheckStatus(t, tc.name, httpServe(mux, httpRequest(tc.method, tc.target, "", tc.email)), tc.want)
	}

	projects.err = errors.New("directory offline")
	httpCheckStatus(t, "project directory failure", httpServe(mux, httpRequest(http.MethodGet, "/api/applications/ui", "", httpMember)), http.StatusInternalServerError)

	unavailable := httpMux(transport.New(nil))
	httpCheckStatus(t, "catalog without service", httpServe(unavailable, httpRequest(http.MethodGet, "/api/applications/catalog", "", httpMember)), http.StatusServiceUnavailable)
	// Without a service there is simply nothing to load.
	if recorder := httpServe(unavailable, httpRequest(http.MethodGet, "/api/applications/ui", "", httpMember)); recorder.Code != http.StatusOK ||
		strings.TrimSpace(recorder.Body.String()) != "[]" {
		t.Errorf("extensions without service = %d %s", recorder.Code, recorder.Body)
	}
}
