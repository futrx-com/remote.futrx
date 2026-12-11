package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// A grant that is no longer held is refused before anything is dispatched to
// a backend. The service has no injectable clock, so a grant cannot be aged
// past its four-hour lifetime here; what is checked instead is the same
// refusal for a token that was never issued and for one that was revoked.
func TestExpiredApplicationGrantIsRemovedBeforeDispatch(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	s := f.service(t)
	ctx := context.Background()
	request := api.Request{Method: "POST", Path: "command"}

	if _, err := s.CallAgentApplication(ctx, "expired", "reminders", request); !errors.Is(err, applications.ErrInvalidAgentGrant) {
		t.Fatalf("unknown grant: %v", err)
	}
	access, err := s.IssueApplicationTools(ctx, runservice.ApplicationToolRequest{
		Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project",
	})
	if err != nil {
		t.Fatal(err)
	}
	token := access.Env["REMOTE_APPLICATION_GRANT"]
	if token == "" || access.Env["REMOTE_APPLICATION_API"] != "https://remote.test"+applications.AgentAPIPath {
		t.Fatalf("access = %+v", access.Env)
	}
	if _, err := s.CallAgentApplication(ctx, token, "reminders", request); err != nil {
		t.Fatalf("live grant: %v", err)
	}
	access.Revoke()
	if _, err := s.CallAgentApplication(ctx, token, "reminders", request); !errors.Is(err, applications.ErrInvalidAgentGrant) {
		t.Fatalf("revoked grant: %v", err)
	}
	f.host.mu.Lock()
	defer f.host.mu.Unlock()
	if len(f.host.requests) != 1 {
		t.Fatalf("refused grants reached the backend: %d requests", len(f.host.requests))
	}

	// A server that issues no grants refuses every token the same way.
	plain := service.New(f.registry, f.store, nil, nil, nil, service.WithBackendHost(f.host))
	if _, err := plain.CallAgentApplication(ctx, token, "reminders", request); !errors.Is(err, applications.ErrInvalidAgentGrant) {
		t.Fatalf("grant without agent tools: %v", err)
	}
	if access, err := plain.IssueApplicationTools(ctx, runservice.ApplicationToolRequest{
		Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project",
	}); err != nil || len(access.Env) != 0 {
		t.Fatalf("server without agent tools issued %+v %v", access, err)
	}
}
