package transport

import (
	"context"
	projecttransport "github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
	"net/http"
	"net/http/httptest"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	usagestorage "github.com/futrx-com/remote.futrx.com/internal/features/usage/storage"
	usagetransport "github.com/futrx-com/remote.futrx.com/internal/features/usage/transport"
)

// noChats is a chat directory with no chats, so a rebuild succeeds empty.
type noChats struct{}

func (noChats) List(context.Context) ([]chatservice.Meta, error) { return nil, nil }

func (noChats) ReadEvents(context.Context, chatservice.ID) ([]chatservice.Event, error) {
	return nil, nil
}

// The ledger routes share the /api/admin prefix with users and updates, so
// this pins that they register on one mux without a pattern conflict and that
// each path resolves to the intended handler.
func TestUsageRoutesRegisterAlongsideProjectRoutes(t *testing.T) {
	store, err := usagestorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	usage := usagetransport.New(usageservice.New(store, nil, noChats{}))
	usage.RegisterRoutes(mux)
	projecttransport.New(nil, projecttransport.Config{PublicHostname: "example.com", AuthenticationDisabled: true, Usage: usage}).RegisterRoutes(mux)

	for _, route := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/usage/summary"},
		{http.MethodGet, "/api/usage/records"},
		{http.MethodGet, "/api/admin/usage/prices"},
		{http.MethodPost, "/api/admin/usage/rebuild"},
	} {
		request := httptest.NewRequest(route.method, route.path, nil)
		request = request.WithContext(coretransport.WithCaller(request.Context(), coreaccess.Caller{
			Email: "admin@example.com", IsAdmin: true,
		}))
		handler, pattern := mux.Handler(request)
		if pattern != route.path {
			t.Fatalf("%s resolved to pattern %q", route.path, pattern)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d: %s", route.path, recorder.Code, recorder.Body)
		}
	}
}
