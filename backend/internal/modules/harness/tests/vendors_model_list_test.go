package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// TestAnthropicModelListKeepsTheNewestReleases checks Anthropic's list: it
// is read page by page with the key as a bearer token, and keeps the two
// newest versions of each family asked for, the newest of every family
// first, with their names, windows, and image support, and the shortest
// ID of a version listed twice.
func TestAnthropicModelListKeepsTheNewestReleases(t *testing.T) {
	// pages are two pages of Anthropic's model list: current and
	// older Claude releases of several families, one taking no images, one
	// listed without capabilities, and one version under a dated and an
	// undated ID.
	pages := []string{
		`{"data":[
			{"id":"claude-opus-5-6","display_name":"Claude Opus 5.6","max_input_tokens":1000000,"capabilities":{"image_input":{"supported":true}}},
			{"id":"claude-sonnet-5-6","display_name":"Claude Sonnet 5.6","max_input_tokens":900000},
			{"id":"claude-haiku-5-5","display_name":"Claude Haiku 5.5","max_input_tokens":1000000},
			{"id":"claude-opus-5-5","display_name":"Claude Opus 5.5","max_input_tokens":1000000,"capabilities":{"image_input":{"supported":false}}},
			{"id":"claude-opus-5","display_name":"Claude Opus 5","max_input_tokens":1000000}
		],"has_more":true,"last_id":"claude-opus-5"}`,
		`{"data":[
			{"id":"claude-fable-5-2","display_name":"Claude Fable 5.2","max_input_tokens":1000000},
			{"id":"claude-sonnet-5-5","display_name":"Claude Sonnet 5.5","max_input_tokens":1000000},
			{"id":"claude-haiku-4-5-20251001","display_name":"Claude Haiku 4.5","max_input_tokens":200000},
			{"id":"claude-haiku-4-5","display_name":"Claude Haiku 4.5","max_input_tokens":200000},
			{"id":"claude-opus-4-20250514","display_name":"Claude Opus 4","max_input_tokens":200000}
		],"has_more":false,"last_id":"claude-opus-4-20250514"}`,
	}
	var requests []*http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r)
		page := 0
		if r.URL.Query().Get("after_id") == "claude-opus-5" {
			page = 1
		}
		_, _ = w.Write([]byte(pages[page]))
	}))
	defer server.Close()

	models, err := vendors.AnthropicModelList(server.URL+"/v1/models", "opus", "sonnet", "fable")(context.Background(), nil, "the-key")
	if err != nil {
		t.Fatal(err)
	}
	want := []vendors.Model{
		{ID: "claude-opus-5-6", Label: "Claude Opus 5.6", ContextWindow: 1_000_000, Images: true},
		{ID: "claude-sonnet-5-6", Label: "Claude Sonnet 5.6", ContextWindow: 900_000, Images: true},
		{ID: "claude-fable-5-2", Label: "Claude Fable 5.2", ContextWindow: 1_000_000, Images: true},
		{ID: "claude-opus-5-5", Label: "Claude Opus 5.5", ContextWindow: 1_000_000, Images: false},
		{ID: "claude-sonnet-5-5", Label: "Claude Sonnet 5.5", ContextWindow: 1_000_000, Images: true},
	}
	if !slices.Equal(models, want) {
		t.Fatalf("models = %+v, want %+v", models, want)
	}
	if len(requests) != 2 || requests[0].URL.Query().Get("limit") != "1000" || requests[0].URL.Query().Has("after_id") {
		t.Fatalf("requests = %d, first query %q", len(requests), requests[0].URL.RawQuery)
	}
	for _, request := range requests {
		if request.URL.Path != "/v1/models" || request.Header.Get("Authorization") != "Bearer the-key" || request.Header.Get("anthropic-version") == "" {
			t.Fatalf("request = %s %v", request.URL, request.Header)
		}
	}

	haiku, err := vendors.AnthropicModelList(server.URL+"/v1/models", "haiku")(context.Background(), nil, "the-key")
	if err != nil || len(haiku) != 2 || haiku[0].ID != "claude-haiku-5-5" || haiku[1].ID != "claude-haiku-4-5" {
		t.Fatalf("haiku = %+v, %v", haiku, err)
	}
	if _, err := vendors.AnthropicModelList(server.URL+"/v1/models", "mythos")(context.Background(), nil, "the-key"); !errors.Is(err, vendors.ErrUnavailable) {
		t.Fatalf("a list without the family = %v, want ErrUnavailable", err)
	}
}

// TestModelListFailures checks what a list that cannot be read returns:
// a rejected key for a 401 or 403, and ErrUnavailable for another status
// or a reply that is not a list.
func TestModelListFailures(t *testing.T) {
	var status int
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	for _, test := range []struct {
		status int
		body   string
		want   error
	}{
		{http.StatusUnauthorized, "", auth.ErrAPIKeyRejected},
		{http.StatusForbidden, "", auth.ErrAPIKeyRejected},
		{http.StatusInternalServerError, "", vendors.ErrUnavailable},
		{http.StatusOK, "<html>", vendors.ErrUnavailable},
	} {
		status, body = test.status, test.body
		for name, list := range map[string]vendors.ModelList{
			"Anthropic":  vendors.AnthropicModelList(server.URL, "opus"),
			"OpenRouter": vendors.OpenRouterModelList(server.URL, "opus"),
		} {
			if _, err := list(context.Background(), nil, "the-key"); !errors.Is(err, test.want) {
				t.Fatalf("%s, %d %q: %v, want %v", name, test.status, test.body, err, test.want)
			}
		}
	}
}

// TestOpenRouterModelListKeepsAnthropicReleases checks OpenRouter's list:
// it is read without the key, and keeps the two newest versions of each
// family asked for, without variants such as batch, other vendors' models,
// or older names, labeled without OpenRouter's prefix.
func TestOpenRouterModelListKeepsAnthropicReleases(t *testing.T) {
	var request *http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request = r
		_, _ = w.Write([]byte(`{"data":[
			{"id":"anthropic/claude-opus-5.6","name":"Anthropic: Claude Opus 5.6","context_length":1000000,"architecture":{"input_modalities":["text","image","file"]}},
			{"id":"anthropic/claude-opus-5.6:batch","name":"Anthropic: Claude Opus 5.6 (batch)","context_length":1000000,"architecture":{"input_modalities":["text","image"]}},
			{"id":"anthropic/claude-sonnet-5.6","name":"Anthropic: Claude Sonnet 5.6","context_length":1000000,"architecture":{"input_modalities":["text"]}},
			{"id":"anthropic/claude-sonnet-5.5","name":"Anthropic: Claude Sonnet 5.5","context_length":1000000,"architecture":{"input_modalities":["text","image"]}},
			{"id":"anthropic/claude-sonnet-5","name":"Anthropic: Claude Sonnet 5","context_length":1000000,"architecture":{"input_modalities":["text","image"]}},
			{"id":"anthropic/claude-3.7-sonnet","name":"Anthropic: Claude 3.7 Sonnet","context_length":200000,"architecture":{"input_modalities":["text","image"]}},
			{"id":"openai/gpt-6.2-sol","name":"OpenAI: GPT-6.2 Sol","context_length":1050000,"architecture":{"input_modalities":["text","image"]}}
		]}`))
	}))
	defer server.Close()

	models, err := vendors.OpenRouterModelList(server.URL+"/api/v1/models", "sonnet", "opus")(context.Background(), nil, "the-key")
	if err != nil {
		t.Fatal(err)
	}
	want := []vendors.Model{
		{ID: "anthropic/claude-sonnet-5.6", Label: "Claude Sonnet 5.6", ContextWindow: 1_000_000, Images: false},
		{ID: "anthropic/claude-opus-5.6", Label: "Claude Opus 5.6", ContextWindow: 1_000_000, Images: true},
		{ID: "anthropic/claude-sonnet-5.5", Label: "Claude Sonnet 5.5", ContextWindow: 1_000_000, Images: true},
	}
	if !slices.Equal(models, want) {
		t.Fatalf("models = %+v, want %+v", models, want)
	}
	if request.URL.Path != "/api/v1/models" || request.Header.Get("Authorization") != "" {
		t.Fatalf("request = %s, Authorization %q", request.URL, request.Header.Get("Authorization"))
	}
}
