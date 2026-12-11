package transport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	authstorage "github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"

	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	emailservice "github.com/futrx-com/remote.futrx.com/internal/features/email/service"
	emailstorage "github.com/futrx-com/remote.futrx.com/internal/features/email/storage"
	emailtransport "github.com/futrx-com/remote.futrx.com/internal/features/email/transport"
	pushservice "github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	pushstorage "github.com/futrx-com/remote.futrx.com/internal/features/push/storage"
	pushtransport "github.com/futrx-com/remote.futrx.com/internal/features/push/transport"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	usagestorage "github.com/futrx-com/remote.futrx.com/internal/features/usage/storage"
	usagetransport "github.com/futrx-com/remote.futrx.com/internal/features/usage/transport"
	usersettingsservice "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	usersettingsstorage "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/storage"
	usersettingstransport "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/transport"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/service/harness/module"
	httpmiddleware "github.com/futrx-com/remote.futrx.com/internal/transport/http/middleware"
)

// callerDirectory registers admin@example.com as an administrator and
// member@example.com as a member.
type callerDirectory struct{}

func (callerDirectory) IsAdmin(_ context.Context, email string) (bool, error) {
	return strings.EqualFold(strings.TrimSpace(email), "admin@example.com"), nil
}

func (callerDirectory) IsRegistered(_ context.Context, email string) (bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	return email == "admin@example.com" || email == "member@example.com", nil
}

func (callerDirectory) AddBootstrapAdmin(context.Context, string) error { return nil }

func (callerDirectory) FirstAdmin(context.Context) (*authservice.UserDirectoryEntry, error) {
	return &authservice.UserDirectoryEntry{Email: "admin@example.com"}, nil
}

// callerOAuth is an OAuth provider that is never used to sign in.
type callerOAuth struct{}

func (callerOAuth) AuthCodeURL(string) string { return "https://accounts.example.com" }

func (callerOAuth) ExchangeUser(context.Context, string) (authservice.User, error) {
	return authservice.User{}, nil
}

// noSMTP is an SMTP sender that never reaches a server.
type noSMTP struct{}

func (noSMTP) Verify(context.Context, email.SMTPConfiguration) error { return nil }

func (noSMTP) Send(context.Context, email.SMTPConfiguration, emailservice.Message) error {
	return nil
}

// noWebPush is a Web Push sender that never reaches a push service.
type noWebPush struct{}

func (noWebPush) PublicKey() string { return "test-public-key" }

func (noWebPush) Send(context.Context, push.Subscription, []byte, bool) error { return nil }

// anyProvider is a provider catalog where every provider is installed.
type anyProvider struct{}

func (anyProvider) HasProvider(string) bool                                 { return true }
func (anyProvider) SupportsScope(string, harnessmodule.ExecutionScope) bool { return true }
func (anyProvider) DefaultProvider(harnessmodule.ExecutionScope) harness.ProviderID {
	return ""
}

// The auth middleware records the caller and the migrated features read it.
// This drives real session cookies through the real middleware into both
// features' real handlers, services, and file stores.
func TestFeaturesReadTheCallerTheAuthMiddlewareRecords(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	twoFactor, err := authstorage.NewTwoFactorStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := authstorage.NewSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth, err := authservice.New(
		ctx, authstorage.New(t.TempDir()), callerDirectory{},
		func(string, string, string) authservice.OAuthProvider { return callerOAuth{} },
		"https://remote.example.com", []byte("test-session-key"), twoFactor, sessions,
		authservice.Options{
			PendingLoginTTL: 5 * time.Minute, EnrollmentTTL: 10 * time.Minute, RecoveryCodeCount: 10,
			SessionHistoryLimit: 20, SetupTokenTTL: 30 * time.Minute,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	settingsStore, err := usersettingsstorage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := usagestorage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	usersettingstransport.New(usersettingsservice.New(settingsStore, anyProvider{})).RegisterRoutes(mux)
	usagetransport.New(usageservice.New(ledger, nil, nil)).RegisterRoutes(mux)
	emailtransport.New(emailservice.New(emailstorage.New(dataDir), noSMTP{})).RegisterRoutes(mux)
	pushStore, err := pushstorage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	pushtransport.New(pushservice.New(pushStore, noWebPush{}), pushservice.NewPresence(time.Now)).RegisterRoutes(mux)
	server := httpmiddleware.NewAuth(auth).Wrap(mux)

	signIn := func(email, sub string) string {
		t.Helper()
		cookie, err := auth.IssueSession(ctx, authservice.User{Email: email, Sub: sub}, authfeature.SignInMethodGoogle, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return cookie
	}
	member := signIn("Member@Example.com", "member-sub")
	admin := signIn("admin@example.com", "admin-sub")

	send := func(cookie, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != "" {
			request.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: cookie})
		}
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, request)
		return recorder
	}
	theme := func(recorder *httptest.ResponseRecorder) string {
		t.Helper()
		var settings usersettings.Settings
		if err := json.Unmarshal(recorder.Body.Bytes(), &settings); err != nil {
			t.Fatalf("decode %s: %v", recorder.Body, err)
		}
		return string(settings.Appearance.Theme)
	}

	// Settings are keyed by the session subject the middleware recorded, and
	// each user only ever sees their own.
	if got := send(member, http.MethodPatch, "/api/me/settings", `{"appearance":{"theme":"dark"}}`); got.Code != http.StatusOK {
		t.Fatalf("member PATCH = %d %s", got.Code, got.Body)
	}
	if got := send(admin, http.MethodPatch, "/api/me/settings", `{"appearance":{"theme":"light"}}`); got.Code != http.StatusOK {
		t.Fatalf("admin PATCH = %d %s", got.Code, got.Body)
	}
	if got := send(member, http.MethodGet, "/api/me/settings", ""); got.Code != http.StatusOK || theme(got) != "dark" {
		t.Fatalf("member GET = %d %s, want dark", got.Code, got.Body)
	}
	if got := send(admin, http.MethodGet, "/api/me/settings", ""); got.Code != http.StatusOK || theme(got) != "light" {
		t.Fatalf("admin GET = %d %s, want light", got.Code, got.Body)
	}
	sum := sha256.Sum256([]byte("sub:member-sub"))
	if _, err := os.Stat(filepath.Join(dataDir, "user-settings", "sha256-"+hex.EncodeToString(sum[:])+".json")); err != nil {
		t.Fatalf("member settings file is not keyed by the session subject: %v", err)
	}

	// The usage service sees the administrator flag the middleware recorded.
	if got := send(member, http.MethodGet, "/api/admin/usage/prices", ""); got.Code != http.StatusForbidden ||
		!strings.Contains(got.Body.String(), "administrator access required") {
		t.Fatalf("member prices = %d %s, want 403", got.Code, got.Body)
	}
	if got := send(admin, http.MethodGet, "/api/admin/usage/prices", ""); got.Code != http.StatusOK {
		t.Fatalf("admin prices = %d %s", got.Code, got.Body)
	}
	if got := send(admin, http.MethodPut, "/api/admin/usage/prices",
		`{"currency":"USD","models":[{"match":"x","inputPerMTok":1,"outputPerMTok":2}]}`); got.Code != http.StatusOK {
		t.Fatalf("admin PUT prices = %d %s", got.Code, got.Body)
	}
	if got := send(member, http.MethodGet, "/api/usage/summary", ""); got.Code != http.StatusOK {
		t.Fatalf("member summary = %d %s", got.Code, got.Body)
	}

	// The email service sees the administrator flag too.
	if got := send(member, http.MethodGet, "/api/admin/email", ""); got.Code != http.StatusForbidden ||
		!strings.Contains(got.Body.String(), "admin only") {
		t.Fatalf("member email settings = %d %s, want 403 admin only", got.Code, got.Body)
	}
	if got := send(admin, http.MethodGet, "/api/admin/email", ""); got.Code != http.StatusOK ||
		!strings.Contains(got.Body.String(), `"configured":false`) {
		t.Fatalf("admin email settings = %d %s, want 200 unconfigured", got.Code, got.Body)
	}
	if got := send(admin, http.MethodPut, "/api/admin/email",
		`{"host":"smtp.example.com","port":587,"tlsMode":"starttls","authentication":"plain","username":"u@example.com","password":"secret-value","fromAddress":"u@example.com"}`); got.Code != http.StatusOK ||
		strings.Contains(got.Body.String(), "secret-value") {
		t.Fatalf("admin PUT email settings = %d %s", got.Code, got.Body)
	}
	if info, err := os.Stat(filepath.Join(dataDir, "smtp.json")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("smtp.json = %v, %v; want it saved with mode 0600", info, err)
	}

	// Push devices are registered to the account the middleware recorded.
	subscription := `{"endpoint":"https://push.example.com/member-device","keys":{"p256dh":"BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU","auth":"AAAAAAAAAAAAAAAAAAAAAA"}}`
	if got := send(member, http.MethodPost, "/api/push/subscriptions", subscription); got.Code != http.StatusNoContent {
		t.Fatalf("member subscribe = %d %s", got.Code, got.Body)
	}
	if got := send(member, http.MethodGet, "/api/push/config", ""); got.Code != http.StatusOK ||
		!strings.Contains(got.Body.String(), `"subscribed":true`) {
		t.Fatalf("member push config = %d %s, want subscribed", got.Code, got.Body)
	}
	if got := send(admin, http.MethodGet, "/api/push/config", ""); got.Code != http.StatusOK ||
		!strings.Contains(got.Body.String(), `"subscribed":false`) {
		t.Fatalf("admin push config = %d %s, want not subscribed", got.Code, got.Body)
	}
	if stored, err := pushStore.List(ctx, "member@example.com"); err != nil || len(stored) != 1 {
		t.Fatalf("member devices = %+v, %v; want the one registered", stored, err)
	}

	// Without a session the middleware refuses before any feature runs.
	for _, path := range []string{"/api/me/settings", "/api/usage/summary", "/api/admin/usage/prices", "/api/admin/email", "/api/push/config"} {
		if got := send("", http.MethodGet, path, ""); got.Code != http.StatusUnauthorized {
			t.Fatalf("%s without a session = %d, want 401", path, got.Code)
		}
	}

	// Files were replaced through core/storage without leaving temporaries.
	for _, dir := range []string{"", "user-settings", "usage", "push-subscriptions"} {
		entries, err := os.ReadDir(filepath.Join(dataDir, dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".tmp") {
				t.Fatalf("temporary file left behind: %s/%s", dir, entry.Name())
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(dataDir, "usage", "prices.json"))
	if err != nil || !strings.Contains(string(data), `"match": "x"`) || !strings.HasSuffix(string(data), "}\n") {
		t.Fatalf("prices.json = %q, %v", data, err)
	}
	info, err := os.Stat(filepath.Join(dataDir, "usage", "prices.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("prices.json mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
}
