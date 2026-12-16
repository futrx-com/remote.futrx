package tests

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/options"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/transport"
)

func TestGlobalSettingsRoutes(t *testing.T) {
	dir := t.TempDir()
	catalog := buildCatalog(t, testHostEnvironment(t))
	request := func(allow bool, method, id, body string, status int) string {
		t.Helper()
		mux := http.NewServeMux()
		global := options.OpenGlobal(dir, catalog, runnerPolicy{allow: allow})
		transport.New(transport.Services{Options: global}, transport.Config{}).RegisterRoutes(mux)
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(method, "/api/harness-options/"+id, strings.NewReader(body)))
		if recorder.Code != status {
			t.Fatalf("%s %s: got %d, want %d, %s", method, id, recorder.Code, status, recorder.Body.String())
		}
		return recorder.Body.String()
	}
	request(false, "GET", "claude", "", 403)
	request(false, "PUT", "claude", "{}", 403)
	request(true, "GET", "unknown", "", 404)
	request(true, "PUT", "claude", `{"claude.background_wait_ms":"1800000"}`, 204)
	request(true, "PUT", "claude", `{"claude.background_wait_ms":"oops"}`, 400)
	request(true, "PUT", "claude", `{"--settings":"bad"}`, 400)
	request(true, "PUT", "codex", `{"tools.web_search":false}`, 204)
	request(true, "PUT", "antigravity", `{"antigravity.add_dirs":["/"]}`, 400)
	request(true, "PUT", "kimi", `{"kimi.default_model":"--auto"}`, 400)
	request(true, "PUT", "kimi", `{"kimi.default_model":"moonshot/kimi-k2"}`, 204)
	if body := request(true, "GET", "antigravity", "", 200); strings.Contains(body, "add_dirs") || !strings.Contains(body, "print_timeout") {
		t.Fatal(body)
	}
	if body := request(true, "GET", "claude", "", 200); !strings.Contains(body, `"values":{"claude.background_wait_ms":"1800000"}`) {
		t.Fatal(body)
	}
	global := options.OpenGlobal(dir, catalog, nil)
	for _, d := range catalog.Descriptors() {
		schema, _, err := options.OpenGlobal(dir, catalog, runnerPolicy{allow: true}).View(t.Context(), d.ID)
		if err != nil {
			t.Fatalf("%s settings: %v", d.ID, err)
		}
		switch d.ID {
		case service.ProviderOpenCode, service.ProviderDeepSeek, service.ProviderPi:
			// These adapters support saved accounts but declare no global controls yet.
			body := request(true, "GET", string(d.ID), "", 200)
			if len(schema) != 0 || !strings.Contains(body, `"fields":[]`) {
				t.Fatalf("%s unexpected settings: %s", d.ID, body)
			}
			request(true, "PUT", string(d.ID), `{"tools.web_search":true}`, 400)
		default:
			if len(schema) == 0 {
				t.Fatalf("%s missing controls", d.ID)
			}
		}
	}
	values, err := global.LaunchValues(t.Context(), "codex")
	if err != nil || string(values["tools.web_search"]) != "false" {
		t.Fatalf("persisted bool: %v %v", values, err)
	}
	request(true, "PUT", "claude", "{}", 204)
	values, err = global.LaunchValues(t.Context(), "claude")
	if err != nil || len(values) != 0 {
		t.Fatalf("reset: %v %v", values, err)
	}
	values, err = global.LaunchValues(t.Context(), "kimi")
	if err != nil {
		t.Fatal(err)
	}
	cli := kimi.Adapter{}
	opts, err := cli.Manifest().Options.Resolve(values)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ model, resume, want string }{{"", "", "moonshot/kimi-k2"}, {"explicit", "", "explicit"}, {"", "resume", ""}} {
		spec, err := cli.Launch(adapter.Run{Options: opts, Request: service.RunRequest{Model: tc.model, ResumeID: tc.resume}}, adapter.LaunchContext{})
		if err != nil {
			t.Fatal(err)
		}
		i := slices.Index(spec.Args, "--model")
		if tc.want == "" && i != -1 || tc.want != "" && (i < 0 || spec.Args[i+1] != tc.want) {
			t.Errorf("args %v, want %q", spec.Args, tc.want)
		}
	}
}
