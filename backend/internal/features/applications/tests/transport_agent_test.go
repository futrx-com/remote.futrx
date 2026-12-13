package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// httpAgentApplicationStub records the agent tool call it is given and
// answers with response, or 201 {"accepted":true} when response is unset.
type httpAgentApplicationStub struct {
	token, appID string
	request      api.Request
	response     *api.Response
	err          error
	calls        int
}

func (s *httpAgentApplicationStub) CallAgentApplication(_ context.Context, token, id string, request api.Request) (api.Response, error) {
	s.calls++
	s.token = token
	s.appID = id
	s.request = request
	if s.response != nil {
		return *s.response, s.err
	}
	return api.JSON(201, map[string]bool{"accepted": true}), s.err
}

func TestAgentApplicationsHTTPRequiresCapabilityAndForwardsGenericRequest(t *testing.T) {
	stub := &httpAgentApplicationStub{}
	mux := http.NewServeMux()
	transport.NewAgentHandler(stub).RegisterRoutes(mux)
	request := httptest.NewRequest("POST", "/agent-api/applications/build-monitor/check?job=123", strings.NewReader(`{"command":"check"}`))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != 401 || stub.calls != 0 {
		t.Fatal("unauthenticated request reached app")
	}
	request.Header.Set("Authorization", "Bearer turn-grant")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != 201 || stub.appID != "build-monitor" || stub.token != "turn-grant" || stub.request.Path != "check" || stub.request.QueryValue("job") != "123" || stub.request.Agent != nil {
		t.Fatalf("forwarding: %d %+v", response.Code, stub)
	}
	request = httptest.NewRequest("POST", "/agent-api/applications/build-monitor/check", strings.NewReader(strings.Repeat("x", (64<<10)+1)))
	request.Header.Set("Authorization", "Bearer turn-grant")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != 400 || stub.calls != 1 {
		t.Fatal("oversized request reached app")
	}
	for _, check := range []struct {
		err    error
		status int
	}{{applications.ErrInvalidAgentGrant, 401}, {api.ErrAgentAccess, 403}} {
		stub.err = check.err
		request = httptest.NewRequest("GET", "/agent-api/applications/build-monitor/check", nil)
		request.Header.Set("Authorization", "Bearer grant")
		response = httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != check.status {
			t.Fatalf("grant error status: %d", response.Code)
		}
	}
}

// The agent route without applications, with a malformed capability, and with
// a backend that fails; and the service's own answer to a capability it never
// issued.
func TestHTTPAgentRouteRefusals(t *testing.T) {
	send := func(handler *transport.AgentHandler, authorization string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		handler.RegisterRoutes(mux)
		request := httptest.NewRequest(http.MethodGet, "/agent-api/applications/build-monitor/check", nil)
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		return httpServe(mux, request)
	}
	httpCheckStatus(t, "no applications", send(transport.NewAgentHandler(nil), "Bearer grant"), http.StatusServiceUnavailable)

	stub := &httpAgentApplicationStub{}
	for _, authorization := range []string{"grant", "Basic grant", "Bearer "} {
		httpCheckStatus(t, authorization, send(transport.NewAgentHandler(stub), authorization), http.StatusUnauthorized)
	}
	if stub.calls != 0 {
		t.Error("a malformed capability reached the application")
	}

	stub.err = errors.New("backend crashed")
	httpCheckStatus(t, "backend failure", send(transport.NewAgentHandler(stub), "Bearer grant"), http.StatusServiceUnavailable)

	// A service built without agent tools knows no capability at all.
	svc := service.New(httpNewRegistry(), httpNewStore(), nil, nil, nil)
	httpCheckStatus(t, "unknown capability", send(transport.NewAgentHandler(svc), "Bearer grant"), http.StatusUnauthorized)
}
