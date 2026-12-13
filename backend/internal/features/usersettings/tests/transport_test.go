package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/transport"
)

// newMux serves the feature.
func newMux(t *testing.T) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	transport.New(service.New(&memoryRepo{}, everyProvider{})).RegisterRoutes(mux)
	return mux
}

// serve sends a request from a signed-in user, with the caller the auth
// middleware would attach.
func serve(mux *http.ServeMux, method, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "/api/me/settings", strings.NewReader(body))
	request = request.WithContext(coretransport.WithCaller(request.Context(), coreaccess.Caller{
		Email: "user@example.com",
		Sub:   "user-1",
	}))
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

func decodeSettings(t *testing.T, recorder *httptest.ResponseRecorder) usersettings.Settings {
	t.Helper()
	var settings usersettings.Settings
	if err := json.NewDecoder(recorder.Body).Decode(&settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	return settings
}

func decodeError(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	return body["error"]
}

func TestGetReturnsDefaultsBeforeAnyUpdate(t *testing.T) {
	recorder := serve(newMux(t), http.MethodGet, "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if got := decodeSettings(t, recorder).Appearance.Theme; got != usersettings.ThemeSystem {
		t.Fatalf("theme = %q, want %q", got, usersettings.ThemeSystem)
	}
}

func TestPatchPersistsTheme(t *testing.T) {
	mux := newMux(t)

	patched := serve(mux, http.MethodPatch, `{"appearance":{"theme":"dark"}}`)
	if patched.Code != http.StatusOK {
		t.Fatalf("patch status = %d, want %d", patched.Code, http.StatusOK)
	}
	if got := decodeSettings(t, patched).Appearance.Theme; got != usersettings.ThemeDark {
		t.Fatalf("patched theme = %q, want %q", got, usersettings.ThemeDark)
	}

	reread := serve(mux, http.MethodGet, "")
	if got := decodeSettings(t, reread).Appearance.Theme; got != usersettings.ThemeDark {
		t.Fatalf("theme after reload = %q, want %q", got, usersettings.ThemeDark)
	}
}

func TestPatchRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		message string
	}{
		{name: "malformed json", body: `{`, message: "invalid json"},
		{name: "unknown theme", body: `{"appearance":{"theme":"neon"}}`, message: usersettings.ErrInvalidTheme.Error()},
		{name: "unknown chat mode", body: `{"chat":{"mode":"turbo"}}`, message: usersettings.ErrInvalidChatMode.Error()},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := serve(newMux(t), http.MethodPatch, test.body)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
			}
			if got := decodeError(t, recorder); got != test.message {
				t.Fatalf("error = %q, want %q", got, test.message)
			}
		})
	}
}

func TestRejectsUnsupportedMethod(t *testing.T) {
	recorder := serve(newMux(t), http.MethodDelete, "")
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
}

func TestRejectsRequestWithoutSession(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/me/settings", nil)
	recorder := httptest.NewRecorder()
	newMux(t).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
	if got := decodeError(t, recorder); got != "authentication required" {
		t.Fatalf("error = %q, want %q", got, "authentication required")
	}
}
