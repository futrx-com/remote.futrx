package httpmiddleware

import (
	"context"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/stores"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type authTestDirectory struct{}

func (authTestDirectory) IsAdmin(context.Context, string) (bool, error)      { return true, nil }
func (authTestDirectory) IsRegistered(context.Context, string) (bool, error) { return true, nil }
func (authTestDirectory) AddBootstrapAdmin(context.Context, string) error    { return nil }
func (authTestDirectory) FirstAdmin(context.Context) (*authservice.UserDirectoryEntry, error) {
	return &authservice.UserDirectoryEntry{Email: "admin@example.com"}, nil
}

type authTestOAuth struct{}

func (authTestOAuth) AuthCodeURL(string) string { return "https://accounts.example.com" }
func (authTestOAuth) ExchangeUser(context.Context, string) (authservice.User, error) {
	return authservice.User{}, nil
}

func TestProviderLoginGate(t *testing.T) {
	twoFactorStore, err := memoryTwoFactorStore()
	if err != nil {
		t.Fatalf("init two-factor store: %v", err)
	}
	sessionRegistryStore, err := memorySessionStore()
	if err != nil {
		t.Fatalf("init session registry store: %v", err)
	}
	auth, err := authservice.New(
		context.Background(),
		stores.NewAuthStore(t.TempDir()),
		authTestDirectory{},
		func(string, string, string) authservice.OAuthProvider { return authTestOAuth{} },
		"https://remote.example.com",
		[]byte("test-session-key"),
		twoFactorStore,
		sessionRegistryStore,
		authservice.Options{
			PendingLoginTTL:     5 * time.Minute,
			EnrollmentTTL:       10 * time.Minute,
			RecoveryCodeCount:   10,
			SessionHistoryLimit: 20,
			SetupTokenTTL:       30 * time.Minute,
		},
	)
	if err != nil {
		t.Fatalf("New auth service: %v", err)
	}

	providerReady := false
	localAdminReady := true
	handler := NewAuth(auth).
		RequireLocalAdminSetup(func() bool { return localAdminReady }).
		RequireProviderLogin(
			func() bool { return providerReady },
			"/api/claude/",
			"/ws/claude/auth-status",
			"/api/agent-auth",
			"/ws/agent-auth/",
		).
		Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
	session, err := auth.IssueSession(context.Background(), authservice.User{Email: "admin@example.com", Sub: "admin"}, authfeature.SignInMethodGoogle, "", "")
	if err != nil {
		t.Fatalf("IssueSession: %v", err)
	}

	request := func(path string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: session})
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res.Code
	}

	if got := request("/api/projects"); got != http.StatusPreconditionRequired {
		t.Fatalf("workspace status = %d, want %d", got, http.StatusPreconditionRequired)
	}
	if got := request("/api/claude/auth-status"); got != http.StatusNoContent {
		t.Fatalf("provider auth status = %d, want %d", got, http.StatusNoContent)
	}
	if got := request("/api/agent-auth"); got != http.StatusNoContent {
		t.Fatalf("agent auth catalog = %d, want %d", got, http.StatusNoContent)
	}
	if got := request("/ws/agent-auth/future-agent"); got != http.StatusNoContent {
		t.Fatalf("normalized provider stream = %d, want %d", got, http.StatusNoContent)
	}
	localAdminReady = false
	if got := request("/api/claude/auth-status"); got != http.StatusPreconditionRequired {
		t.Fatalf("provider status before local admin setup = %d, want %d", got, http.StatusPreconditionRequired)
	}
	localAdminReady = true
	providerReady = true
	if got := request("/api/projects"); got != http.StatusNoContent {
		t.Fatalf("authenticated workspace status = %d, want %d", got, http.StatusNoContent)
	}
}
