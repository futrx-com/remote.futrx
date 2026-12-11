package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// minimaxMaxResponseBytes is the largest MiniMax API response the module
// reads.
const minimaxMaxResponseBytes = 1 << 20

// minimaxRoundTripFunc adapts a function to http.RoundTripper.
type minimaxRoundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip calls f with request.
func (f minimaxRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

// setAPIKey saves key through the environment's MiniMax auth binding, which
// validates it with the Token Plan endpoint first. The environment starts
// without a key.
func (env *minimaxEnv) setAPIKey(key string) error {
	env.t.Helper()
	binding, ok := env.runtime().AuthBinding(service.ProviderMiniMax)
	if !ok {
		env.t.Fatal("the runtime has no MiniMax auth binding")
	}
	return binding.SetAPIKey(context.Background(), key)
}

// minimaxBlockingClient returns a client whose requests never get an answer
// and time out after timeout.
func minimaxBlockingClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: minimaxRoundTripFunc(func(request *http.Request) (*http.Response, error) {
			<-request.Context().Done()
			return nil, request.Context().Err()
		}),
	}
}

func TestMinimaxAPIKeyValidatorAcceptsAuthenticatedTokenPlan(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = ""
	env.api.serveTokenPlan(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/token_plan/remains" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-cp-valid-key" {
			t.Errorf("Authorization = %q", got)
			return
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model_remains":[],"base_resp":{"status_code":0,"status_msg":"success"}}`))
	})
	if err := env.setAPIKey("sk-cp-valid-key"); err != nil {
		t.Fatal(err)
	}
	if env.keys.key != "sk-cp-valid-key" {
		t.Fatalf("stored key = %q", env.keys.key)
	}
}

func TestMinimaxAPIKeyValidatorRejectsPayAsYouGoKeysWithoutCallingMiniMax(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = ""
	err := env.setAPIKey("standard-pay-as-you-go-key")
	if !errors.Is(err, auth.ErrAPIKeyRejected) || !errors.Is(err, minimax.ErrTokenPlanKeyRequired) {
		t.Fatalf("error = %v, want Token Plan rejection", err)
	}
	if !strings.Contains(err.Error(), "pay-as-you-go API keys are not supported") {
		t.Fatalf("error = %q, want subscription guidance", err)
	}
	if calls := env.api.calls(); len(calls) != 0 {
		t.Fatalf("standard key reached MiniMax validation endpoint: %q", calls)
	}
}

func TestMinimaxAPIKeyValidatorRejectsUnauthorizedKeysWithoutEchoingProviderBody(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = ""
	env.api.serveTokenPlan(minimaxRespond(http.StatusUnauthorized, `{"error":"body-must-not-escape"}`))
	err := env.setAPIKey("sk-cp-rejected-key")
	if !errors.Is(err, auth.ErrAPIKeyRejected) {
		t.Fatalf("error = %v, want ErrAPIKeyRejected", err)
	}
	if strings.Contains(err.Error(), "body-must-not-escape") {
		t.Fatalf("provider body escaped into error: %v", err)
	}
}

func TestMinimaxAPIKeyValidatorTreatsProviderAndPayloadFailuresAsTemporary(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "provider error", status: http.StatusInternalServerError, body: `{"error":"internal"}`},
		{name: "malformed JSON", status: http.StatusOK, body: `{`},
		{name: "missing status", status: http.StatusOK, body: `{"model_remains":[]}`},
		{name: "missing quota catalog", status: http.StatusOK, body: `{"base_resp":{"status_code":0}}`},
		{name: "provider failure code", status: http.StatusOK, body: `{"base_resp":{"status_code":1000}}`},
		{
			// A valid answer that is too large is still refused.
			name:   "oversized response",
			status: http.StatusOK,
			body:   minimaxOversized(`{"model_remains":[],"base_resp":{"status_code":0},"padding":"`, `"}`),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := minimaxNewEnv(t)
			env.keys.key = ""
			env.api.serveTokenPlan(minimaxRespond(test.status, test.body))
			if err := env.setAPIKey("sk-cp-key"); !errors.Is(err, minimax.ErrAPIKeyValidationUnavailable) {
				t.Fatalf("error = %v, want ErrAPIKeyValidationUnavailable", err)
			}
		})
	}
}

func TestMinimaxAPIKeyValidatorRejectsTokenPlanCredentialFailures(t *testing.T) {
	for _, statusCode := range []int{1004, 1008, 2049} {
		t.Run(fmt.Sprint(statusCode), func(t *testing.T) {
			env := minimaxNewEnv(t)
			env.keys.key = ""
			env.api.serveTokenPlan(minimaxJSON(fmt.Sprintf(`{"base_resp":{"status_code":%d}}`, statusCode)))
			if err := env.setAPIKey("sk-cp-key"); !errors.Is(err, auth.ErrAPIKeyRejected) {
				t.Fatalf("error = %v, want ErrAPIKeyRejected", err)
			}
		})
	}
}

func TestMinimaxAPIKeyValidatorHonorsHTTPClientTimeout(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = ""
	env.client = minimaxBlockingClient(20 * time.Millisecond)
	if err := env.setAPIKey("sk-cp-key"); !errors.Is(err, minimax.ErrAPIKeyValidationUnavailable) {
		t.Fatalf("error = %v, want ErrAPIKeyValidationUnavailable", err)
	}
}

// minimaxOversized returns valid JSON that opens with prefix, closes with
// suffix, and is padded between them to one byte over minimaxMaxResponseBytes.
func minimaxOversized(prefix, suffix string) string {
	return prefix + strings.Repeat("x", minimaxMaxResponseBytes+1-len(prefix)-len(suffix)) + suffix
}
