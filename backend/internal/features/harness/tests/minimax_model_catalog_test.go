package tests

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// minimaxDiscover returns the models the environment's MiniMax provider
// discovers with key "sk-cp-key", without the Auto entry, and the discovery
// error.
func minimaxDiscover(t *testing.T, env *minimaxEnv) ([]service.ModelCapability, error) {
	t.Helper()
	env.keys.key = "sk-cp-key"
	caps, err := env.provider().Capabilities(context.Background(), service.CapabilityRequest{})
	if err != nil {
		return nil, err
	}
	if len(caps.Models) == 0 || caps.Models[0].ID != "" {
		t.Fatalf("models = %#v, want the Auto entry first", caps.Models)
	}
	return caps.Models[1:], nil
}

func TestMinimaxModelCatalogDiscoversLanguageModelsFromMiniMax(t *testing.T) {
	env := minimaxNewEnv(t)
	env.api.serveModels(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/models" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-cp-key" {
			t.Errorf("Authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"object":"list",
			"data":[
				{"id":"MiniMax-M3","context_window":350000,"object":"model"},
				{"id":"MiniMax-M2.7","object":"model"},
				{"id":"MiniMax-M2.7","object":"model"},
				{"id":"MiniMax-Speech-02-HD","object":"model"},
				{"id":"image-01","object":"model"},
				{"id":"MiniMax-M4/future","object":"model"},
				{"id":"MiniMax-M4 unsafe","object":"model"}
			]
		}`))
	})
	models, err := minimaxDiscover(t, env)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, model := range models {
		got = append(got, model.ID)
	}
	if !slices.Equal(got, []string{"MiniMax-M3", "MiniMax-M2.7", "MiniMax-M4/future"}) ||
		models[0].ContextWindowTokens != 350000 || models[1].ContextWindowTokens != 0 || models[2].ContextWindowTokens != 0 {
		t.Fatalf("models = %#v", models)
	}
}

func TestMinimaxModelCatalogRejectsCredentialWithoutLeakingBody(t *testing.T) {
	env := minimaxNewEnv(t)
	env.api.serveModels(minimaxRespond(http.StatusUnauthorized, `{"error":"body-must-not-escape"}`))
	_, err := minimaxDiscover(t, env)
	if !errors.Is(err, minimax.ErrMiniMaxModelDiscoveryUnavailable) || !errors.Is(err, auth.ErrAPIKeyRejected) {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), "body-must-not-escape") {
		t.Fatalf("provider body escaped into error: %v", err)
	}
}

func TestMinimaxModelCatalogTreatsProviderAndPayloadFailuresAsTemporary(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "provider error", status: http.StatusInternalServerError, body: `{}`},
		{name: "malformed JSON", status: http.StatusOK, body: `{`},
		{name: "empty catalog", status: http.StatusOK, body: `{"data":[]}`},
		{name: "media only", status: http.StatusOK, body: `{"data":[{"id":"image-01"}]}`},
		// A valid list that is too large is still refused.
		{name: "oversized", status: http.StatusOK, body: minimaxOversized(`{"data":[{"id":"MiniMax-M3"}],"padding":"`, `"}`)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := minimaxNewEnv(t)
			env.api.serveModels(minimaxRespond(test.status, test.body))
			if _, err := minimaxDiscover(t, env); !errors.Is(err, minimax.ErrMiniMaxModelDiscoveryUnavailable) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestMinimaxModelCatalogHonorsHTTPClientTimeout(t *testing.T) {
	env := minimaxNewEnv(t)
	env.client = minimaxBlockingClient(20 * time.Millisecond)
	if _, err := minimaxDiscover(t, env); !errors.Is(err, minimax.ErrMiniMaxModelDiscoveryUnavailable) {
		t.Fatalf("error = %v", err)
	}
}

func TestMinimaxResolveMiniMaxModelUsesProviderDefaultAndRejectsUnavailableSelection(t *testing.T) {
	env := minimaxNewEnv(t)
	env.api.serveModels(minimaxJSON(`{"data":[{"id":"MiniMax-M3"},{"id":"MiniMax-M2.7"}]}`))
	for requested, want := range map[string]string{"": "MiniMax-M3", "MiniMax-M2.7": "MiniMax-M2.7"} {
		if _, err := env.run(context.Background(), service.RunRequest{ProjectID: "project", Model: requested}, nil); err != nil {
			t.Fatalf("run %q: %v", requested, err)
		}
		if _, _, args := env.launch(); !slices.Contains(args, `model="`+want+`"`) {
			t.Fatalf("run %q launched %q, want %s", requested, args, want)
		}
	}
	for _, requested := range []string{"MiniMax-M2.6", `MiniMax-M3\"`} {
		if _, err := env.run(context.Background(), service.RunRequest{ProjectID: "project", Model: requested}, nil); !errors.Is(err, minimax.ErrMiniMaxModelUnavailable) {
			t.Fatalf("resolve %q error = %v", requested, err)
		}
		if args := env.lxcArgs(); args != nil {
			t.Fatalf("resolve %q launched %q", requested, args)
		}
	}
}
