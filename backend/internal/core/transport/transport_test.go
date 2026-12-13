package transport_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/core/transport"
)

func TestCallerRoundTripsThroughContext(t *testing.T) {
	if _, ok := transport.CallerFrom(context.Background()); ok {
		t.Fatal("an empty context must carry no caller")
	}
	want := access.Caller{Email: "user@example.com", Sub: "sub-1", IsAdmin: true}
	got, ok := transport.CallerFrom(transport.WithCaller(context.Background(), want))
	if !ok || got != want {
		t.Fatalf("caller = %+v, %t; want %+v", got, ok, want)
	}
}

func TestRequireCallerAnswers401WithoutOne(t *testing.T) {
	recorder := httptest.NewRecorder()
	if _, ok := transport.RequireCaller(recorder, httptest.NewRequest(http.MethodGet, "/", nil)); ok {
		t.Fatal("a request without a caller must not pass")
	}
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "authentication required") {
		t.Fatalf("response = %d %s, want 401 authentication required", recorder.Code, recorder.Body)
	}

	want := access.Caller{Email: "user@example.com", IsAdmin: true}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request = request.WithContext(transport.WithCaller(request.Context(), want))
	recorder = httptest.NewRecorder()
	if got, ok := transport.RequireCaller(recorder, request); !ok || got != want {
		t.Fatalf("caller = %+v, %t; want %+v", got, ok, want)
	}
}

func TestSendErrWritesAJSONError(t *testing.T) {
	recorder := httptest.NewRecorder()
	transport.SendErr(recorder, http.StatusForbidden, "admin only")
	if recorder.Code != http.StatusForbidden ||
		recorder.Header().Get("Content-Type") != "application/json" ||
		recorder.Body.String() != "{\"error\":\"admin only\"}\n" {
		t.Fatalf("response = %d %q %q", recorder.Code, recorder.Header().Get("Content-Type"), recorder.Body)
	}
}

func TestDecodeJSONStopsAtTheLimit(t *testing.T) {
	var body struct{ Name string }
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok"}`))
	if err := transport.DecodeJSON(request, 64, &body); err != nil || body.Name != "ok" {
		t.Fatalf("decode = %v, %+v", err, body)
	}
	request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"`+strings.Repeat("x", 100)+`"}`))
	if err := transport.DecodeJSON(request, 16, &body); err == nil {
		t.Fatal("a body over the limit must not decode")
	}
}
