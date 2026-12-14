package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/transport"
	"github.com/gorilla/websocket"
)

func TestTransportSocketInitialStatusPayloads(t *testing.T) {
	bindings, _ := transportSocketBindings()
	mux := http.NewServeMux()
	transport.NewSocket(bindings, nil).RegisterRoutes(mux, websocket.Upgrader{})
	server := httptest.NewServer(mux)
	defer server.Close()

	tests := []struct {
		path string
		want string
	}{
		{path: "/ws/claude/auth-status", want: `{"authenticated":false,"login":{"active":false}}` + "\n"},
		{path: "/ws/codex/auth-status", want: `{"authenticated":false,"deviceLogin":{"active":false}}` + "\n"},
		{path: "/ws/kimi/auth-status", want: `{"authenticated":false,"deviceLogin":{"active":false}}` + "\n"},
		{path: "/ws/minimax/auth-status", want: `{"authenticated":false}` + "\n"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			conn, _, err := websocket.DefaultDialer.Dial(transportWebSocketURL(server.URL, test.path), nil)
			if err != nil {
				t.Fatalf("Dial: %v", err)
			}
			defer conn.Close()
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			_, payload, err := conn.ReadMessage()
			if err != nil {
				t.Fatalf("ReadMessage: %v", err)
			}
			if string(payload) != test.want {
				t.Fatalf("payload = %q, want %q", payload, test.want)
			}
		})
	}
}

func TestTransportSocketStreamsBroadcasts(t *testing.T) {
	bindings, code := transportSocketBindings()
	mux := http.NewServeMux()
	transport.NewSocket(bindings, nil).RegisterRoutes(mux, websocket.Upgrader{})
	server := httptest.NewServer(mux)
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial(transportWebSocketURL(server.URL, "/ws/claude/auth-status"), nil)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn.ReadMessage(); err != nil {
		t.Fatalf("read initial status: %v", err)
	}

	code.Broadcast()
	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read broadcast: %v", err)
	}
	want := `{"authenticated":false,"login":{"active":false}}` + "\n"
	if string(payload) != want {
		t.Fatalf("broadcast payload = %q, want %q", payload, want)
	}
}

func TestTransportSocketExposesNormalizedProviderStream(t *testing.T) {
	bindings, _ := transportSocketBindings()
	mux := http.NewServeMux()
	transport.NewSocket(bindings, nil).RegisterRoutes(mux, websocket.Upgrader{})
	server := httptest.NewServer(mux)
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial(transportWebSocketURL(server.URL, "/ws/agent-auth/codex"), nil)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	want := `{"authenticated":false,"login":{"active":false}}` + "\n"
	if string(payload) != want {
		t.Fatalf("normalized payload = %q, want %q", payload, want)
	}
}

func TestTransportSocketUnavailableRoutesKeepProviderError(t *testing.T) {
	bindings := []auth.Binding{
		auth.NewCodeBinding(service.ProviderClaude, nil),
		auth.NewDeviceBinding[transportDeviceStatus](service.ProviderCodex, nil),
		auth.NewDeviceBinding[transportDeviceStatus](service.ProviderKimi, nil),
	}
	mux := http.NewServeMux()
	transport.NewSocket(bindings, nil).RegisterRoutes(mux, websocket.Upgrader{})

	for _, id := range []service.ProviderID{service.ProviderClaude, service.ProviderCodex, service.ProviderKimi} {
		t.Run(string(id), func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ws/"+string(id)+"/auth-status", nil))
			want := string(id) + " auth stream unavailable\n"
			if rec.Code != http.StatusServiceUnavailable || rec.Body.String() != want {
				t.Fatalf("response = %d %q, want %d %q", rec.Code, rec.Body.String(), http.StatusServiceUnavailable, want)
			}
		})
	}
}

// transportStreamPolicy lets member@example.com use the provider's team
// account until it is revoked, and denies everything else.
type transportStreamPolicy struct {
	revoked  atomic.Bool
	provider service.ProviderID
}

// Require applies the policy.
func (p *transportStreamPolicy) Require(ctx context.Context, check coreaccess.Check) error {
	actor, ok := coreaccess.ActorFromContext(ctx)
	if !ok || actor.Email != "member@example.com" {
		return coreaccess.ErrActorRequired
	}
	if check.Permission == auth.PermissionAccountUse && check.Scope.ID == string(p.provider)+":team" && !p.revoked.Load() {
		return nil
	}
	return coreaccess.ErrDenied
}

// transportStreamAccounts is a provider's saved accounts: a private one, the
// active one, and a team one.
type transportStreamAccounts struct{ auth.AccountController }

// AccountsSnapshot returns the two accounts.
func (transportStreamAccounts) AccountsSnapshot() auth.AccountsSnapshot {
	return auth.AccountsSnapshot{ActiveAccountID: "private", Items: []auth.Account{{ID: "private", Label: "Private label"}, {ID: "team", Label: "Team"}}}
}

func TestTransportSocketFiltersAndRefreshesRevocationWithoutProviderEvents(t *testing.T) {
	for _, provider := range []service.ProviderID{service.ProviderClaude, service.ProviderCodex, service.ProviderID("minimax"), service.ProviderKimi} {
		t.Run(string(provider), func(t *testing.T) {
			t.Parallel()
			transportTestAccountStatusStream(t, provider)
		})
	}
}

// transportTestAccountStatusStream checks that a member cannot open the
// raw status stream, sees only the team account on the normalized one, and
// loses it on the next periodic refresh once it is revoked.
func transportTestAccountStatusStream(t *testing.T, provider service.ProviderID) {
	bindings, _ := transportSocketBindings()
	for i := range bindings {
		if bindings[i].ID() == provider {
			bindings[i] = bindings[i].WithAccounts(transportStreamAccounts{})
		}
	}
	policy := &transportStreamPolicy{provider: provider}
	access := accountaccess.New(policy, bindings)
	mux := http.NewServeMux()
	transport.NewSocket(bindings, access).RegisterRoutes(mux, websocket.Upgrader{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(coreaccess.ContextWithActor(r.Context(), coreaccess.UserActor("member@example.com"))))
	}))
	defer server.Close()
	raw, response, err := websocket.DefaultDialer.Dial(transportWebSocketURL(server.URL, "/ws/"+string(provider)+"/auth-status"), nil)
	if raw != nil {
		raw.Close()
	}
	if err == nil || response == nil || response.StatusCode != 403 {
		t.Fatalf("raw status must require management: %v %v", response, err)
	}
	conn, _, err := websocket.DefaultDialer.Dial(transportWebSocketURL(server.URL, "/ws/agent-auth/"+string(provider)), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "private") || !strings.Contains(string(payload), "team") {
		t.Fatalf("filtered initial payload: %s", payload)
	}
	policy.revoked.Store(true)
	// No provider Broadcast: the periodic policy refresh must remove the account.
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	_, payload, err = conn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	var snapshot auth.Snapshot
	if err := json.Unmarshal(payload, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Accounts == nil || len(snapshot.Accounts.Items) != 0 || snapshot.Authenticated {
		t.Fatalf("revoked stream: %s", payload)
	}
}

// transportSocketBindings returns code, device, and API key logins that
// are signed out, and the code service so a test can broadcast on it.
func transportSocketBindings() ([]auth.Binding, *auth.CodeService) {
	code := auth.NewCodeService(auth.CodeConfig{Authenticated: func() bool { return false }})
	device := func() *auth.DeviceService[transportDeviceStatus] {
		return auth.NewDeviceService(auth.DeviceConfig[transportDeviceStatus]{
			Authenticated: func() bool { return false },
			BuildStatus: func() auth.DeviceStatusBuilder[transportDeviceStatus] {
				return func(state auth.DeviceState) transportDeviceStatus {
					return transportDeviceStatus{DeviceLogin: state}
				}
			},
			NotFound: errors.New("not found"),
		})
	}
	apiKeys, err := auth.NewAPIKeyService(context.Background(), service.ProviderID("minimax"), &transportMemoryKeyStore{}, nil, nil)
	if err != nil {
		panic(err)
	}
	return []auth.Binding{
		auth.NewCodeBinding(service.ProviderClaude, code),
		auth.NewDeviceBinding(service.ProviderCodex, device()),
		auth.NewDeviceBinding(service.ProviderKimi, device()),
		auth.NewAPIKeyBinding(service.ProviderID("minimax"), apiKeys),
	}, code
}

// transportWebSocketURL returns the ws:// URL of path on the test server.
func transportWebSocketURL(serverURL, path string) string {
	return "ws" + strings.TrimPrefix(serverURL, "http") + path
}
