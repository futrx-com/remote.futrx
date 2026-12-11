package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/stores"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	permission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	auth "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// actorTestDirectory registers only member@example.com, matching case- and
// whitespace-insensitively like the real user directory.
type actorTestDirectory struct{ authTestDirectory }

func (actorTestDirectory) IsAdmin(context.Context, string) (bool, error) { return false, nil }
func (actorTestDirectory) IsRegistered(_ context.Context, email string) (bool, error) {
	return strings.ToLower(strings.TrimSpace(email)) == "member@example.com", nil
}

func newActorTestAuth(t *testing.T) *authservice.Service {
	t.Helper()
	authStore, twoFactorStore, sessionRegistryStore, err := stores.NewAuthStores(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	authService, err := authservice.New(
		context.Background(),
		authStore,
		actorTestDirectory{},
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
		t.Fatal(err)
	}
	return authService
}

func TestWrapAttachesTheAuthenticatedActorAfterRegistrationIsVerified(t *testing.T) {
	authService := newActorTestAuth(t)
	var got permission.Actor
	var found bool
	handler := newAuthMiddleware(authService).Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, found = permission.ActorFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	session, err := authService.IssueSession(
		context.Background(), authservice.User{Email: "Member@Example.com", Sub: "member"},
		auth.SignInMethodGoogle, "", "",
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/api/projects", "/ws/terminal"} {
		found = false
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: session})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		if response.Code != http.StatusNoContent {
			t.Fatalf("%s status = %d, want %d", path, response.Code, http.StatusNoContent)
		}
		if !found || got.Email != "member@example.com" || got.IsSystem() {
			t.Fatalf("%s actor = %+v (found %v), want the normalized member", path, got, found)
		}
	}
}

func TestWrapNeverForwardsAnActorForRejectedOrUnauthenticatedRequests(t *testing.T) {
	authService := newActorTestAuth(t)
	reached := false
	handler := newAuthMiddleware(authService).Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		if _, ok := permission.ActorFromContext(r.Context()); ok && r.URL.Path != "/" {
			t.Errorf("%s: an actor was attached to an unauthenticated request", r.URL.Path)
		}
	}))
	unregistered, err := authService.IssueSession(
		context.Background(), authservice.User{Email: "stranger@example.com", Sub: "stranger"},
		auth.SignInMethodGoogle, "", "",
	)
	if err != nil {
		t.Fatal(err)
	}

	anonymous := httptest.NewRecorder()
	handler.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "/api/projects", nil))
	if anonymous.Code != http.StatusUnauthorized || reached {
		t.Fatalf("anonymous: status = %d, reached = %v", anonymous.Code, reached)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: unregistered})
	rejected := httptest.NewRecorder()
	handler.ServeHTTP(rejected, request)
	if rejected.Code != http.StatusUnauthorized || reached {
		t.Fatalf("unregistered: status = %d, reached = %v", rejected.Code, reached)
	}

	// Static assets and auth routes pass through without an actor.
	reached = false
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/auth/me", nil))
	if !reached {
		t.Fatal("/auth/me was not passed through")
	}
}

func TestWrapDoesNotTrustAnActorAlreadyInTheRequestContext(t *testing.T) {
	authService := newActorTestAuth(t)
	var got permission.Actor
	handler := newAuthMiddleware(authService).Wrap(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got, _ = permission.ActorFromContext(r.Context())
	}))
	session, err := authService.IssueSession(
		context.Background(), authservice.User{Email: "member@example.com", Sub: "member"},
		auth.SignInMethodGoogle, "", "",
	)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	request = request.WithContext(permission.ContextWithSystemActor(request.Context()))
	request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: session})

	handler.ServeHTTP(httptest.NewRecorder(), request)

	if got.IsSystem() || got.Email != "member@example.com" {
		t.Fatalf("actor = %+v, want the authenticated member, not a pre-seeded system actor", got)
	}
}

func TestWrapAttachesTheCallerForFeatureHandlers(t *testing.T) {
	authService := newActorTestAuth(t)
	var got coreaccess.Caller
	var found bool
	handler := newAuthMiddleware(authService).Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, found = coretransport.CallerFrom(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	session, err := authService.IssueSession(
		context.Background(), authservice.User{Email: " Member@Example.com ", Sub: "member"},
		auth.SignInMethodGoogle, "", "",
	)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/me/settings", nil)
	request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: session})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	want := coreaccess.Caller{Email: "member@example.com", Sub: "member"}
	if response.Code != http.StatusNoContent || !found || got != want {
		t.Fatalf("status = %d, caller = %+v (found %t), want %+v", response.Code, got, found, want)
	}

	found = false
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/me/settings", nil))
	if found {
		t.Fatal("a request without a session must not reach the handler with a caller")
	}
}
