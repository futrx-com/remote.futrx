package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/transport"
)

// transportAllowPolicy grants every permission check.
type transportAllowPolicy struct{}

// Require allows the check.
func (transportAllowPolicy) Require(context.Context, coreaccess.Check) error { return nil }

// transportMissingCLI is a command no test machine has installed.
const transportMissingCLI = "futrx-test-agent-cli-that-does-not-exist"

var (
	transportCodeRequired = errors.New("code is required")
	transportNoSession    = errors.New("no login session in progress - call /api/claude/login/start first")
)

// transportDeviceStatus is a provider-specific device status, which the
// raw status routes must pass through unchanged.
type transportDeviceStatus struct {
	Authenticated bool             `json:"authenticated"`
	DeviceLogin   auth.DeviceState `json:"deviceLogin,omitempty"`
}

// transportModules describes the harnesses in the sign-in catalog.
type transportModules []module.Descriptor

// Descriptors returns a copy of the descriptors.
func (m transportModules) Descriptors() []module.Descriptor {
	return append([]module.Descriptor(nil), m...)
}

// transportCatalog is the part of GET /api/agent-auth the tests read.
type transportCatalog struct {
	Providers []struct {
		Provider       string `json:"provider"`
		Default        bool   `json:"default"`
		Authentication struct {
			Mode                module.AuthMode `json:"mode"`
			SatisfiesAccessGate bool            `json:"satisfiesAccessGate"`
			APIKey              *struct {
				CreateURL       string `json:"createUrl"`
				CreateLabel     string `json:"createLabel"`
				CredentialLabel string `json:"credentialLabel"`
			} `json:"apiKey"`
		} `json:"authentication"`
		LimitResetGuide *struct{ Note, URL, Label string } `json:"limitResetGuide"`
		Status          auth.Snapshot                      `json:"status"`
	} `json:"providers"`
}

func TestTransportSignInCatalogPublishesOrderedFactoryMetadata(t *testing.T) {
	mux := transportSignInMux(transportSignInBindings(), transportModules{
		{
			ID: "future-agent", Label: "Future Agent", Default: true,
			ExecutionScopes: []module.ExecutionScope{module.ScopeHost},
			Auth:            module.AuthExternal, AuthInstructions: "Run future-agent login.",
		},
		{
			ID: service.ProviderCodex, Label: "Codex",
			ExecutionScopes: []module.ExecutionScope{module.ScopeHost, module.ScopeProject},
			Auth:            module.AuthManagedDevice, AuthInstructions: "Complete device login.",
			SatisfiesAccessGate: true,
			LimitResetGuide:     &module.LimitResetGuide{Note: "Used elsewhere.", URL: "https://vendor.example/usage", Label: "Check"},
		},
		{
			ID: service.ProviderID("minimax"), Label: "MiniMax",
			ExecutionScopes: []module.ExecutionScope{module.ScopeProject},
			Auth:            module.AuthManagedAPIKey, AuthInstructions: "Add an API key.",
			APIKeyAuth: &module.APIKeyAuth{
				CreateURL:       "https://platform.minimax.io/subscribe/token-plan",
				CreateLabel:     "Get a MiniMax Token Plan subscription key",
				CredentialLabel: "MiniMax Token Plan subscription key",
			},
		},
	}, transport.Config{AuthenticationDisabled: true})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/agent-auth", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response transportCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Providers) != 3 || response.Providers[0].Provider != "future-agent" ||
		!response.Providers[0].Default || response.Providers[0].Authentication.Mode != module.AuthExternal {
		t.Fatalf("providers = %#v", response.Providers)
	}
	codex := response.Providers[1]
	if codex.Provider != "codex" || codex.Authentication.Mode != module.AuthManagedDevice ||
		!codex.Authentication.SatisfiesAccessGate || codex.Status.Authenticated {
		t.Fatalf("codex = %#v", codex)
	}
	if guide := codex.LimitResetGuide; guide == nil || guide.Note != "Used elsewhere." || guide.URL != "https://vendor.example/usage" || guide.Label != "Check" {
		t.Fatalf("limit reset guide = %+v", guide)
	}
	miniMax := response.Providers[2]
	if miniMax.LimitResetGuide != nil {
		t.Fatalf("minimax has a limit reset guide: %+v", miniMax.LimitResetGuide)
	}
	if miniMax.Authentication.Mode != module.AuthManagedAPIKey ||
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

func TestTransportSignInStatusRoutesPreserveProviderPayloads(t *testing.T) {
	mux := transportSignInMux(transportSignInBindings(), nil, transport.Config{AuthenticationDisabled: true})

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

func TestTransportSignInMutationRoutesRemainPostOnly(t *testing.T) {
	mux := transportSignInMux(transportSignInBindings(), nil, transport.Config{AuthenticationDisabled: true})

	paths := []string{
		"/api/claude/login/start",
		"/api/claude/login/code",
		"/api/claude/login/plan",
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

// TestTransportSignInRequiresAnAdministrator checks that, with
// authentication on, the sign-in flows read the caller the auth middleware
// recorded: nobody gets 401, a member 403, and an administrator through.
func TestTransportSignInRequiresAnAdministrator(t *testing.T) {
	mux := transportSignInMux(transportSignInBindings(), nil, transport.Config{})

	for _, test := range []struct {
		name   string
		caller *coreaccess.Caller
		status int
		body   string
	}{
		{"nobody", nil, http.StatusUnauthorized, `{"error":"authentication required"}`},
		{"member", &coreaccess.Caller{Email: "member@example.com"}, http.StatusForbidden, `{"error":"admin only"}`},
		{"administrator", &coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}, http.StatusOK, `{"ok":true}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/claude/login/cancel", nil)
			if test.caller != nil {
				request = request.WithContext(coretransport.WithCaller(request.Context(), *test.caller))
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, request)
			if rec.Code != test.status || rec.Body.String() != test.body+"\n" {
				t.Fatalf("response = %d %q, want %d %q", rec.Code, rec.Body.String(), test.status, test.body)
			}
		})
	}
}

// TestTransportSignInRecordsEachLoginStep checks that a login the routes
// start or cancel is recorded through the binding's audit recorder, failed
// or not.
func TestTransportSignInRecordsEachLoginStep(t *testing.T) {
	recorder := &transportAuditRecorder{}
	bindings := transportSignInBindings()
	for i := range bindings {
		bindings[i] = bindings[i].WithAudit(recorder)
	}
	mux := transportSignInMux(bindings, nil, transport.Config{AuthenticationDisabled: true})

	for _, path := range []string{"/api/claude/login/cancel", "/api/kimi/login/device"} {
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, nil))
	}

	entries := recorder.recorded()
	if len(entries) != 2 {
		t.Fatalf("entries = %#v, want 2", entries)
	}
	cancel, device := entries[0], entries[1]
	if cancel.Action != coreaudit.ActionSettingsAgentDisconnect || cancel.Target.Type != coreaudit.TargetAgent ||
		cancel.Target.ID != "claude" || cancel.Meta["step"] != "cancel" || !cancel.OK {
		t.Fatalf("cancel entry = %#v", cancel)
	}
	if device.Action != coreaudit.ActionSettingsAgentConnect || device.Target.ID != "kimi" ||
		device.Meta["step"] != "device" || device.OK || !strings.Contains(device.Error, "kimi CLI not found") {
		t.Fatalf("device entry = %#v", device)
	}
}

func TestTransportSignInAccountRoutesExposeOnlyRedactedMetadata(t *testing.T) {
	mux := transportSignInMux(transportSignInBindings(), nil, transport.Config{AuthenticationDisabled: true})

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

func TestTransportSignInAPIKeyRouteSavesAndDeletesWithoutReturningCredential(t *testing.T) {
	mux := transportSignInMux(transportSignInBindings(), nil, transport.Config{AuthenticationDisabled: true})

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

func TestTransportSignInAPIKeyRouteValidatesMethodAndKey(t *testing.T) {
	mux := transportSignInMux(transportSignInBindings(), nil, transport.Config{AuthenticationDisabled: true})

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

func TestTransportSignInAPIKeyRouteMapsProviderRejectionToCallerError(t *testing.T) {
	apiKeys, err := auth.NewAPIKeyService(
		context.Background(),
		service.ProviderID("minimax"),
		&transportMemoryKeyStore{keys: map[service.ProviderID]string{}},
		auth.APIKeyValidatorFunc(func(context.Context, string) error {
			return auth.ErrAPIKeyRejected
		}),
		transportAllowPolicy{},
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := transportSignInMux([]auth.Binding{
		auth.NewAPIKeyBinding(service.ProviderID("minimax"), apiKeys),
	}, nil, transport.Config{AuthenticationDisabled: true})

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

func TestTransportSignInAPIKeyRoutesFailClosedWithoutPolicy(t *testing.T) {
	store := &transportMemoryKeyStore{keys: map[service.ProviderID]string{service.ProviderID("minimax"): "existing-key"}}
	apiKeys, err := auth.NewAPIKeyService(context.Background(), service.ProviderID("minimax"), store, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	mux := transportSignInMux(
		[]auth.Binding{auth.NewAPIKeyBinding(service.ProviderID("minimax"), apiKeys)},
		nil, transport.Config{AuthenticationDisabled: true},
	)
	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, "/api/minimax/login/api-key", strings.NewReader(`{"apiKey":"replacement-key"}`)))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: %d %s", method, rec.Code, rec.Body)
		}
		if store.keys[service.ProviderID("minimax")] != "existing-key" {
			t.Fatalf("%s changed denied credential", method)
		}
	}
}

func TestTransportSignInCodeErrorsKeepTheirHTTPMapping(t *testing.T) {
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
			mux := transportSignInMux(transportSignInBindings(), nil, transport.Config{AuthenticationDisabled: true})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body)))
			if rec.Code != test.want || rec.Body.String() != test.text {
				t.Fatalf("response = %d %q, want %d %q", rec.Code, rec.Body.String(), test.want, test.text)
			}
		})
	}
}

func TestTransportSignInOperationalErrorsAndCancelShape(t *testing.T) {
	mux := transportSignInMux(transportSignInBindings(), nil, transport.Config{AuthenticationDisabled: true})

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

// transportSignInMux mounts the harness routes over bindings and modules.
func transportSignInMux(bindings []auth.Binding, modules transport.Modules, config transport.Config) *http.ServeMux {
	mux := http.NewServeMux()
	transport.New(transport.Services{Bindings: bindings, Modules: modules}, config).RegisterRoutes(mux)
	return mux
}

// transportSignInBindings returns a code login for Claude and device logins
// for Codex and Kimi on a host without their CLIs, the first two with saved
// accounts, and an API key login for MiniMax.
func transportSignInBindings() []auth.Binding {
	code := auth.NewCodeService(auth.CodeConfig{
		Command:       transportMissingCLI,
		Launcher:      transportMissingCLILauncher{},
		Authenticated: func() bool { return false },
		NotFound:      errors.New("claude CLI not found on PATH - install it first"),
		CodeRequired:  transportCodeRequired,
		NoSession:     transportNoSession,
	})
	device := func(notFound string) *auth.DeviceService[transportDeviceStatus] {
		return auth.NewDeviceService(auth.DeviceConfig[transportDeviceStatus]{
			Command:  transportMissingCLI,
			Launcher: transportMissingCLILauncher{},
			NotFound: errors.New(notFound),
			BuildStatus: func() auth.DeviceStatusBuilder[transportDeviceStatus] {
				return func(state auth.DeviceState) transportDeviceStatus {
					return transportDeviceStatus{DeviceLogin: state}
				}
			},
		})
	}

	apiKeys, err := auth.NewAPIKeyService(context.Background(), service.ProviderID("minimax"), &transportMemoryKeyStore{
		keys: map[service.ProviderID]string{},
	}, nil, transportAllowPolicy{})
	if err != nil {
		panic(err)
	}

	savedAccounts := func() *transportMemoryAccounts {
		return &transportMemoryAccounts{
			snapshot: auth.AccountsSnapshot{Items: []auth.Account{
				{ID: "first", Label: "First", Active: true},
				{ID: "second", Label: "Second"},
			}, ActiveAccountID: "first"},
		}
	}
	return []auth.Binding{
		auth.NewCodeBinding(service.ProviderClaude, code).WithAccounts(savedAccounts()),
		auth.NewDeviceBinding(service.ProviderCodex, device("codex CLI not found on PATH - install it first")).WithAccounts(savedAccounts()),
		auth.NewDeviceBinding(service.ProviderKimi, device("kimi CLI not found on PATH - install it first")),
		auth.NewAPIKeyBinding(service.ProviderID("minimax"), apiKeys),
	}
}

// transportMemoryAccounts is a provider's saved accounts in memory.
type transportMemoryAccounts struct{ snapshot auth.AccountsSnapshot }

// AccountsSnapshot returns the saved accounts.
func (s *transportMemoryAccounts) AccountsSnapshot() auth.AccountsSnapshot { return s.snapshot }

// ImportCurrent does nothing.
func (s *transportMemoryAccounts) ImportCurrent(context.Context, string) error { return nil }

// StartAccountLogin returns an idle login.
func (s *transportMemoryAccounts) StartAccountLogin(context.Context, string, string) (auth.LoginSnapshot, error) {
	return auth.LoginSnapshot{}, nil
}

// ActivateAccount makes id the active account.
func (s *transportMemoryAccounts) ActivateAccount(_ context.Context, id string) error {
	s.snapshot.ActiveAccountID = id
	for index := range s.snapshot.Items {
		s.snapshot.Items[index].Active = s.snapshot.Items[index].ID == id
	}
	return nil
}

// DeleteAccount does nothing.
func (s *transportMemoryAccounts) DeleteAccount(context.Context, string) error { return nil }

// transportMemoryKeyStore keeps API keys in memory.
type transportMemoryKeyStore struct {
	mu   sync.Mutex
	keys map[service.ProviderID]string
}

// HarnessAPIKey returns id's key.
func (s *transportMemoryKeyStore) HarnessAPIKey(_ context.Context, id service.ProviderID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keys[id], nil
}

// SaveHarnessAPIKey saves id's key.
func (s *transportMemoryKeyStore) SaveHarnessAPIKey(_ context.Context, id service.ProviderID, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys == nil {
		s.keys = map[service.ProviderID]string{}
	}
	s.keys[id] = key
	return nil
}

// DeleteHarnessAPIKey removes id's key.
func (s *transportMemoryKeyStore) DeleteHarnessAPIKey(_ context.Context, id service.ProviderID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.keys, id)
	return nil
}

// transportMissingCLILauncher is a login launcher on a host without the
// agent CLIs: nothing is installed, so no login command ever starts.
type transportMissingCLILauncher struct{}

// Installed reports that nothing is installed.
func (transportMissingCLILauncher) Installed(string) bool { return false }

// StartTerminal fails.
func (transportMissingCLILauncher) StartTerminal(context.Context, auth.Command) (auth.Terminal, error) {
	return nil, errors.New("agent CLI is not installed")
}

// Start fails.
func (transportMissingCLILauncher) Start(context.Context, auth.Command, io.Writer) (auth.Process, error) {
	return nil, errors.New("agent CLI is not installed")
}

// transportAuditRecorder keeps the audit entries it is given.
type transportAuditRecorder struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

// Record keeps entry.
func (r *transportAuditRecorder) Record(_ context.Context, entry coreaudit.Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, entry)
}

// recorded returns the entries kept so far.
func (r *transportAuditRecorder) recorded() []coreaudit.Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]coreaudit.Entry(nil), r.entries...)
}
