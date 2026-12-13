package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	auth "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	previewaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/service"
	user "github.com/futrx-com/remote.futrx.com/internal/features/user"
)

const newTestPassword = "a brand new passphrase"

func (f *usersFixture) post(path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

// postFrom is post from a given client address, so cases that burn the
// per-address budget do not starve each other.
func (f *usersFixture) postFrom(ip, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("X-Forwarded-For", ip)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func responseCookieNamed(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// invitedLogin invites email with a password, signs in with the temporary
// password and returns it with the password-change cookie the browser holds.
func (f *usersFixture) invitedLogin(admin *http.Cookie, email string, role user.Role) (string, *http.Cookie) {
	f.t.Helper()
	invited := f.invite(admin, `{"email":"`+email+`","role":"`+string(role)+`","method":"password"}`)
	return invited.TemporaryPassword, f.loginForChangeCookie(email, invited.TemporaryPassword)
}

func (f *usersFixture) loginForChangeCookie(email, password string) *http.Cookie {
	f.t.Helper()
	rec := f.post("/auth/local/login", `{"email":"`+email+`","password":"`+password+`"}`)
	expectUsersStatus(f.t, rec, http.StatusOK)
	cookie := responseCookieNamed(rec, auth.PasswordChangeCookieName)
	if cookie == nil {
		f.t.Fatalf("no password-change cookie: %s", rec.Body.String())
	}
	return &http.Cookie{Name: cookie.Name, Value: cookie.Value}
}

func TestTemporaryPasswordLoginSetsOnlyAHostScopedChangeCookie(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	invited := f.invite(admin, `{"email":"member@example.com","role":"member","method":"password"}`)

	rec := f.post("/auth/local/login", `{"email":"Member@Example.com","password":"`+invited.TemporaryPassword+`"}`)
	expectUsersStatus(t, rec, http.StatusOK)
	if got := strings.TrimSpace(rec.Body.String()); got != `{"passwordChangeRequired":true}` {
		t.Fatalf("body = %s", got)
	}
	if session := responseCookieNamed(rec, auth.SessionCookieName); session != nil {
		t.Fatalf("a session was issued before the change: %+v", session)
	}
	if pending := responseCookieNamed(rec, auth.PendingTwoFactorCookieName); pending != nil {
		t.Fatalf("unexpected 2FA cookie: %+v", pending)
	}
	cookie := responseCookieNamed(rec, auth.PasswordChangeCookieName)
	if cookie == nil || cookie.Value == "" {
		t.Fatal("no password-change cookie")
	}
	if cookie.Name != "remote_password_change" {
		t.Fatalf("name = %q", cookie.Name)
	}
	if cookie.Domain != "" {
		t.Fatalf("Domain = %q, want host-only", cookie.Domain)
	}
	if cookie.Path != "/auth/local/password" {
		t.Fatalf("Path = %q", cookie.Path)
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("flags = %+v", cookie)
	}
	if cookie.MaxAge != int((15 * time.Minute).Seconds()) {
		t.Fatalf("MaxAge = %d", cookie.MaxAge)
	}
	for _, header := range rec.Result().Header.Values("Set-Cookie") {
		if strings.HasPrefix(header, auth.PasswordChangeCookieName+"=") && strings.Contains(strings.ToLower(header), "domain") {
			t.Fatalf("Set-Cookie carries a Domain: %s", header)
		}
	}

	// A wrong password is still the same 401 as before.
	rec = f.post("/auth/local/login", `{"email":"member@example.com","password":"not the password"}`)
	expectUsersStatus(t, rec, http.StatusUnauthorized)
	if responseCookieNamed(rec, auth.PasswordChangeCookieName) != nil {
		t.Fatal("a wrong password received a change cookie")
	}
}

func TestLocalAdminLoginIsUnchanged(t *testing.T) {
	f := newUsersFixture(t, true)
	claim := claimRequest(t, f, "owner@example.com")
	if _, err := f.auth.ClaimLocalAdmin(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	rec := f.post("/auth/local/login", `{"email":"owner@example.com","password":"`+claim.Password+`"}`)
	expectUsersStatus(t, rec, http.StatusOK)
	if responseCookieNamed(rec, auth.SessionCookieName) == nil || responseCookieNamed(rec, auth.PasswordChangeCookieName) != nil {
		t.Fatalf("cookies = %+v", rec.Result().Cookies())
	}
	status := decodeJSON[authservice.Status](t, rec)
	if !status.Authenticated || !status.IsAdmin {
		t.Fatalf("status = %+v", status)
	}
}

func TestChangeCookieAloneOpensNothing(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	_, change := f.invitedLogin(admin, "member@example.com", user.Role(""))
	// Whatever a browser would send, the platform must not honour it: the
	// cookie is attached by hand to paths it would never be sent to.
	guarded := f.mux

	for _, path := range []string{"/api/projects", "/api/admin/users", "/api/me/security", "/ws/terminal", "/ws"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(change)
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status = %d, want 401", path, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req.AddCookie(change)
	rec := httptest.NewRecorder()
	guarded.ServeHTTP(rec, req)
	if status := decodeJSON[authservice.Status](t, rec); status.Authenticated || status.Email != "" {
		t.Fatalf("/auth/me with only the change cookie = %+v", status)
	}

	verify := http.NewServeMux()
	newPreviewAccessRoutes(previewaccessservice.New(f.auth, nil)).RegisterRoutes(verify)
	for _, host := range []string{"alpha.code.remote.example.com", "alpha--3000.dev.remote.example.com"} {
		req := httptest.NewRequest(http.MethodGet, "/auth/verify", nil)
		req.Header.Set("X-Forwarded-Host", host)
		req.AddCookie(change)
		rec := httptest.NewRecorder()
		verify.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Fatal("change cookie accepted on preview host")
		}
	}
	web := newWebFixture(t, f.auth.BaseURL())
	web.auth = f.auth
	gateway := web.handler()
	host := "https://editor--project.remote.example.com/"
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req := httptest.NewRequest(method, host, nil)
		req.AddCookie(change)
		rec := httptest.NewRecorder()
		gateway.ServeHTTP(rec, req)
		if rec.Code != http.StatusFound && rec.Code != http.StatusUnauthorized {
			t.Fatalf("gateway %s: status = %d, want a login redirect or 401", method, rec.Code)
		}
		if rec.Code == http.StatusFound && !strings.HasPrefix(rec.Header().Get("Location"), "https://remote.example.com/?return_to=") {
			t.Fatalf("gateway %s: Location = %q", method, rec.Header().Get("Location"))
		}
	}
}

func TestInitialPasswordCompletesTheSignIn(t *testing.T) {
	for _, tc := range []struct {
		role    user.Role
		isAdmin bool
	}{{user.Role(""), false}, {user.RoleAdmin, true}} {
		t.Run(string(tc.role), func(t *testing.T) {
			f := newUsersFixture(t, true)
			admin := f.session("admin@example.com", user.RoleAdmin)
			temp, change := f.invitedLogin(admin, "user@example.com", tc.role)

			// Reachable with no session, through the same middleware the server uses.
			guarded := f.mux
			req := httptest.NewRequest(http.MethodPost, "/auth/local/password/initial", strings.NewReader(`{"newPassword":"`+newTestPassword+`"}`))
			req.AddCookie(change)
			rec := httptest.NewRecorder()
			guarded.ServeHTTP(rec, req)
			expectUsersStatus(t, rec, http.StatusOK)

			status := decodeJSON[authservice.Status](t, rec)
			if !status.Authenticated || status.Email != "user@example.com" || status.IsAdmin != tc.isAdmin {
				t.Fatalf("status = %+v", status)
			}
			session := responseCookieNamed(rec, auth.SessionCookieName)
			if session == nil || session.Value == "" || session.MaxAge <= 0 {
				t.Fatalf("session cookie = %+v", session)
			}
			cleared := responseCookieNamed(rec, auth.PasswordChangeCookieName)
			if cleared == nil || cleared.MaxAge >= 0 || cleared.Path != "/auth/local/password" || cleared.Domain != "" {
				t.Fatalf("change cookie not cleared host-only: %+v", cleared)
			}

			// /auth/me shows the same rights, and an admin route follows the role.
			me := f.do(http.MethodGet, "/auth/me", "", &http.Cookie{Name: session.Name, Value: session.Value})
			meStatus := decodeJSON[authservice.Status](t, me)
			if !meStatus.Authenticated || meStatus.IsAdmin != tc.isAdmin || meStatus.Email != "user@example.com" {
				t.Fatalf("/auth/me = %+v", meStatus)
			}
			wantAdminRoute := http.StatusForbidden
			if tc.isAdmin {
				wantAdminRoute = http.StatusOK
			}
			expectUsersStatus(t, f.do(http.MethodGet, "/api/admin/users", "", &http.Cookie{Name: session.Name, Value: session.Value}), wantAdminRoute)

			// The temporary password is dead and the new one signs in directly.
			expectUsersStatus(t, f.post("/auth/local/login", `{"email":"user@example.com","password":"`+temp+`"}`), http.StatusUnauthorized)
			rec = f.post("/auth/local/login", `{"email":"user@example.com","password":"`+newTestPassword+`"}`)
			expectUsersStatus(t, rec, http.StatusOK)
			if responseCookieNamed(rec, auth.SessionCookieName) == nil || responseCookieNamed(rec, auth.PasswordChangeCookieName) != nil {
				t.Fatalf("cookies = %+v", rec.Result().Cookies())
			}

			// The change token is single-use.
			rec = f.post("/auth/local/password/initial", `{"newPassword":"another passphrase!"}`, change)
			expectUsersStatus(t, rec, http.StatusBadRequest)
			if list := listUsers(t, f, admin)["user@example.com"]; list.PasswordChangePending || !list.PasswordSignIn {
				t.Fatalf("list state = %+v", list)
			}
		})
	}
}

func TestInitialPasswordRejectionsKeepTheCookie(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	temp, change := f.invitedLogin(admin, "member@example.com", user.Role(""))

	for _, tc := range []struct{ name, password string }{
		{"too short", "short"},
		{"empty", ""},
		{"same as the temporary one", temp},
		{"too long", strings.Repeat("x", 1025)},
	} {
		rec := f.post("/auth/local/password/initial", `{"newPassword":"`+tc.password+`"}`, change)
		expectUsersStatus(t, rec, http.StatusBadRequest)
		if cleared := responseCookieNamed(rec, auth.PasswordChangeCookieName); cleared != nil {
			t.Fatalf("%s: the cookie was touched: %+v", tc.name, cleared)
		}
		if responseCookieNamed(rec, auth.SessionCookieName) != nil {
			t.Fatalf("%s: a session was issued", tc.name)
		}
		if strings.Contains(rec.Body.String(), temp) {
			t.Fatalf("%s: the body echoes the temporary password", tc.name)
		}
	}
	// Malformed body: 400 too, cookie kept.
	rec := f.post("/auth/local/password/initial", `{`, change)
	expectUsersStatus(t, rec, http.StatusBadRequest)
	if responseCookieNamed(rec, auth.PasswordChangeCookieName) != nil {
		t.Fatal("a malformed body cleared the cookie")
	}
	// The same cookie still completes the change.
	expectUsersStatus(t, f.post("/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`, change), http.StatusOK)
}

// forgedChangeToken signs a payload the way the service does, to reach the
// expired and wrong-purpose cases that real time cannot.
func forgedChangeToken(domain string, payload map[string]any) string {
	body, _ := json.Marshal(payload)
	b64 := base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, []byte("test-session-key"))
	if domain != "" {
		mac.Write([]byte(domain))
		mac.Write([]byte{0})
	}
	mac.Write([]byte(b64))
	return b64 + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestInitialPasswordRefusesInvalidTokensWith400(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	_, change := f.invitedLogin(admin, "member@example.com", user.Role(""))

	payload := func(exp int64) map[string]any {
		return map[string]any{"email": "member@example.com", "sub": "password", "method": "password", "version": 1, "fp": "x", "exp": exp}
	}
	sessionValue := f.session2("other@example.com")
	last := len(change.Value) - 1
	flipped := change.Value[:last] + map[bool]string{true: "B", false: "A"}[change.Value[last] == 'A']

	for i, tc := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{"missing", nil},
		{"empty", &http.Cookie{Name: auth.PasswordChangeCookieName, Value: ""}},
		{"garbage", &http.Cookie{Name: auth.PasswordChangeCookieName, Value: "not-a-token"}},
		{"tampered signature", &http.Cookie{Name: auth.PasswordChangeCookieName, Value: flipped}},
		{"tampered payload", &http.Cookie{Name: auth.PasswordChangeCookieName, Value: "e30" + change.Value[strings.Index(change.Value, "."):]}},
		{"expired", &http.Cookie{Name: auth.PasswordChangeCookieName, Value: forgedChangeToken("password-change/v1", payload(time.Now().Add(-time.Minute).Unix()))}},
		{"signed for another purpose", &http.Cookie{Name: auth.PasswordChangeCookieName, Value: forgedChangeToken("pending-login/v1", payload(time.Now().Add(time.Hour).Unix()))}},
		{"a session in its place", &http.Cookie{Name: auth.PasswordChangeCookieName, Value: sessionValue}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cookies []*http.Cookie
			if tc.cookie != nil {
				cookies = append(cookies, tc.cookie)
			}
			rec := f.postFrom(fmt.Sprintf("198.51.100.%d", i+1), "/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`, cookies...)
			expectUsersStatus(t, rec, http.StatusBadRequest)
			if !strings.Contains(rec.Body.String(), "this sign-in step expired, sign in again") {
				t.Fatalf("body = %s", rec.Body.String())
			}
			cleared := responseCookieNamed(rec, auth.PasswordChangeCookieName)
			if cleared == nil || cleared.MaxAge >= 0 || cleared.Path != "/auth/local/password" {
				t.Fatalf("the cookie was not cleared: %+v", cleared)
			}
			if responseCookieNamed(rec, auth.SessionCookieName) != nil {
				t.Fatal("a session was issued")
			}
		})
	}
	// The genuine cookie is unaffected by all of that.
	expectUsersStatus(t, f.post("/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`, change), http.StatusOK)
}

func (f *usersFixture) session2(email string) string {
	f.t.Helper()
	return f.session(email, user.Role("")).Value
}

func TestResetInvalidatesAnOpenPasswordChange(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	temp, change := f.invitedLogin(admin, "member@example.com", user.Role(""))

	reset := decodeJSON[inviteResultBody](t, f.do(http.MethodPost, "/api/admin/users/member@example.com/temporary-password", `{}`, admin))

	rec := f.post("/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`, change)
	expectUsersStatus(t, rec, http.StatusBadRequest)
	if cleared := responseCookieNamed(rec, auth.PasswordChangeCookieName); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("not cleared: %+v", cleared)
	}
	expectUsersStatus(t, f.post("/auth/local/login", `{"email":"member@example.com","password":"`+temp+`"}`), http.StatusUnauthorized)
	// The new temporary password leads to a fresh change step.
	fresh := f.loginForChangeCookie("member@example.com", reset.TemporaryPassword)
	expectUsersStatus(t, f.post("/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`, fresh), http.StatusOK)
}

func TestInitialPasswordIsRateLimited(t *testing.T) {
	f := newUsersFixture(t, true)
	for i := 0; i < 5; i++ {
		expectUsersStatus(t, f.post("/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`), http.StatusBadRequest)
	}
	rec := f.post("/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`)
	expectUsersStatus(t, rec, http.StatusTooManyRequests)
	if rec.Header().Get("Retry-After") != "300" {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}

	// A different client address has its own budget, and the limit does not
	// spill over to the regular login.
	req := httptest.NewRequest(http.MethodPost, "/auth/local/password/initial", strings.NewReader(`{"newPassword":"`+newTestPassword+`"}`))
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	other := httptest.NewRecorder()
	f.mux.ServeHTTP(other, req)
	expectUsersStatus(t, other, http.StatusBadRequest)
	expectUsersStatus(t, f.post("/auth/local/login", `{"email":"x@example.com","password":"nope"}`), http.StatusUnauthorized)
}

func TestRejectedPasswordsDoNotConsumeTheRateLimit(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	_, change := f.invitedLogin(admin, "member@example.com", user.Role(""))
	for i := 0; i < 8; i++ {
		expectUsersStatus(t, f.post("/auth/local/password/initial", `{"newPassword":"short"}`, change), http.StatusBadRequest)
	}
	expectUsersStatus(t, f.post("/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`, change), http.StatusOK)
}

func TestPasswordChangeEndpointsRejectOtherMethods(t *testing.T) {
	f := newUsersFixture(t, true)
	for _, path := range []string{"/auth/local/password/initial", "/auth/local/password/cancel"} {
		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			req := httptest.NewRequest(method, path, nil)
			rec := httptest.NewRecorder()
			f.mux.ServeHTTP(rec, req)
			expectUsersStatus(t, rec, http.StatusMethodNotAllowed)
		}
	}
}

func TestCancelClearsTheChangeCookie(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	_, change := f.invitedLogin(admin, "member@example.com", user.Role(""))

	rec := f.post("/auth/local/password/cancel", "", change)
	expectUsersStatus(t, rec, http.StatusNoContent)
	if rec.Body.Len() != 0 {
		t.Fatalf("body = %q", rec.Body.String())
	}
	cleared := responseCookieNamed(rec, auth.PasswordChangeCookieName)
	if cleared == nil || cleared.MaxAge >= 0 || cleared.Path != "/auth/local/password" || cleared.Domain != "" ||
		!cleared.HttpOnly || !cleared.Secure || cleared.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cleared = %+v", cleared)
	}
	// Cancelling without a cookie is fine too, and needs no session.
	expectUsersStatus(t, f.post("/auth/local/password/cancel", ""), http.StatusNoContent)
	// Cancelling does not revoke the temporary password: signing in again works.
	if f.loginForChangeCookie("member@example.com", f.tempFor("member@example.com", admin)) == nil {
		t.Fatal("no cookie")
	}
}

// tempFor resets email and returns the new temporary password.
func (f *usersFixture) tempFor(email string, admin *http.Cookie) string {
	f.t.Helper()
	rec := f.do(http.MethodPost, "/api/admin/users/"+email+"/temporary-password", `{}`, admin)
	expectUsersStatus(f.t, rec, http.StatusOK)
	return decodeJSON[inviteResultBody](f.t, rec).TemporaryPassword
}

// googleCallback drives /auth/google/callback as the given Google user.
func (f *usersFixture) googleCallback(user authservice.User, extra ...*http.Cookie) *httptest.ResponseRecorder {
	f.t.Helper()
	f.oauth.user = user
	loginRec := httptest.NewRecorder()
	f.mux.ServeHTTP(loginRec, httptest.NewRequest(http.MethodGet, "/auth/google/login", nil))
	state := responseCookieNamed(loginRec, auth.StateCookieName)
	if state == nil {
		f.t.Fatalf("no state cookie: %d", loginRec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=abc&state="+url.QueryEscape(state.Value), nil)
	req.AddCookie(&http.Cookie{Name: state.Name, Value: state.Value})
	for _, c := range extra {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func TestGoogleSignInOfAPendingAccountRedirectsToTheChangeStep(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	f.invite(admin, `{"email":"member@example.com","role":"member","method":"password"}`)

	rec := f.googleCallback(authservice.User{Email: "member@example.com", Sub: "google-123"})
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != "https://remote.example.com/?passwordChangeRequired=1" {
		t.Fatalf("Location = %q", got)
	}
	if responseCookieNamed(rec, auth.SessionCookieName) != nil {
		t.Fatal("a session was issued before the change")
	}
	cookie := responseCookieNamed(rec, auth.PasswordChangeCookieName)
	if cookie == nil || cookie.Domain != "" || cookie.Path != "/auth/local/password" || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 900 {
		t.Fatalf("cookie = %+v", cookie)
	}

	// The same cookie finishes the sign-in with the Google subject.
	rec = f.post("/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`, &http.Cookie{Name: cookie.Name, Value: cookie.Value})
	expectUsersStatus(t, rec, http.StatusOK)
	status := decodeJSON[authservice.Status](t, rec)
	if !status.Authenticated || status.Email != "member@example.com" || status.Sub != "google-123" {
		t.Fatalf("status = %+v", status)
	}

	// Once changed, Google signs straight in again.
	rec = f.googleCallback(authservice.User{Email: "member@example.com", Sub: "google-123"})
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" || responseCookieNamed(rec, auth.SessionCookieName) == nil ||
		responseCookieNamed(rec, auth.PasswordChangeCookieName) != nil {
		t.Fatalf("status = %d Location = %q cookies = %+v", rec.Code, rec.Header().Get("Location"), rec.Result().Cookies())
	}
}

func TestGoogleOnlyUserResetMustChangeOnTheNextGoogleSignIn(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{"email":"g@example.com","role":"member"}`, admin), http.StatusCreated)

	rec := f.googleCallback(authservice.User{Email: "g@example.com", Sub: "google-9"})
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" || responseCookieNamed(rec, auth.SessionCookieName) == nil {
		t.Fatalf("before the reset: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	f.tempFor("g@example.com", admin)
	rec = f.googleCallback(authservice.User{Email: "g@example.com", Sub: "google-9"})
	if rec.Header().Get("Location") != "https://remote.example.com/?passwordChangeRequired=1" || responseCookieNamed(rec, auth.SessionCookieName) != nil {
		t.Fatalf("after the reset: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestInitialPasswordHandsOverToTwoFactor(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{"email":"g@example.com","role":"member"}`, admin), http.StatusCreated)

	// The Google-only user turns two-factor on while they still have a session.
	value, err := f.auth.IssueSession(context.Background(), authservice.User{Email: "g@example.com", Sub: "google-9"}, auth.SignInMethodGoogle, "", "")
	if err != nil {
		t.Fatal(err)
	}
	owner := &http.Cookie{Name: auth.SessionCookieName, Value: value}
	enroll := f.post("/api/me/security/2fa/enroll", "", owner)
	expectUsersStatus(t, enroll, http.StatusOK)
	enrolled := decodeJSON[struct {
		EnrollmentToken string `json:"enrollmentToken"`
		Secret          string `json:"secret"`
	}](t, enroll)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(enrolled.Secret)
	if err != nil {
		t.Fatal(err)
	}
	confirm := f.post("/api/me/security/2fa/confirm", `{"enrollmentToken":"`+enrolled.EnrollmentToken+`","code":"`+authservice.TOTPCode(secret, time.Now())+`"}`, owner)
	expectUsersStatus(t, confirm, http.StatusOK)

	// An administrator resets them; they sign in with the temporary password.
	temp := f.tempFor("g@example.com", admin)
	change := f.loginForChangeCookie("g@example.com", temp)

	rec := f.post("/auth/local/password/initial", `{"newPassword":"`+newTestPassword+`"}`, change)
	expectUsersStatus(t, rec, http.StatusOK)
	if got := strings.TrimSpace(rec.Body.String()); got != `{"twoFactorRequired":true}` {
		t.Fatalf("body = %s", got)
	}
	if responseCookieNamed(rec, auth.SessionCookieName) != nil {
		t.Fatal("a session was issued before the second factor")
	}
	pending := responseCookieNamed(rec, auth.PendingTwoFactorCookieName)
	if pending == nil || pending.Value == "" || pending.MaxAge <= 0 {
		t.Fatalf("pending cookie = %+v", pending)
	}
	if cleared := responseCookieNamed(rec, auth.PasswordChangeCookieName); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("change cookie not cleared: %+v", cleared)
	}

	// The second factor then yields the session.
	verify := f.post("/auth/2fa/verify", `{"code":"`+authservice.TOTPCode(secret, time.Now().Add(30*time.Second))+`"}`, &http.Cookie{Name: pending.Name, Value: pending.Value})
	expectUsersStatus(t, verify, http.StatusOK)
	if !decodeJSON[authservice.Status](t, verify).Authenticated || responseCookieNamed(verify, auth.SessionCookieName) == nil {
		t.Fatalf("verify = %s", verify.Body.String())
	}
}
