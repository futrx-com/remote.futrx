package transport

import (
	"context"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	authstorage "github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
	previewaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/service"
	previewaccesstransport "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/transport"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	authtransport "github.com/futrx-com/remote.futrx.com/internal/features/auth/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	userstorage "github.com/futrx-com/remote.futrx.com/internal/features/user/storage"
	httpmiddleware "github.com/futrx-com/remote.futrx.com/internal/transport/http/middleware"
)

// authGoldenFile is the recorded response of every auth route. Regenerate it
// with UPDATE_AUTH_GOLDEN=1 only when a behavior change is intended.
const authGoldenFile = "testdata/auth_routes.golden.json"

// authRoutesDirectory is the user directory the auth service consults,
// backed by the real user service.
type authRoutesDirectory struct {
	users *userservice.Service
}

// IsAdmin reports whether email is a directory administrator.
func (d authRoutesDirectory) IsAdmin(ctx context.Context, email string) (bool, error) {
	return d.users.IsAdmin(ctx, email)
}

// IsRegistered reports whether email is in the directory.
func (d authRoutesDirectory) IsRegistered(ctx context.Context, email string) (bool, error) {
	return d.users.IsRegistered(ctx, email)
}

// AddBootstrapAdmin adds the first administrator.
func (d authRoutesDirectory) AddBootstrapAdmin(ctx context.Context, email string) error {
	_, err := d.users.Add(ctx, email, user.RoleAdmin, "")
	return err
}

// FirstAdmin returns the oldest administrator.
func (d authRoutesDirectory) FirstAdmin(ctx context.Context) (*authservice.UserDirectoryEntry, error) {
	list, err := d.users.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range list {
		if u.Role == user.RoleAdmin {
			return &authservice.UserDirectoryEntry{Email: u.Email}, nil
		}
	}
	return nil, nil
}

// authRoutesOAuth is a Google provider whose next sign-in returns next.
type authRoutesOAuth struct {
	mu   *sync.Mutex
	next *authservice.User
}

// AuthCodeURL returns a fixed consent URL carrying state.
func (o authRoutesOAuth) AuthCodeURL(state string) string {
	return "https://accounts.example.com/consent?state=" + state
}

// ExchangeUser returns the user the test queued.
func (o authRoutesOAuth) ExchangeUser(_ context.Context, code string) (authservice.User, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if code == "bad" || o.next == nil {
		return authservice.User{}, fmt.Errorf("exchange refused")
	}
	return *o.next, nil
}

// authRoutesAudit records every audit entry.
type authRoutesAudit struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

// Record keeps entry.
func (a *authRoutesAudit) Record(_ context.Context, entry coreaudit.Entry) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, entry)
}

// authGoldenStep is one recorded request and its normalized response.
type authGoldenStep struct {
	Name     string            `json:"name"`
	Request  string            `json:"request"`
	Status   int               `json:"status"`
	Headers  map[string]string `json:"headers,omitempty"`
	Cookies  []string          `json:"cookies,omitempty"`
	Body     any               `json:"body,omitempty"`
	Audit    []string          `json:"audit,omitempty"`
	Location string            `json:"location,omitempty"`
}

// authNormalizer replaces values that change from run to run with stable
// placeholders.
type authNormalizer struct {
	aliases map[string]string
	order   []string
	count   int
}

// authHTTPDate matches the dates in Expires cookie attributes.
var authHTTPDate = regexp.MustCompile(`[A-Z][a-z]{2}, \d{2} [A-Z][a-z]{2} \d{4} \d{2}:\d{2}:\d{2} GMT`)

// authGeneratedCookies and authGeneratedFields name the cookies and JSON
// fields whose values are generated anew on every run.
var (
	authGeneratedCookies = map[string]bool{"remote_session": true, "remote_2fa_pending": true, "remote_oauth_state": true}
	authGeneratedFields  = map[string]bool{"enrollmentToken": true, "secret": true, "recoveryCodes": true, "sid": true}
)

// alias gives each occurrence of a generated value its own placeholder, so
// the numbering does not depend on whether two tokens issued in the same
// second happen to be equal. Later text containing the value shows its
// latest placeholder.
func (n *authNormalizer) alias(value string) string {
	if value == "" {
		return ""
	}
	n.count++
	a := fmt.Sprintf("<dyn%d>", n.count)
	if _, seen := n.aliases[value]; !seen {
		n.order = append(n.order, value)
	}
	n.aliases[value] = a
	return a
}

// scrub replaces every known dynamic value inside s and any HTTP date.
func (n *authNormalizer) scrub(s string) string {
	known := append([]string(nil), n.order...)
	sort.Slice(known, func(i, j int) bool { return len(known[i]) > len(known[j]) })
	for _, v := range known {
		if len(v) >= 6 {
			s = strings.ReplaceAll(s, v, n.aliases[v])
		}
	}
	return authHTTPDate.ReplaceAllString(s, "<date>")
}

// value normalizes a decoded JSON value.
func (n *authNormalizer) value(key string, v any) any {
	switch v := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := map[string]any{}
		for _, k := range keys {
			out[k] = n.value(k, v[k])
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = n.value(key, item)
		}
		return out
	case float64:
		if v >= 1e9 {
			return "<time>"
		}
		return v
	case string:
		if authGeneratedFields[key] {
			return n.alias(v)
		}
		if strings.HasPrefix(v, "otpauth://") {
			return n.scrub(n.otpauth(v))
		}
		return n.scrub(v)
	}
	return v
}

// otpauth registers the secret inside a provisioning URI.
func (n *authNormalizer) otpauth(uri string) string {
	if i := strings.Index(uri, "secret="); i >= 0 {
		rest := uri[i+len("secret="):]
		if j := strings.IndexByte(rest, '&'); j >= 0 {
			rest = rest[:j]
		}
		n.alias(rest)
	}
	return uri
}

// TestAuthRoutesMatchTheGolden drives every auth route through the auth
// middleware and compares each normalized response, cookie, redirect, and
// audit entry with the recorded golden file.
func TestAuthRoutesMatchTheGolden(t *testing.T) {
	ctx := context.Background()
	base := "https://remote.example.com"

	users, err := userstorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	userService := userservice.New(users)
	twoFactor, err := authstorage.NewTwoFactorStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := authstorage.NewSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oauth := authRoutesOAuth{mu: &sync.Mutex{}, next: new(authservice.User)}
	auditLog := &authRoutesAudit{}
	auth, err := authservice.New(
		ctx, authstorage.New(t.TempDir()), authRoutesDirectory{users: userService},
		func(string, string, string) authservice.OAuthProvider { return oauth },
		base, []byte("auth-routes-session-key"), twoFactor, sessions,
		authservice.Options{
			PendingLoginTTL: 5 * time.Minute, EnrollmentTTL: 10 * time.Minute, RecoveryCodeCount: 4,
			SessionHistoryLimit: 5, SetupTokenTTL: 30 * time.Minute,
		},
		authservice.WithAudit(auditLog),
	)
	if err != nil {
		t.Fatal(err)
	}
	setupToken, err := auth.EnsureSetupToken(ctx)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	authtransport.New(auth).RegisterRoutes(mux)
	previewaccesstransport.New(previewaccessservice.New(auth, nil)).RegisterRoutes(mux)
	server := httpmiddleware.NewAuth(auth).RequireLocalAdminSetup(auth.LocalAdminConfigured).Wrap(mux)

	norm := &authNormalizer{aliases: map[string]string{}}
	norm.alias(setupToken)
	jar := map[string]string{}
	var steps []authGoldenStep
	audited := 0

	send := func(name, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		request.RemoteAddr = "192.0.2.10:4000"
		for k, v := range headers {
			request.Header.Set(k, v)
		}
		for name, value := range jar {
			request.AddCookie(&http.Cookie{Name: name, Value: value})
		}
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, request)

		response := recorder.Result()
		step := authGoldenStep{Name: name, Request: method + " " + norm.scrub(target), Status: response.StatusCode}
		for _, cookie := range response.Cookies() {
			if cookie.MaxAge < 0 || cookie.Value == "" {
				delete(jar, cookie.Name)
			} else {
				jar[cookie.Name] = cookie.Value
				if authGeneratedCookies[cookie.Name] {
					norm.alias(cookie.Value)
				}
			}
		}
		for _, raw := range response.Header.Values("Set-Cookie") {
			step.Cookies = append(step.Cookies, norm.scrub(raw))
		}
		if location := response.Header.Get("Location"); location != "" {
			if i := strings.Index(location, "state="); i >= 0 {
				norm.alias(location[i+len("state="):])
			}
			step.Location = norm.scrub(location)
		}
		if ct := response.Header.Get("Content-Type"); ct != "" {
			step.Headers = map[string]string{"Content-Type": ct}
		}
		raw := recorder.Body.Bytes()
		var decoded any
		if len(raw) > 0 && json.Unmarshal(raw, &decoded) == nil {
			step.Body = norm.value("", decoded)
		} else if len(raw) > 0 {
			step.Body = norm.scrub(string(raw))
		}
		auditLog.mu.Lock()
		for _, entry := range auditLog.entries[audited:] {
			line := fmt.Sprintf("%s target=%s:%s ok=%t actor=%s admin=%t", entry.Action, entry.Target.Type, entry.Target.ID, entry.OK, entry.Actor.Email, entry.Actor.IsAdmin)
			if entry.Error != "" {
				line += " error=" + entry.Error
			}
			if len(entry.Meta) > 0 {
				keys := make([]string, 0, len(entry.Meta))
				for k := range entry.Meta {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					line += fmt.Sprintf(" %s=%v", k, entry.Meta[k])
				}
			}
			step.Audit = append(step.Audit, norm.scrub(line))
		}
		audited = len(auditLog.entries)
		auditLog.mu.Unlock()
		steps = append(steps, step)
		return recorder
	}
	post := func(name, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		return send(name, http.MethodPost, target, body, map[string]string{"Content-Type": "application/json"})
	}
	decode := func(recorder *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %q: %v", recorder.Body, err)
		}
		return body
	}
	totp := func(secret []byte, skew int) string {
		return authservice.TOTPCode(secret, time.Now().Add(time.Duration(skew)*30*time.Second))
	}

	// Before anyone claims the server.
	send("status before claim", http.MethodGet, "/auth/me", "", nil)
	send("security before claim", http.MethodGet, "/api/me/security", "", nil)
	post("login before claim", "/auth/local/login", `{"email":"owner@example.com","password":"correct horse battery"}`)
	post("claim with a wrong token", "/auth/local/claim", `{"email":"owner@example.com","password":"correct horse battery","setupToken":"wrong"}`)
	post("claim with a short password", "/auth/local/claim", `{"email":"owner@example.com","password":"short","setupToken":"`+setupToken+`"}`)
	send("claim with GET", http.MethodGet, "/auth/local/claim", "", nil)
	post("claim", "/auth/local/claim", `{"email":"Owner@Example.com","password":"correct horse battery","setupToken":"`+setupToken+`"}`)
	send("status after claim", http.MethodGet, "/auth/me", "", nil)
	post("claim again", "/auth/local/claim", `{"email":"other@example.com","password":"correct horse battery","setupToken":"`+setupToken+`"}`)

	// Password sign-in.
	post("logout", "/auth/logout", "")
	send("status after logout", http.MethodGet, "/auth/me", "", nil)
	post("login with a wrong password", "/auth/local/login", `{"email":"owner@example.com","password":"wrong password here"}`)
	post("login with bad json", "/auth/local/login", `{`)
	post("login", "/auth/local/login", `{"email":"owner@example.com","password":"correct horse battery"}`)
	send("login with GET", http.MethodGet, "/auth/local/login", "", nil)

	// Two-factor enrollment and the Security tab.
	send("security summary", http.MethodGet, "/api/me/security", "", nil)
	enroll := decode(post("enroll", "/api/me/security/2fa/enroll", ""))
	enrollmentToken, _ := enroll["enrollmentToken"].(string)
	secret := authSecretFrom(t, enroll)
	post("confirm with a wrong code", "/api/me/security/2fa/confirm", `{"enrollmentToken":"`+enrollmentToken+`","code":"000000"}`)
	confirm := decode(post("confirm", "/api/me/security/2fa/confirm", `{"enrollmentToken":"`+enrollmentToken+`","code":"`+totp(secret, -1)+`"}`))
	recovery := authRecoveryCodes(t, confirm)
	post("enroll again", "/api/me/security/2fa/enroll", "")
	post("preferences with bad json", "/api/me/security/preferences", `{`)
	post("preferences", "/api/me/security/preferences", `{"singleSessionEnabled":true,"historyEnabled":true,"recoveryCodeAlertEnabled":true}`)
	send("security summary with preferences", http.MethodGet, "/api/me/security", "", nil)
	send("preferences with GET", http.MethodGet, "/api/me/security/preferences", "", nil)

	// Signing in again needs the second factor.
	post("logout before two-factor sign-in", "/auth/logout", "")
	post("login needing two-factor", "/auth/local/login", `{"email":"owner@example.com","password":"correct horse battery"}`)
	post("two-factor with a wrong code", "/auth/2fa/verify", `{"code":"000000"}`)
	post("two-factor with a recovery code", "/auth/2fa/verify", `{"code":"`+recovery[0]+`"}`)
	send("status with an alert", http.MethodGet, "/auth/me", "", nil)
	post("acknowledge the alert", "/api/me/security/alerts/ack", "")
	send("status after acknowledging", http.MethodGet, "/auth/me", "", nil)
	post("regenerate with a wrong code", "/api/me/security/2fa/recovery-codes/regenerate", `{"code":"000000"}`)
	post("regenerate", "/api/me/security/2fa/recovery-codes/regenerate", `{"code":"`+totp(secret, 0)+`"}`)
	post("two-factor cancel", "/auth/2fa/cancel", "")
	post("two-factor without a pending login", "/auth/2fa/verify", `{"code":"`+totp(secret, 0)+`"}`)
	post("disable with a wrong code", "/api/me/security/2fa/disable", `{"code":"000000"}`)
	post("disable", "/api/me/security/2fa/disable", `{"code":"`+totp(secret, 1)+`"}`)
	send("security summary after disabling", http.MethodGet, "/api/me/security", "", nil)

	// Google sign-in.
	send("google config", http.MethodGet, "/api/admin/auth/google", "", nil)
	send("google config with a bad body", http.MethodPut, "/api/admin/auth/google", `{"clientId":"","clientSecret":""}`, nil)
	send("google config save", http.MethodPut, "/api/admin/auth/google", `{"clientId":"client-id.example","clientSecret":"client-secret-value"}`, nil)
	send("google config after saving", http.MethodGet, "/api/admin/auth/google", "", nil)
	send("google config with DELETE", http.MethodDelete, "/api/admin/auth/google", "", nil)
	if _, err := userService.Add(ctx, "member@example.com", "", "owner@example.com"); err != nil {
		t.Fatal(err)
	}
	post("logout before google", "/auth/logout", "")
	send("google config signed out", http.MethodGet, "/api/admin/auth/google", "", nil)
	send("google login", http.MethodGet, "/auth/google/login?return_to="+base+"/projects/demo", "", nil)
	state := jar[authfeature.StateCookieName]
	send("google callback with a wrong state", http.MethodGet, "/auth/google/callback?state=wrong&code=ok", "", nil)
	send("google login again", http.MethodGet, "/auth/google/login", "", nil)
	state = jar[authfeature.StateCookieName]
	send("google callback refused exchange", http.MethodGet, "/auth/google/callback?state="+state+"&code=bad", "", nil)
	send("google login for a stranger", http.MethodGet, "/auth/google/login", "", nil)
	state = jar[authfeature.StateCookieName]
	*oauth.next = authservice.User{Email: "stranger@example.com", Sub: "stranger-sub"}
	send("google callback for a stranger", http.MethodGet, "/auth/google/callback?state="+state+"&code=ok", "", nil)
	send("google login for the local administrator", http.MethodGet, "/auth/google/login", "", nil)
	state = jar[authfeature.StateCookieName]
	*oauth.next = authservice.User{Email: "owner@example.com", Sub: "owner-sub"}
	send("google callback for the local administrator", http.MethodGet, "/auth/google/callback?state="+state+"&code=ok", "", nil)
	send("google login for a member", http.MethodGet, "/auth/google/login?return_to="+base+"/projects/demo", "", nil)
	state = jar[authfeature.StateCookieName]
	*oauth.next = authservice.User{Email: "member@example.com", Sub: "member-sub", Name: "Member"}
	send("google callback for a member", http.MethodGet, "/auth/google/callback?state="+state+"&code=ok", "", nil)
	send("status as a member", http.MethodGet, "/auth/me", "", nil)
	send("google config as a member", http.MethodGet, "/api/admin/auth/google", "", nil)
	send("security summary as a member", http.MethodGet, "/api/me/security", "", nil)
	send("google login with an unsafe return", http.MethodGet, "/auth/google/login?return_to=https://evil.example.net/", "", nil)

	// The forward-auth check the edge proxy calls.
	send("verify signed in", http.MethodGet, "/auth/verify", "", map[string]string{"X-Forwarded-Host": "remote.example.com", "X-Forwarded-Uri": "/"})
	post("logout before verify", "/auth/logout", "")
	send("verify signed out", http.MethodGet, "/auth/verify", "", map[string]string{"X-Forwarded-Host": "remote.example.com", "X-Forwarded-Uri": "/x", "X-Forwarded-Proto": "https"})
	send("security signed out", http.MethodGet, "/api/me/security", "", nil)

	got, err := json.MarshalIndent(steps, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("UPDATE_AUTH_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(authGoldenFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(authGoldenFile, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(authGoldenFile)
	if err != nil {
		t.Fatalf("read %s (run with UPDATE_AUTH_GOLDEN=1 to record it): %v", authGoldenFile, err)
	}
	if string(got) != string(want) {
		gotLines, wantLines := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(gotLines) && i < len(wantLines); i++ {
			if gotLines[i] != wantLines[i] {
				t.Fatalf("auth routes differ from %s at line %d:\n got: %s\nwant: %s", authGoldenFile, i+1, gotLines[i], wantLines[i])
			}
		}
		t.Fatalf("auth routes differ from %s in length: got %d lines, want %d", authGoldenFile, len(gotLines), len(wantLines))
	}
}

// authSecretFrom decodes the base32 TOTP secret from an enrollment response.
func authSecretFrom(t *testing.T, enroll map[string]any) []byte {
	t.Helper()
	for _, key := range []string{"secret"} {
		if encoded, ok := enroll[key].(string); ok && encoded != "" {
			secret, err := authBase32(encoded)
			if err != nil {
				t.Fatalf("decode secret: %v", err)
			}
			return secret
		}
	}
	uri, _ := enroll["otpauthUrl"].(string)
	if i := strings.Index(uri, "secret="); i >= 0 {
		rest := uri[i+len("secret="):]
		if j := strings.IndexByte(rest, '&'); j >= 0 {
			rest = rest[:j]
		}
		secret, err := authBase32(rest)
		if err != nil {
			t.Fatalf("decode secret: %v", err)
		}
		return secret
	}
	t.Fatalf("no TOTP secret in enrollment response %v", enroll)
	return nil
}

// authRecoveryCodes returns the recovery codes from a confirm response.
func authRecoveryCodes(t *testing.T, confirm map[string]any) []string {
	t.Helper()
	raw, _ := confirm["recoveryCodes"].([]any)
	codes := make([]string, 0, len(raw))
	for _, code := range raw {
		if s, ok := code.(string); ok {
			codes = append(codes, s)
		}
	}
	if len(codes) == 0 {
		t.Fatalf("no recovery codes in confirm response %v", confirm)
	}
	return codes
}

// authBase32 decodes an unpadded, case-insensitive base32 TOTP secret.
func authBase32(encoded string) ([]byte, error) {
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimRight(encoded, "=")))
}
