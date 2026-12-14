package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/transport"
)

func TestTransportSkillsRejectNonGETAndAnswerUnavailable(t *testing.T) {
	mux := http.NewServeMux()
	transport.New(transport.Services{}, transport.Config{}).RegisterRoutes(mux)
	for _, test := range []struct {
		method   string
		status   int
		response string
	}{
		{http.MethodPost, http.StatusMethodNotAllowed, `{"error":"method not allowed"}`},
		{http.MethodGet, http.StatusServiceUnavailable, `{"error":"skills unavailable"}`},
	} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(test.method, "/api/skills", nil))
		if response.Code != test.status || response.Body.String() != test.response+"\n" {
			t.Fatalf("%s response = %d %q, want %d %q", test.method, response.Code, response.Body, test.status, test.response)
		}
	}
}
