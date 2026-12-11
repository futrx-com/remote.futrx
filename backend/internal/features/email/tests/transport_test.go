package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/transport"
)

type fakeEmailStore struct {
	cfg *service.SMTPConfiguration
}

func (f *fakeEmailStore) Configuration(context.Context) (*service.SMTPConfiguration, error) {
	return f.cfg, nil
}
func (f *fakeEmailStore) Save(_ context.Context, cfg service.SMTPConfiguration) error {
	f.cfg = &cfg
	return nil
}
func (f *fakeEmailStore) Delete(context.Context) error {
	f.cfg = nil
	return nil
}

type fakeEmailSender struct {
	verifyErr error
	sendErr   error
}

func (f *fakeEmailSender) Verify(context.Context, service.SMTPConfiguration) error {
	return f.verifyErr
}
func (f *fakeEmailSender) Send(context.Context, service.SMTPConfiguration, service.Message) error {
	return f.sendErr
}

// newEmailTestHandler builds the handler over a real email service with a
// fake store and sender. admins says which callers are administrators, as
// the auth middleware would record them.
func newEmailTestHandler(t *testing.T, admins map[string]bool) (*transport.Handler, map[string]bool, *fakeEmailStore, *fakeEmailSender) {
	t.Helper()
	store := &fakeEmailStore{}
	sender := &fakeEmailSender{}
	return transport.New(service.New(store, sender)), admins, store, sender
}

// sessionRequest builds a request from the signed-in caller email, carrying
// the caller the auth middleware would attach.
func sessionRequest(t *testing.T, admins map[string]bool, email, method, path string, body any) *http.Request {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, path, reader)
	return request.WithContext(coretransport.WithCaller(request.Context(), coreaccess.Caller{
		Email:   email,
		IsAdmin: admins[email],
	}))
}

func validSaveBody() map[string]any {
	return map[string]any{
		"host":           "smtp.example.com",
		"port":           587,
		"tlsMode":        "starttls",
		"authentication": "plain",
		"username":       "mailer@example.com",
		"password":       "s3cret-value",
		"fromAddress":    "mailer@example.com",
	}
}

func TestEmailSettingsHandlerAuthorization(t *testing.T) {
	handler, admins, _, _ := newEmailTestHandler(t, map[string]bool{"admin@example.com": true, "member@example.com": false})
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	t.Run("no session returns 401", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/admin/email", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("signed-in non-admin returns 403", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, sessionRequest(t, admins, "member@example.com", http.MethodGet, "/api/admin/email", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403, body = %s", rec.Code, rec.Body.String())
		}
	})
}

func TestEmailSettingsHandlerValidation(t *testing.T) {
	handler, admins, store, _ := newEmailTestHandler(t, map[string]bool{"admin@example.com": true})
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	body := validSaveBody()
	body["host"] = "https://smtp.example.com/path"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, sessionRequest(t, admins, "admin@example.com", http.MethodPut, "/api/admin/email", body))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body = %s", rec.Code, rec.Body.String())
	}
	if store.cfg != nil {
		t.Fatalf("smtp configuration was saved despite invalid input: %+v", store.cfg)
	}
}

func TestEmailSettingsHandlerUnrecognizedEnum(t *testing.T) {
	handler, admins, store, _ := newEmailTestHandler(t, map[string]bool{"admin@example.com": true})
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	body := validSaveBody()
	body["tlsMode"] = "wrapped-in-magic"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, sessionRequest(t, admins, "admin@example.com", http.MethodPut, "/api/admin/email", body))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body = %s", rec.Code, rec.Body.String())
	}
	if store.cfg != nil {
		t.Fatalf("smtp configuration was saved despite an unrecognized tlsMode: %+v", store.cfg)
	}
}

func TestEmailSettingsHandlerVerificationFailure(t *testing.T) {
	handler, admins, store, sender := newEmailTestHandler(t, map[string]bool{"admin@example.com": true})
	sender.verifyErr = errors.New("535 authentication failed")
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, sessionRequest(t, admins, "admin@example.com", http.MethodPut, "/api/admin/email", validSaveBody()))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502, body = %s", rec.Code, rec.Body.String())
	}
	if store.cfg != nil {
		t.Fatalf("smtp configuration was saved despite failed verification: %+v", store.cfg)
	}
}

func TestEmailSettingsHandlerDelete(t *testing.T) {
	handler, admins, _, _ := newEmailTestHandler(t, map[string]bool{"admin@example.com": true})
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, sessionRequest(t, admins, "admin@example.com", http.MethodDelete, "/api/admin/email", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204, body = %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, sessionRequest(t, admins, "admin@example.com", http.MethodDelete, "/api/admin/email", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("second delete status = %d, want 204 (idempotent), body = %s", rec.Code, rec.Body.String())
	}
}

func TestEmailSettingsHandlerMethodNotAllowed(t *testing.T) {
	handler, admins, _, _ := newEmailTestHandler(t, map[string]bool{"admin@example.com": true})
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, sessionRequest(t, admins, "admin@example.com", http.MethodPatch, "/api/admin/email", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405, body = %s", rec.Code, rec.Body.String())
	}
}

func TestEmailSettingsHandlerGetUnconfigured(t *testing.T) {
	handler, admins, _, _ := newEmailTestHandler(t, map[string]bool{"admin@example.com": true})
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, sessionRequest(t, admins, "admin@example.com", http.MethodGet, "/api/admin/email", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "configuration") {
		t.Errorf("unconfigured response carries a configuration object: %s", body)
	}
}

func TestEmailSettingsHandlerGetOmitsPassword(t *testing.T) {
	handler, admins, store, _ := newEmailTestHandler(t, map[string]bool{"admin@example.com": true})
	store.cfg = &service.SMTPConfiguration{
		Host: "smtp.example.com", Port: 587, TLSMode: email.TLSModeSTARTTLS,
		Authentication: email.AuthenticationPlain, Username: "admin@example.com",
		Password: "abcdefghijklmnop", FromAddress: "admin@example.com",
	}
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, sessionRequest(t, admins, "admin@example.com", http.MethodGet, "/api/admin/email", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "passwordConfigured") {
		t.Errorf("response missing passwordConfigured field: %s", body)
	}
	if strings.Contains(body, "abcdefghijklmnop") || strings.Contains(body, `"password"`) {
		t.Errorf("response leaks the password: %s", body)
	}
}

func TestEmailTestSendHandler(t *testing.T) {
	configured := &service.SMTPConfiguration{
		Host: "smtp.example.com", Port: 587, TLSMode: email.TLSModeSTARTTLS,
		Authentication: email.AuthenticationPlain, Username: "admin@example.com",
		Password: "abcdefghijklmnop", FromAddress: "admin@example.com",
	}
	to := map[string]string{"to": "someone@example.com"}
	admins := map[string]bool{"admin@example.com": true}
	for _, tc := range []struct {
		name    string
		caller  string
		method  string
		body    any
		cfg     *service.SMTPConfiguration
		sendErr error
		status  int
		want    string
	}{
		{"sends", "admin@example.com", http.MethodPost, to, configured, nil, http.StatusOK, `"sent":true`},
		{"not configured", "admin@example.com", http.MethodPost, to, nil, nil, http.StatusConflict, "email: not configured"},
		{"invalid recipient", "admin@example.com", http.MethodPost, map[string]string{"to": "not-an-address"}, configured, nil, http.StatusBadRequest, "email: invalid recipient"},
		{"server refuses", "admin@example.com", http.MethodPost, to, configured, errors.New("550 rejected"), http.StatusBadGateway, "email: send failed"},
		{"malformed body", "admin@example.com", http.MethodPost, "not an object", configured, nil, http.StatusBadRequest, "invalid request"},
		{"wrong method", "admin@example.com", http.MethodGet, nil, configured, nil, http.StatusMethodNotAllowed, "method not allowed"},
		{"member", "member@example.com", http.MethodPost, to, configured, nil, http.StatusForbidden, "admin only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, _, store, sender := newEmailTestHandler(t, admins)
			store.cfg = tc.cfg
			sender.sendErr = tc.sendErr
			mux := http.NewServeMux()
			handler.RegisterRoutes(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, sessionRequest(t, admins, tc.caller, tc.method, "/api/admin/email/test", tc.body))
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("status = %d %s, want %d containing %q", rec.Code, rec.Body, tc.status, tc.want)
			}
		})
	}

	rec := httptest.NewRecorder()
	handler, _, _, _ := newEmailTestHandler(t, admins)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/admin/email/test", strings.NewReader(`{"to":"a@example.com"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("without a caller status = %d, want 401", rec.Code)
	}
}
