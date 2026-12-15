package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
)

func TestAppleAttemptRequiresPairingCodeAndPollSecret(t *testing.T) {
	h := &appleLoginHandler{}
	start := httptest.NewRecorder()
	h.startAttempt(start, httptest.NewRequest(http.MethodPost, "/auth/apple/start", nil))

	var attempt struct{ ID, Secret, Code string }
	if err := json.Unmarshal(start.Body.Bytes(), &attempt); err != nil {
		t.Fatal(err)
	}
	if len(attempt.Code) != 8 || h.beginAttempt(attempt.ID, "incorrect") ||
		!h.beginAttempt(attempt.ID, attempt.Code) || h.beginAttempt(attempt.ID, attempt.Code) {
		t.Fatal("expected one successful pairing with the correct code")
	}

	poll := func(secret string) *httptest.ResponseRecorder {
		payload, err := json.Marshal(map[string]string{"id": attempt.ID, "secret": secret})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		h.pollAttempt(rec, httptest.NewRequest(http.MethodPost, "/auth/apple/poll", strings.NewReader(string(payload))))
		return rec
	}
	if got := poll("wrong").Code; got != http.StatusUnauthorized {
		t.Fatalf("wrong polling secret returned %d", got)
	}
	if got := poll(attempt.Secret); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"pending":true`) {
		t.Fatalf("incomplete sign-in returned %d %s", got.Code, got.Body.String())
	}
	h.finishAttempt(attempt.ID, service.LoginResult{})
	if got := poll(attempt.Secret).Code; got != http.StatusUnauthorized {
		t.Fatalf("failed sign-in returned %d", got)
	}
	if _, found := h.attempts.entries[attempt.ID]; found {
		t.Fatal("completed attempt was not consumed")
	}
}
