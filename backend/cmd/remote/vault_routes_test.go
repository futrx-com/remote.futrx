package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"path/filepath"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	vaultservice "github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// vaultRouteSite answers with the login it was sent.
type vaultRouteSite struct{}

func (vaultRouteSite) Do(_ context.Context, request vaultservice.UpstreamRequest) (vaultservice.Response, error) {
	return vaultservice.Response{
		Status: http.StatusOK, Header: textproto.MIMEHeader{},
		Body: io.NopCloser(strings.NewReader(request.URL.String() + " " + request.Header.Get("Authorization"))),
	}, nil
}

// vaultRouteUsers registers everyone and allows everything.
type vaultRouteUsers struct{}

func (vaultRouteUsers) IsRegistered(context.Context, string) (bool, error) { return true, nil }
func (vaultRouteUsers) IsAdmin(context.Context, string) (bool, error)      { return false, nil }
func (vaultRouteUsers) Require(context.Context, coreaccess.Check) error    { return nil }

// A protected secret saved through the project routes is usable through the
// gateway, as the whole server mounts them, and shown by neither.
func TestVaultRoutesOnTheServer(t *testing.T) {
	f := newChatRouteFixture(t)
	dir := t.TempDir()
	protected, err := vaultservice.Open(dir, filepath.Join(dir, "vault.key"), vaultservice.Dependencies{
		Projects: f.projects, Identities: vaultRouteUsers{}, Authorizer: vaultRouteUsers{}, Upstream: vaultRouteSite{},
		BaseURL: "https://remote.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	f.services.Vault = protected
	handler := f.open(t)
	call := func(method, target, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		request.Host = "remote.test"
		request.Header.Set("X-Forwarded-For", "10.0.0.5")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}

	const value = "a-real-credential"
	path := "/api/projects/" + f.alpha + "/vault"
	saved := call(http.MethodPut, path+"/TOKEN", `{"value":"`+value+`","baseUrl":"https://api.example.com","auth":{"type":"bearer"},"rules":["GET /**"]}`)
	listed := call(http.MethodGet, path, "")
	if saved.Code != http.StatusOK || listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"TOKEN_URL"`) ||
		strings.Contains(saved.Body.String()+listed.Body.String(), value) {
		t.Fatalf("saved = %d %s, listed = %d %s", saved.Code, saved.Body, listed.Code, listed.Body)
	}
	variables, revoke, err := protected.GrantRun(context.Background(), vault.ProjectID(f.alpha), "member@example.com")
	if err != nil {
		t.Fatal(err)
	}
	address := strings.TrimPrefix(variables["TOKEN_URL"], "https://remote.test")
	answer := call(http.MethodGet, address+"/me?a=1", "")
	if answer.Code != http.StatusOK || answer.Body.String() != "https://api.example.com/me?a=1 Bearer "+variables["TOKEN"] {
		t.Fatalf("gateway = %d %s", answer.Code, answer.Body)
	}
	// The notice about moved secrets belongs to a signed-in user.
	if notice := call(http.MethodGet, vault.NoticeRoute, ""); notice.Code != http.StatusUnauthorized {
		t.Fatalf("notice without a user = %d %s", notice.Code, notice.Body)
	}
	revoke()
	if answer := call(http.MethodGet, address+"/me", ""); answer.Code != http.StatusUnauthorized {
		t.Fatalf("after the run = %d", answer.Code)
	}
}

func TestVaultRoutesWithoutAVault(t *testing.T) {
	f := newChatRouteFixture(t)
	handler := f.open(t)
	for _, target := range []string{"/api/projects/" + f.alpha + "/vault", vault.GatewayRoute + "grant/TOKEN/x"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
		if response.Code != http.StatusServiceUnavailable {
			t.Errorf("%s = %d, want 503", target, response.Code)
		}
	}
}
