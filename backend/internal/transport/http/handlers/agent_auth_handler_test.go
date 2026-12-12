package httphandlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

type allowAgentAccountPolicy struct{}

func (allowAgentAccountPolicy) Require(context.Context, rbac.Check) error { return nil }

const missingAgentCLI = "futrx-test-agent-cli-that-does-not-exist"

var (
	testCodeRequired = errors.New("code is required")
	testNoSession    = errors.New("no login session in progress - call /api/claude/login/start first")
)

type agentAuthDeviceStatus struct {
	Authenticated bool                    `json:"authenticated"`
	DeviceLogin   harnessauth.DeviceState `json:"deviceLogin,omitempty"`
}

type agentAuthTestModules []harnessmodule.Descriptor

func (m agentAuthTestModules) Descriptors() []harnessmodule.Descriptor {
	return append([]harnessmodule.Descriptor(nil), m...)
}

func TestAgentAuthCatalogPublishesOrderedFactoryMetadata(t *testing.T) {
	handler := newTestAgentAuthHandler()
	handler.modules = agentAuthTestModules{
		{
			ID: "future-agent", Label: "Future Agent", Default: true,
			ExecutionScopes: []harnessmodule.ExecutionScope{harnessmodule.ScopeHost},
			Auth:            harnessmodule.AuthExternal, AuthInstructions: "Run future-agent login.",
		},
		{
			ID: harnessservice.ProviderCodex, Label: "Codex",
			ExecutionScopes: []harnessmodule.ExecutionScope{harnessmodule.ScopeHost, harnessmodule.ScopeProject},
			Auth:            harnessmodule.AuthManagedDevice, AuthInstructions: "Complete device login.",
			SatisfiesAccessGate: true,
		},
		{
			ID: harnessservice.ProviderID("minimax"), Label: "MiniMax",
			ExecutionScopes: []harnessmodule.ExecutionScope{harnessmodule.ScopeProject},
			Auth:            harnessmodule.AuthManagedAPIKey, AuthInstructions: "Add an API key.",
			APIKeyAuth: &harnessmodule.APIKeyAuth{
				CreateURL:       "https://platform.minimax.io/subscribe/token-plan",
				CreateLabel:     "Get a MiniMax Token Plan subscription key",
				CredentialLabel: "MiniMax Token Plan subscription key",
			},
		},
	}
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/agent-auth", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response agentAuthCatalogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Providers) != 3 || response.Providers[0].Provider != "future-agent" ||
		!response.Providers[0].Default || response.Providers[0].Authentication.Mode != harnessmodule.AuthExternal {
		t.Fatalf("providers = %#v", response.Providers)
	}
	codex := response.Providers[1]
	if codex.Provider != "codex" || codex.Authentication.Mode != harnessmodule.AuthManagedDevice ||
		!codex.Authentication.SatisfiesAccessGate || codex.Status.Authenticated {
		t.Fatalf("codex = %#v", codex)
	}
	miniMax := response.Providers[2]
	if miniMax.Authentication.Mode != harnessmodule.AuthManagedAPIKey ||
		miniMax.Authentication.APIKey == nil ||
		miniMax.Authentication.APIKey.CreateURL != "https://platform.minimax.io/subscribe/token-plan" ||
		miniMax.Authentication.APIKey.CreateLabel != "Get a MiniMax Token Plan subscription key" ||
		miniMax.Authentication.APIKey.CredentialLabel != "MiniMax Token Plan subscription key" {
		t.Fatalf("minimax = %#v", miniMax)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent-auth", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestAgentAuthStatusRoutesPreserveProviderPayloads(t *testing.T) {
	handler := newTestAgentAuthHandler()
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	tests := []struct {
		path string
		want string
	}{
		{path: "/api/claude/auth-status", want: `{"authenticated":false,"login":{"active":false}}` + "\n"},
		{path: "/api/codex/auth-status", want: `{"authenticated":false,"deviceLogin":{"active":false}}` + "\n"},
		{path: "/api/kimi/auth-status", want: `{"authenticated":false,"deviceLogin":{"active":false}}` + "\n"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodDelete, test.path, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK || rec.Body.String() != test.want {
				t.Fatalf("response = %d %q, want %d %q", rec.Code, rec.Body.String(), http.StatusOK, test.want)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
		})
	}
}

func TestAgentAuthMutationRoutesRemainPostOnly(t *testing.T) {
	handler := newTestAgentAuthHandler()
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	paths := []string{
		"/api/claude/login/start",
		"/api/claude/login/code",
		"/api/claude/login/cancel",
		"/api/codex/login/device",
		"/api/kimi/login/device",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusMethodNotAllowed || rec.Body.String() != `{"error":"method not allowed"}`+"\n" {
				t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAgentAccountRoutesExposeOnlyRedactedMetadata(t *testing.T) {
	handler := newTestAgentAuthHandler()
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	for _, provider := range []string{"claude", "codex"} {
		t.Run(provider, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(
				http.MethodPost,
				"/api/"+provider+"/accounts/activate",
				strings.NewReader(`{"accountId":"second"}`),
			))
			if rec.Code != http.StatusOK {
				t.Fatalf("activate response = %d %s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "secret") || !strings.Contains(rec.Body.String(), `"activeAccountId":"second"`) {
				t.Fatalf("activate response = %s", rec.Body.String())
			}
		})
	}
}

func TestAgentAuthAPIKeyRouteSavesAndDeletesWithoutReturningCredential(t *testing.T) {
	handler := newTestAgentAuthHandler()
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/api/minimax/login/api-key",
		strings.NewReader(`{"apiKey":" secret-key "}`),
	))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"authenticated":true,"login":{"active":false}}`+"\n" {
		t.Fatalf("save response = %d %q", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-key") {
		t.Fatal("API key leaked in response")
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/minimax/login/api-key", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"authenticated":false,"login":{"active":false}}`+"\n" {
		t.Fatalf("delete response = %d %q", rec.Code, rec.Body.String())
	}
}

func TestAgentAuthAPIKeyRouteValidatesMethodAndKey(t *testing.T) {
	handler := newTestAgentAuthHandler()
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	tests := []struct {
		method string
		body   string
		want   int
	}{
		{method: http.MethodGet, want: http.StatusMethodNotAllowed},
		{method: http.MethodPost, body: `{"apiKey":" "}`, want: http.StatusBadRequest},
	}
	for _, test := range tests {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(test.method, "/api/minimax/login/api-key", strings.NewReader(test.body)))
		if rec.Code != test.want {
			t.Fatalf("%s response = %d %q, want %d", test.method, rec.Code, rec.Body.String(), test.want)
		}
	}
}

func TestAgentAuthAPIKeyRouteMapsProviderRejectionToCallerError(t *testing.T) {
	apiKeys, err := harnessauth.NewAPIKeyService(
		context.Background(),
		harnessservice.ProviderID("minimax"),
		&agentAuthMemoryKeyStore{keys: map[harnessservice.ProviderID]string{}},
		harnessauth.APIKeyValidatorFunc(func(context.Context, string) error {
			return harnessauth.ErrAPIKeyRejected
		}),
		allowAgentAccountPolicy{},
	)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewAgentAuthHandler([]harnessauth.Binding{
		harnessauth.NewAPIKeyBinding(harnessservice.ProviderID("minimax"), apiKeys),
	}, nil)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/api/minimax/login/api-key",
		strings.NewReader(`{"apiKey":"rejected-key"}`),
	))
	if rec.Code != http.StatusBadRequest ||
		rec.Body.String() != `{"error":"API key is invalid or unauthorized"}`+"\n" {
		t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
	}
}

func TestAgentAuthAPIKeyRoutesFailClosedWithoutPolicy(t *testing.T) {
	store := &agentAuthMemoryKeyStore{keys: map[harnessservice.ProviderID]string{harnessservice.ProviderID("minimax"): "existing-key"}}
	apiKeys, err := harnessauth.NewAPIKeyService(context.Background(), harnessservice.ProviderID("minimax"), store, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewAgentAuthHandler([]harnessauth.Binding{harnessauth.NewAPIKeyBinding(harnessservice.ProviderID("minimax"), apiKeys)}, nil).RegisterRoutes(mux)
	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, "/api/minimax/login/api-key", strings.NewReader(`{"apiKey":"replacement-key"}`)))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: %d %s", method, rec.Code, rec.Body)
		}
		if store.keys[harnessservice.ProviderID("minimax")] != "existing-key" {
			t.Fatalf("%s changed denied credential", method)
		}
	}
}

func TestAgentAuthCodeErrorsKeepTheirHTTPMapping(t *testing.T) {
	tests := []struct {
		name string
		path string
		body string
		want int
		text string
	}{
		{
			name: "malformed json",
			path: "/api/claude/login/code",
			body: `{`,
			want: http.StatusBadRequest,
			text: `{"error":"invalid json: unexpected EOF"}` + "\n",
		},
		{
			name: "blank code",
			path: "/api/claude/login/code",
			body: `{"code":"  "}`,
			want: http.StatusBadRequest,
			text: `{"error":"code is required"}` + "\n",
		},
		{
			name: "missing session",
			path: "/api/claude/login/code",
			body: `{"code":"abc"}`,
			want: http.StatusBadRequest,
			text: `{"error":"no login session in progress - call /api/claude/login/start first"}` + "\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := newTestAgentAuthHandler()
			mux := http.NewServeMux()
			handler.RegisterRoutes(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body)))
			if rec.Code != test.want || rec.Body.String() != test.text {
				t.Fatalf("response = %d %q, want %d %q", rec.Code, rec.Body.String(), test.want, test.text)
			}
		})
	}
}

func TestAgentAuthOperationalErrorsAndCancelShape(t *testing.T) {
	handler := newTestAgentAuthHandler()
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	tests := []struct {
		path string
		want int
		body string
	}{
		{
			path: "/api/claude/login/start",
			want: http.StatusBadRequest,
			body: `{"error":"account label is required; use the saved-account login flow"}` + "\n",
		},
		{
			path: "/api/codex/login/device",
			want: http.StatusBadRequest,
			body: `{"error":"account label is required; use the saved-account login flow"}` + "\n",
		},
		{
			path: "/api/kimi/login/device",
			want: http.StatusInternalServerError,
			body: `{"error":"kimi CLI not found on PATH - install it first"}` + "\n",
		},
		{
			path: "/api/claude/login/cancel",
			want: http.StatusOK,
			body: `{"ok":true}` + "\n",
		},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, test.path, nil))
			if rec.Code != test.want || rec.Body.String() != test.body {
				t.Fatalf("response = %d %q, want %d %q", rec.Code, rec.Body.String(), test.want, test.body)
			}
		})
	}
}

func newTestAgentAuthHandler() *AgentAuthHandler {
	code := harnessauth.NewCodeService(harnessauth.CodeConfig{
		Command:       missingAgentCLI,
		Launcher:      missingCLILauncher{},
		Authenticated: func() bool { return false },
		NotFound:      errors.New("claude CLI not found on PATH - install it first"),
		CodeRequired:  testCodeRequired,
		NoSession:     testNoSession,
	})
	device := func(notFound string) *harnessauth.DeviceService[agentAuthDeviceStatus] {
		return harnessauth.NewDeviceService(harnessauth.DeviceConfig[agentAuthDeviceStatus]{
			Command:  missingAgentCLI,
			Launcher: missingCLILauncher{},
			NotFound: errors.New(notFound),
			BuildStatus: func() harnessauth.DeviceStatusBuilder[agentAuthDeviceStatus] {
				return func(state harnessauth.DeviceState) agentAuthDeviceStatus {
					return agentAuthDeviceStatus{DeviceLogin: state}
				}
			},
		})
	}

	apiKeys, err := harnessauth.NewAPIKeyService(context.Background(), harnessservice.ProviderID("minimax"), &agentAuthMemoryKeyStore{
		keys: map[harnessservice.ProviderID]string{},
	}, nil, allowAgentAccountPolicy{})
	if err != nil {
		panic(err)
	}

	savedAccounts := func() *agentAuthMemoryAccounts {
		return &agentAuthMemoryAccounts{
			snapshot: harnessauth.AccountsSnapshot{Items: []harnessauth.Account{
				{ID: "first", Label: "First", Active: true},
				{ID: "second", Label: "Second"},
			}, ActiveAccountID: "first"},
		}
	}
	claudeBinding := harnessauth.NewCodeBinding(harnessservice.ProviderClaude, code).WithAccounts(savedAccounts())
	codexBinding := harnessauth.NewDeviceBinding(harnessservice.ProviderCodex, device("codex CLI not found on PATH - install it first")).WithAccounts(savedAccounts())
	return NewAgentAuthHandler([]harnessauth.Binding{
		claudeBinding,
		codexBinding,
		harnessauth.NewDeviceBinding(harnessservice.ProviderKimi, device("kimi CLI not found on PATH - install it first")),
		harnessauth.NewAPIKeyBinding(harnessservice.ProviderID("minimax"), apiKeys),
	}, nil)
}

type agentAuthMemoryAccounts struct{ snapshot harnessauth.AccountsSnapshot }

func (s *agentAuthMemoryAccounts) AccountsSnapshot() harnessauth.AccountsSnapshot { return s.snapshot }
func (s *agentAuthMemoryAccounts) ImportCurrent(context.Context, string) error    { return nil }
func (s *agentAuthMemoryAccounts) StartAccountLogin(context.Context, string, string) (harnessauth.LoginSnapshot, error) {
	return harnessauth.LoginSnapshot{}, nil
}
func (s *agentAuthMemoryAccounts) ActivateAccount(_ context.Context, id string) error {
	s.snapshot.ActiveAccountID = id
	for index := range s.snapshot.Items {
		s.snapshot.Items[index].Active = s.snapshot.Items[index].ID == id
	}
	return nil
}
func (s *agentAuthMemoryAccounts) DeleteAccount(context.Context, string) error { return nil }

type agentAuthMemoryKeyStore struct {
	keys map[harnessservice.ProviderID]string
}

func (s *agentAuthMemoryKeyStore) HarnessAPIKey(_ context.Context, id harnessservice.ProviderID) (string, error) {
	return s.keys[id], nil
}

func (s *agentAuthMemoryKeyStore) SaveHarnessAPIKey(_ context.Context, id harnessservice.ProviderID, key string) error {
	s.keys[id] = key
	return nil
}

func (s *agentAuthMemoryKeyStore) DeleteHarnessAPIKey(_ context.Context, id harnessservice.ProviderID) error {
	delete(s.keys, id)
	return nil
}

// missingCLILauncher is a login launcher on a host without the agent CLIs:
// nothing is installed, so no login command ever starts.
type missingCLILauncher struct{}

func (missingCLILauncher) Installed(string) bool { return false }

func (missingCLILauncher) StartTerminal(context.Context, harnessauth.Command) (harnessauth.Terminal, error) {
	return nil, errors.New("agent CLI is not installed")
}

func (missingCLILauncher) Start(context.Context, harnessauth.Command, io.Writer) (harnessauth.Process, error) {
	return nil, errors.New("agent CLI is not installed")
}
