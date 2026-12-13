package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
)

// fakeSessions signs in whoever sends an X-Session header; admin@example.com
// is the administrator and outsider@example.com is not registered.
type fakeSessions struct{}

func (fakeSessions) Session(r *http.Request) (string, string, error) {
	email := r.Header.Get("X-Session")
	if email == "" {
		return "", "", errors.New("no session")
	}
	return email, "sub-" + email, nil
}

// IsAdmin and IsRegistered normalize the email, as the auth service does.
func (fakeSessions) IsAdmin(_ context.Context, email string) (bool, error) {
	return strings.EqualFold(strings.TrimSpace(email), "admin@example.com"), nil
}

func (fakeSessions) IsRegistered(_ context.Context, email string) (bool, error) {
	return !strings.EqualFold(strings.TrimSpace(email), "outsider@example.com"), nil
}

// seen is what the wrapped handler received.
type seen struct {
	called  bool
	caller  coreaccess.Caller
	hasCall bool
	actor   bool
	audit   coreaudit.Caller
}

func record(s *seen) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.called = true
		s.caller, s.hasCall = coretransport.CallerFrom(r.Context())
		_, s.actor = coreaccess.ActorFromContext(r.Context())
		s.audit, _ = coreaudit.CallerFrom(r.Context())
	})
}

func serve(h http.Handler, path, session string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("User-Agent", "test-agent")
	if session != "" {
		r.Header.Set("X-Session", session)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestWrapGatesTheAPIAndRecordsTheCaller(t *testing.T) {
	var s seen
	h := NewAuth(fakeSessions{}).Wrap(record(&s))
	for _, tc := range []struct {
		path, session string
		status        int
	}{
		{"/api/chats", "", http.StatusUnauthorized},
		{"/ws/chat/x", "", http.StatusUnauthorized},
		{"/api/chats", "outsider@example.com", http.StatusUnauthorized},
	} {
		s = seen{}
		if w := serve(h, tc.path, tc.session); w.Code != tc.status || s.called {
			t.Fatalf("%s as %q = %d (handler called %v), want %d", tc.path, tc.session, w.Code, s.called, tc.status)
		}
	}
	s = seen{}
	if w := serve(h, "/api/chats", " Admin@Example.com "); w.Code != http.StatusOK || !s.called {
		t.Fatalf("signed-in administrator = %d", w.Code)
	}
	if s.caller != (coreaccess.Caller{Email: "admin@example.com", Sub: "sub- Admin@Example.com ", IsAdmin: true}) || !s.actor ||
		s.audit.UserAgent != "test-agent" || !s.audit.Actor.IsAdmin {
		t.Fatalf("recorded caller %+v actor %v audit %+v", s.caller, s.actor, s.audit)
	}
}

func TestWrapPassesOtherPathsWithoutACaller(t *testing.T) {
	var s seen
	h := NewAuth(fakeSessions{}).Wrap(record(&s))
	for _, path := range []string{"/", "/assets/app.js", "/auth/login"} {
		s = seen{}
		if w := serve(h, path, "member@example.com"); w.Code != http.StatusOK || !s.called || s.hasCall || s.actor {
			t.Fatalf("%s = %d, caller %v actor %v", path, w.Code, s.hasCall, s.actor)
		}
	}
	// Auth routes carry the request half of the audit caller only.
	s = seen{}
	serve(h, "/auth/login", "")
	if s.audit.UserAgent != "test-agent" || s.audit.Actor.Email != "" {
		t.Fatalf("auth route audit caller = %+v", s.audit)
	}
}

func TestWrapHoldsTheAPIUntilSetupAndProviderLogin(t *testing.T) {
	var s seen
	ready, signedIn := false, false
	h := NewAuth(fakeSessions{}).
		RequireLocalAdminSetup(func() bool { return ready }).
		RequireProviderLogin(func() bool { return signedIn }, "/api/agent-auth").
		Wrap(record(&s))
	if w := serve(h, "/api/chats", "member@example.com"); w.Code != http.StatusPreconditionRequired {
		t.Fatalf("before setup = %d", w.Code)
	}
	ready = true
	if w := serve(h, "/api/chats", "member@example.com"); w.Code != http.StatusPreconditionRequired {
		t.Fatalf("before provider login = %d", w.Code)
	}
	if w := serve(h, "/api/agent-auth/status", "member@example.com"); w.Code != http.StatusOK {
		t.Fatalf("provider login route before provider login = %d", w.Code)
	}
	signedIn = true
	if w := serve(h, "/api/chats", "member@example.com"); w.Code != http.StatusOK {
		t.Fatalf("after setup and provider login = %d", w.Code)
	}
}

func TestIdentifyRecordsASignedInCallerWithoutGating(t *testing.T) {
	var s seen
	h := NewAuth(fakeSessions{}).Identify(record(&s))
	if w := serve(h, "/apps/x", ""); w.Code != http.StatusOK || !s.called || s.hasCall {
		t.Fatalf("anonymous = %d, caller %v", w.Code, s.hasCall)
	}
	s = seen{}
	serve(h, "/apps/x", "outsider@example.com")
	if !s.hasCall || s.caller.Email != "outsider@example.com" || s.caller.IsAdmin || !s.actor {
		t.Fatalf("unregistered caller = %+v actor %v", s.caller, s.actor)
	}
}
