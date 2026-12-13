package tests

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare/transport"
)

// TestShareURLTokenIsQueryEscaped guards the one place a token is rendered
// into a URL.
func TestShareURLTokenIsQueryEscaped(t *testing.T) {
	const sharesPublicHostname = "remote.example.test"
	created := service.Created{Slug: "demo", Metadata: projectshare.Metadata{Port: 3000}, Token: "a+b/c="}
	got := created.PreviewURL(sharesPublicHostname)
	want := "https://" + created.Slug + "--3000.dev." + sharesPublicHostname +
		"/?share=" + url.QueryEscape("a+b/c=")
	if got != want {
		t.Fatalf("shareURL = %q, want %q", got, want)
	}
}

func TestProjectSharesRejectBadRequests(t *testing.T) {
	svc, _ := newTestService(t)
	handler := transport.New(svc, "remote.example.test")
	base := "/api/projects/" + string(projectOne) + "/shares"

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{
			name: "browser DevTools port", method: http.MethodPost, path: base,
			body: `{"port":9222}`, wantStatus: http.StatusBadRequest,
		},
		{
			name: "port below range", method: http.MethodPost, path: base,
			body: `{"port":80}`, wantStatus: http.StatusBadRequest,
		},
		{
			name: "ttl beyond 30 days", method: http.MethodPost, path: base,
			body: `{"port":3000,"ttlHours":721}`, wantStatus: http.StatusBadRequest,
		},
		{
			name: "malformed body", method: http.MethodPost, path: base,
			body: `{`, wantStatus: http.StatusBadRequest,
		},
		{
			name: "unsupported method", method: http.MethodPut, path: base,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name: "unknown share id", method: http.MethodDelete, path: base + "/deadbeef",
			wantStatus: http.StatusNotFound,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			w := httptest.NewRecorder()
			parts := strings.SplitN(strings.TrimPrefix(req.URL.Path, "/api/projects/"), "/", 3)
			if err := handler.HandleProject(w, req, projectOne, "member@example.com", parts[2:]); err != nil {
				t.Fatal(err)
			}
			if w.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, test.wantStatus)
			}
		})
	}
}
