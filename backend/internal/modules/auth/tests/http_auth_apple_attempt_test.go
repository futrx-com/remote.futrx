package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/transport"
)

func TestAppleAttemptRequiresPairingCodeAndPollSecret(t *testing.T) {
	svc, _ := newTestServiceWithLocalAdmin(t)
	mux := http.NewServeMux()
	transport.New(svc, service.NewAppleAuthenticator(context.Background(), svc.BaseURL(), "com.example.remote", "test-client-secret")).RegisterRoutes(mux)

	serve := func(req *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	postForm := func(path string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		return serve(req)
	}

	start := serve(httptest.NewRequest(http.MethodPost, "/auth/apple/start", nil))
	var attempt struct{ ID, Secret, Code string }
	if err := json.Unmarshal(start.Body.Bytes(), &attempt); err != nil {
		t.Fatalf("start returned %d %s: %v", start.Code, start.Body.String(), err)
	}
	if len(attempt.Code) != 8 {
		t.Fatalf("pairing code %q is not 8 characters", attempt.Code)
	}

	pair := func(code string) *httptest.ResponseRecorder {
		return postForm("/auth/apple/login", url.Values{"attempt": {attempt.ID}, "code": {code}})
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

	poll := func(secret string) *httptest.ResponseRecorder {
		payload, err := json.Marshal(map[string]string{"id": attempt.ID, "secret": secret})
		if err != nil {
			t.Fatal(err)
		}
		return serve(httptest.NewRequest(http.MethodPost, "/auth/apple/poll", strings.NewReader(string(payload))))
	}
	if got := poll("wrong").Code; got != http.StatusUnauthorized {
		t.Fatalf("wrong polling secret returned %d", got)
	}
	if got := poll(attempt.Secret); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"pending":true`) {
		t.Fatalf("incomplete sign-in returned %d %s", got.Code, got.Body.String())
	}

	// Apple posts back with no code when the user cancels, which fails the attempt.
	state, _, _ := strings.Cut(paired.Result().Cookies()[0].Value, ".")
	postForm("/auth/apple/callback", url.Values{"state": {state}}, paired.Result().Cookies()[0])
	if got := poll(attempt.Secret); got.Code != http.StatusUnauthorized || !strings.Contains(got.Body.String(), "was cancelled") {
		t.Fatalf("failed sign-in returned %d %s", got.Code, got.Body.String())
	}
	if got := poll(attempt.Secret); got.Code != http.StatusUnauthorized || !strings.Contains(got.Body.String(), "expired") {
		t.Fatalf("completed attempt was not consumed: %d %s", got.Code, got.Body.String())
	}
}
