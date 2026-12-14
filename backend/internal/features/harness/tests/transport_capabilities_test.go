package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/capability"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/transport"
)

// transportCapabilities is a capability catalog that remembers the last
// query it was asked.
type transportCapabilities struct {
	query capability.ListQuery
}

// List remembers query and returns one Codex catalog.
func (s *transportCapabilities) List(_ context.Context, query capability.ListQuery) ([]service.Capabilities, error) {
	s.query = query
	return []service.Capabilities{{
		Provider: service.ProviderCodex,
		Label:    "Codex",
		Source:   service.CapabilitySourceLive,
		Models:   []service.ModelCapability{},
		Modes:    []service.CapabilityOption{},
	}}, nil
}

func TestTransportCapabilitiesReturnProjectCatalog(t *testing.T) {
	catalog := &transportCapabilities{}
	mux := http.NewServeMux()
	transport.New(transport.Services{Capabilities: catalog}, transport.Config{SessionToken: transportSessionToken}).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/agent-capabilities?projectId=project-1&refresh=1", nil)
	request.AddCookie(transportSessionCookie("session-token"))
	response := httptest.NewRecorder()

	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if catalog.query.ProjectID != "project-1" || !catalog.query.Refresh || catalog.query.SessionCookie != "session-token" {
		t.Fatalf("unexpected query: %+v", catalog.query)
	}
	var body struct {
		Providers []service.Capabilities `json:"providers"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Providers) != 1 || body.Providers[0].Provider != service.ProviderCodex {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestTransportCapabilitiesRejectNonGETAndAnswerUnavailable(t *testing.T) {
	for _, test := range []struct {
		name     string
		catalog  transport.Capabilities
		method   string
		status   int
		response string
	}{
		{"post", &transportCapabilities{}, http.MethodPost, http.StatusMethodNotAllowed, `{"error":"method not allowed"}`},
		{"no catalog", nil, http.MethodGet, http.StatusServiceUnavailable, `{"error":"agent capabilities unavailable"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			mux := http.NewServeMux()
			transport.New(transport.Services{Capabilities: test.catalog}, transport.Config{}).RegisterRoutes(mux)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(test.method, "/api/agent-capabilities", nil))
			if response.Code != test.status || response.Body.String() != test.response+"\n" {
				t.Fatalf("response = %d %q, want %d %q", response.Code, response.Body, test.status, test.response)
			}
		})
	}
}
