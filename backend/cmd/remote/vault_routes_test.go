package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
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

// vaultRouteProjects are the server's projects, whose container is at an
// address the test sends from.
type vaultRouteProjects struct{ *projectservice.Service }

func (vaultRouteProjects) ContainerAddresses(context.Context, project.ID) ([]string, error) {
	return []string{"10.0.0.5"}, nil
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
		Projects: vaultRouteProjects{f.projects}, Identities: vaultRouteUsers{}, Authorizer: vaultRouteUsers{}, Upstream: vaultRouteSite{},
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
	variables, err := protected.Environment(context.Background(), vault.ProjectID(f.alpha))
	if err != nil {
		t.Fatal(err)
	}
	address := strings.TrimPrefix(variables["TOKEN_URL"], "https://remote.test")
	answer := call(http.MethodGet, address+"/me?a=1", "")
	if answer.Code != http.StatusOK || answer.Body.String() != "https://api.example.com/me?a=1 Bearer "+variables["TOKEN"] {
		t.Fatalf("gateway = %d %s", answer.Code, answer.Body)
	}
	// The variable review notice belongs to a signed-in user.
	if notice := call(http.MethodGet, vault.NoticeRoute, ""); notice.Code != http.StatusUnauthorized {
		t.Fatalf("notice without a user = %d %s", notice.Code, notice.Body)
	}
	if deleted := call(http.MethodDelete, path+"/TOKEN", ""); deleted.Code != http.StatusOK {
		t.Fatalf("deleted = %d %s", deleted.Code, deleted.Body)
	}
	if answer := call(http.MethodGet, address+"/me", ""); answer.Code != http.StatusNotFound {
		t.Fatalf("after deleting it = %d", answer.Code)
	}
}

// Every agent run gets a project's protected secrets the way it gets the
// others, whoever starts it, and is told which are only placeholders.
func TestARunGetsTheProjectsProtectedSecrets(t *testing.T) {
	ctx := coreaccess.ContextWithSystemActor(context.Background())
	dir := t.TempDir()
	projects, err := projectservice.Open(dir, t.TempDir(), projectservice.ContainerDependencies{}, projectservice.WithAuthorizer(coreaccess.SystemOnlyAuthorizer{}))
	if err != nil {
		t.Fatal(err)
	}
	meta, err := projects.Create(ctx, projectservice.CreateInput{Name: "One"}, "")
	if err != nil {
		t.Fatal(err)
	}
	open := func() *vaultservice.Service {
		protected, err := vaultservice.Open(dir, filepath.Join(dir, "vault.key"), vaultservice.Dependencies{
			Projects: projects, Identities: vaultRouteUsers{}, Authorizer: vaultRouteUsers{}, BaseURL: "https://remote.test",
		})
		if err != nil {
			t.Fatal(err)
		}
		projects.SetProtectedSecrets(protected)
		return protected
	}
	protected := open()
	resolver := harnessProjectResolver{projects: projects}
	list := func() []harnessservice.ProjectSecret {
		t.Helper()
		secrets, err := resolver.ListSecrets(ctx, harnessservice.ProjectID(meta.ID))
		if err != nil {
			t.Fatal(err)
		}
		return secrets
	}
	if secrets := list(); len(secrets) != 0 {
		t.Fatalf("a project without secrets has %+v", secrets)
	}
	if _, err := protected.Save(ctx, meta.ID, "TOKEN", vaultservice.Input{Value: "a-real-credential", BaseURL: "https://api.example.com"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := projects.SetSecret(ctx, meta.ID, "PLAIN", "readable"); err != nil {
		t.Fatal(err)
	}
	environment, err := protected.Environment(ctx, meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []harnessservice.ProjectSecret{
		{Key: "PLAIN", Value: "readable"},
		{Key: "TOKEN", Value: environment["TOKEN"], Protected: true},
		{Key: "TOKEN_URL", Value: environment["TOKEN_URL"], Protected: true},
	}
	if got := list(); !slices.Equal(got, want) {
		t.Fatalf("a run gets %+v, want %+v", got, want)
	}
	if guide := projects.SecretGuide(ctx, meta.ID); !strings.Contains(guide, "`$TOKEN` for `https://api.example.com`: send requests to `$TOKEN_URL`") {
		t.Fatalf("a run is told %q", guide)
	}
	// A vault that cannot be read does not take the plain ones with it.
	if err := os.Remove(filepath.Join(dir, "vault.key")); err != nil {
		t.Fatal(err)
	}
	open()
	if got := list(); !slices.Equal(got, want[:1]) {
		t.Fatalf("without the vault a run gets %+v", got)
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

// A previously recognized credential must remain a variable after an upgrade,
// a review of the notice, and dismissal. Use the real project and vault stores.
func TestVaultReviewLeavesExistingVariablesAlone(t *testing.T) {
	ctx := coreaccess.ContextWithSystemActor(context.Background())
	dir := t.TempDir()
	projects, err := projectservice.Open(dir, t.TempDir(), projectservice.ContainerDependencies{}, projectservice.WithAuthorizer(coreaccess.SystemOnlyAuthorizer{}))
	if err != nil {
		t.Fatal(err)
	}
	const email = "owner@example.test"
	meta, err := projects.Create(ctx, projectservice.CreateInput{Name: "Shop"}, email)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(meta.Cwd, 0700); err != nil {
		t.Fatal(err)
	}
	before, err := projects.SetSecret(ctx, meta.ID, "HCLOUD_TOKEN", strings.Repeat("x", 64))
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(dir, "vault.key")
	protected, err := vaultservice.Open(dir, key, vaultservice.Dependencies{
		Projects: projects, Identities: vaultRouteUsers{}, Authorizer: vaultRouteUsers{}, BaseURL: "https://remote.test",
		Now: func() time.Time { return time.Unix(before.UpdatedAt+1, 0) },
	})
	if err != nil {
		t.Fatal(err)
	}
	projects.SetProtectedSecrets(protected)
	if err := protected.UpdateContainers(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := protected.Notice(ctx, email); err != nil || len(got) != 1 || got[0].ProjectID != meta.ID {
		t.Fatalf("expected one project to review, got %d: %v", len(got), err)
	}
	if err := protected.Dismiss(email); err != nil {
		t.Fatal(err)
	}
	if got, err := projects.ListSecrets(ctx, meta.ID); err != nil || len(got) != 1 || got[0] != before {
		t.Fatal("review changed the original variable")
	}
	if got, err := protected.List(ctx, meta.ID); err != nil || len(got) != 0 {
		t.Fatal("review should leave the vault empty")
	}
	if _, err := os.Stat(key); !os.IsNotExist(err) {
		t.Fatal("review should not create a vault key")
	}
}
