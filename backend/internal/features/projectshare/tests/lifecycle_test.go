package tests

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare/transport"
)

const sharesPublicHostname = "remote.example.test"

// shareResponse is the part of a share link response the lifecycle checks.
type shareResponse struct {
	ID        string
	URL       string
	CreatedAt int64
	ExpiresAt int64
}

// TestProjectSharesLifecycle creates, lists, and revokes a link through the
// handler over the file store: the creation URL carries a full-entropy token
// once, the list never shows it again, and a revoked link is gone.
func TestProjectSharesLifecycle(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	projects := &fakeProjects{metas: []projectservice.Meta{{ID: projectOne, Slug: slugOne}}}
	handler := transport.New(service.New(store, projects), sharesPublicHostname)

	// An unknown project is reported to the project router, which answers
	// 404 for it.
	missing := httptest.NewRequest(http.MethodGet, "/api/projects/ffffffff/shares", nil)
	if err := handler.HandleProject(httptest.NewRecorder(), missing, "ffffffff", "owner@example.com", nil); !errors.Is(err, project.ErrNotFound) {
		t.Fatalf("unknown project error = %v, want project.ErrNotFound", err)
	}

	created := decodeShare(t, sharesRequest(t, handler, http.MethodPost, nil,
		`{"port":3000,"ttlHours":168,"label":"client demo"}`, http.StatusCreated))

	wantPrefix := "https://" + slugOne + "--3000.dev." + sharesPublicHostname + "/?share="
	if !strings.HasPrefix(created.URL, wantPrefix) {
		t.Fatalf("url = %q, want prefix %q", created.URL, wantPrefix)
	}
	token := strings.TrimPrefix(created.URL, wantPrefix)
	if len(token) < 43 {
		t.Fatalf("token in url = %q, want a full-entropy token", token)
	}
	if created.ExpiresAt-created.CreatedAt != 168*60*60*1000 {
		t.Fatalf("lifetime = %d ms, want 168h", created.ExpiresAt-created.CreatedAt)
	}

	listed := decodeShares(t, sharesRequest(t, handler, http.MethodGet, nil, "", http.StatusOK))
	if len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("list = %#v, want the created link", listed)
	}
	if listed[0].URL != "" {
		t.Fatalf("list exposed a url (%q); the token must be shown only once", listed[0].URL)
	}

	sharesRequest(t, handler, http.MethodDelete, []string{created.ID}, "", http.StatusOK)

	listed = decodeShares(t, sharesRequest(t, handler, http.MethodGet, nil, "", http.StatusOK))
	if len(listed) != 0 {
		t.Fatalf("list after revoke = %#v, want empty", listed)
	}
	sharesRequest(t, handler, http.MethodDelete, []string{created.ID}, "", http.StatusNotFound)
}

// sharesRequest sends one share management request for projectOne, as the
// project router hands it over once the caller may manage the project.
func sharesRequest(
	t *testing.T,
	handler *transport.Handler,
	method string,
	resource []string,
	body string,
	wantStatus int,
) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/projects/" + string(projectOne) + "/shares"
	if len(resource) > 0 {
		path += "/" + strings.Join(resource, "/")
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	if err := handler.HandleProject(rec, req, projectOne, "owner@example.com", resource); err != nil {
		t.Fatal(err)
	}
	if rec.Code != wantStatus {
		t.Fatalf("%s %s = %d, want %d; body=%s", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	return rec
}

// decodeShare decodes one share link.
func decodeShare(t *testing.T, rec *httptest.ResponseRecorder) shareResponse {
	t.Helper()
	var out shareResponse
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode share: %v", err)
	}
	return out
}

// decodeShares decodes a list of share links.
func decodeShares(t *testing.T, rec *httptest.ResponseRecorder) []shareResponse {
	t.Helper()
	var out []shareResponse
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode shares: %v", err)
	}
	return out
}
