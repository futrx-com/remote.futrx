package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/transport"
)

func TestGoogleAttemptRequiresPairingCodeAndPollSecret(t *testing.T) {
	svc, _ := newTestServiceWithLocalAdmin(t)
	mux := http.NewServeMux()
	transport.New(svc, nil).RegisterRoutes(mux)
	serve := func(req *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	start := func() *httptest.ResponseRecorder {
		return serve(httptest.NewRequest(http.MethodPost, "/auth/google/start", nil))
	}

	if got := start().Code; got != http.StatusServiceUnavailable {
		t.Fatalf("start without Google configured returned %d", got)
	}
	if err := svc.ConfigureGoogleOAuth(context.Background(), auth.OAuthConfig{
		GoogleClientID: "client-id", GoogleClientSecret: "client-secret",
	}); err != nil {
		t.Fatalf("ConfigureGoogleOAuth: %v", err)
	}
	started := start()
	var attempt struct{ ID, Secret, Code string }
	if err := json.Unmarshal(started.Body.Bytes(), &attempt); err != nil {
		t.Fatalf("start returned %d %s: %v", started.Code, started.Body.String(), err)
	}

	page := serve(httptest.NewRequest(http.MethodGet, "/auth/google/login?attempt="+attempt.ID, nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), attempt.ID) ||
		strings.Contains(page.Body.String(), attempt.Code) || len(page.Result().Cookies()) != 0 {
		t.Fatalf("confirmation page returned %d %s", page.Code, page.Body.String())
	}

	pair := func(code string) *httptest.ResponseRecorder {
		form := url.Values{"attempt": {attempt.ID}, "code": {code}}
		req := httptest.NewRequest(http.MethodPost, "/auth/google/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return serve(req)
	}
	if got := pair("incorrect").Code; got != http.StatusBadRequest {
		t.Fatalf("incorrect pairing code returned %d", got)
	}
	paired := pair(attempt.Code)
	if paired.Code != http.StatusFound {
		t.Fatalf("correct pairing code returned %d %s", paired.Code, paired.Body.String())
	}
	if got := pair(attempt.Code).Code; got != http.StatusBadRequest {
		t.Fatalf("second pairing returned %d", got)
	}
	redirect, err := url.Parse(paired.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	state := redirect.Query().Get("state")
	if state == "" || strings.Contains(state, attempt.ID) {
		t.Fatalf("state sent to Google = %q", state)
	}

	poll := func(secret string) *httptest.ResponseRecorder {
		payload, err := json.Marshal(map[string]string{"id": attempt.ID, "secret": secret})
		if err != nil {
			t.Fatal(err)
		}
		return serve(httptest.NewRequest(http.MethodPost, "/auth/google/poll", strings.NewReader(string(payload))))
	}
	if got := poll("wrong").Code; got != http.StatusUnauthorized {
		t.Fatalf("wrong polling secret returned %d", got)
	}
	if got := poll(attempt.Secret); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"pending":true`) {
		t.Fatalf("incomplete sign-in returned %d %s", got.Code, got.Body.String())
	}

	// Google returns with no code when the person cancels.
	callback := httptest.NewRequest(http.MethodGet, "/auth/google/callback?state="+url.QueryEscape(state), nil)
	callback.AddCookie(paired.Result().Cookies()[0])
	cancelled := serve(callback)
	for _, cookie := range cancelled.Result().Cookies() {
		if cookie.Name == auth.SessionCookieName {
			t.Fatal("the other browser was given a session")
		}
	}
	if got := poll(attempt.Secret); got.Code != http.StatusUnauthorized || !strings.Contains(got.Body.String(), "was cancelled") {
		t.Fatalf("failed sign-in returned %d %s", got.Code, got.Body.String())
	}
}
