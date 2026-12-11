package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// svcAgentDirectory answers the agent runtime's identity and membership
// questions with fixed answers or failures.
type svcAgentDirectory struct {
	registered, admin, member          bool
	registeredErr, adminErr, memberErr error
}

func (d svcAgentDirectory) IsRegistered(context.Context, string) (bool, error) {
	return d.registered, d.registeredErr
}
func (d svcAgentDirectory) IsAdmin(context.Context, string) (bool, error) {
	return d.admin, d.adminErr
}
func (d svcAgentDirectory) HasAccess(context.Context, projectservice.ID, string) (bool, error) {
	return d.member, d.memberErr
}

// svcUnreadableChats cannot read any chat.
type svcUnreadableChats struct{ svcRuntimeChats }

func (svcUnreadableChats) Get(context.Context, chatservice.ID) (chatservice.Meta, error) {
	return chatservice.Meta{}, errors.New("chat store down")
}

// svcReceiptFaults fails the receipt operations a test names.
type svcReceiptFaults struct {
	getErr, putErr, deleteErr error
	// failSecondPut fails only the second write, the one that records the
	// transcript identity after the run started.
	failSecondPut bool
	puts          int
}

func (r *svcReceiptFaults) Get(context.Context, string, string) (service.AgentTurnRecord, bool, error) {
	return service.AgentTurnRecord{}, false, r.getErr
}
func (r *svcReceiptFaults) Put(context.Context, string, service.AgentTurnRecord) error {
	r.puts++
	if r.failSecondPut && r.puts == 2 {
		return errors.New("receipt write failed")
	}
	return r.putErr
}
func (r *svcReceiptFaults) Delete(context.Context, string, string) error { return r.deleteErr }
func (r *svcReceiptFaults) Remove(context.Context, string) error         { return nil }

// Turn authorization refuses an unknown chat, an unregistered owner, and a
// non-member outside an administrator's reach, and reports a directory that
// cannot answer.
func TestAgentTurnAuthorizationPaths(t *testing.T) {
	directoryErr := errors.New("directory down")
	for _, tc := range []struct {
		name      string
		chats     service.AgentChats
		directory svcAgentDirectory
		noProject bool
		want      error
	}{
		{"chat unreadable", svcUnreadableChats{}, svcAgentDirectory{registered: true}, false, api.ErrAgentAccess},
		{"registration unknown", svcRuntimeChats{}, svcAgentDirectory{registeredErr: directoryErr}, false, directoryErr},
		{"not registered", svcRuntimeChats{}, svcAgentDirectory{}, false, api.ErrAgentAccess},
		{"administration unknown", svcRuntimeChats{}, svcAgentDirectory{registered: true, adminErr: directoryErr}, false, directoryErr},
		{"no project directory", svcRuntimeChats{}, svcAgentDirectory{registered: true}, true, api.ErrAgentAccess},
		{"membership unknown", svcRuntimeChats{}, svcAgentDirectory{registered: true, memberErr: directoryErr}, false, directoryErr},
		{"not a member", svcRuntimeChats{}, svcAgentDirectory{registered: true}, false, api.ErrAgentAccess},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := svcNewRuntimeFixture(t)
			deps := f.dependencies()
			deps.Chats, deps.Identities, deps.Projects = tc.chats, tc.directory, tc.directory
			if tc.noProject {
				deps.Projects = nil
			}
			s := svcAgentService(t, f, context.Background(), deps)
			if _, err := s.AgentTurnsForInstance("reminders").Start(svcAgentInput("job")); !errors.Is(err, tc.want) {
				t.Fatalf("start = %v, want %v", err, tc.want)
			}
			_, err := s.IssueApplicationTools(context.Background(), runservice.ApplicationToolRequest{Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project"})
			if !errors.Is(err, tc.want) {
				t.Fatalf("issue = %v, want %v", err, tc.want)
			}
		})
	}
	f := svcNewRuntimeFixture(t)
	deps := f.dependencies()
	deps.Chats, deps.Identities = nil, nil
	s := svcAgentService(t, f, context.Background(), deps)
	if _, err := s.AgentTurnsForInstance("reminders").Start(svcAgentInput("job")); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("start without directories = %v", err)
	}
}

// A turn request that is malformed, made after the runtime stopped, or whose
// receipt cannot be read or written is refused, and a run that cannot start
// leaves no receipt behind.
func TestAgentTurnStartFailures(t *testing.T) {
	receiptErr := errors.New("receipts down")
	for _, tc := range []struct {
		name     string
		receipts *svcReceiptFaults
		prompts  error
		want     error
	}{
		{"receipt unreadable", &svcReceiptFaults{getErr: receiptErr}, nil, receiptErr},
		{"receipt not written", &svcReceiptFaults{putErr: receiptErr}, nil, receiptErr},
		{"prompt already running", &svcReceiptFaults{}, run.ErrPromptAlreadyRunning, api.ErrAgentBusy},
		{"maintenance", &svcReceiptFaults{}, run.ErrMaintenance, api.ErrAgentBusy},
		{"run refused", &svcReceiptFaults{}, receiptErr, receiptErr},
		{"refused run receipt not removed", &svcReceiptFaults{deleteErr: errors.New("delete failed")}, receiptErr, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := svcNewRuntimeFixture(t)
			f.prompts.err = tc.prompts
			deps := f.dependencies()
			deps.Turns = tc.receipts
			s := svcAgentService(t, f, context.Background(), deps)
			_, err := s.AgentTurnsForInstance("reminders").Start(svcAgentInput("job"))
			if tc.want == nil {
				if err == nil || err.Error() != "delete failed" {
					t.Fatalf("start = %v, want the failed removal", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("start = %v, want %v", err, tc.want)
			}
		})
	}

	f := svcNewRuntimeFixture(t)
	deps := f.dependencies()
	deps.Turns = &svcReceiptFaults{failSecondPut: true}
	s := svcAgentService(t, f, context.Background(), deps)
	if _, err := s.AgentTurnsForInstance("reminders").Start(svcAgentInput("job")); err == nil {
		t.Fatal("a turn whose transcript identity was not recorded reported success")
	}
	if f.prompts.count() != 1 {
		t.Fatal("the run did not start")
	}
	f.prompts.finish(0, runservice.RunResult{Output: "done"})

	invalid := svcAgentInput("job")
	invalid.ChatID = ""
	if _, err := svcAgentService(t, svcNewRuntimeFixture(t), context.Background(), f.dependencies()).AgentTurnsForInstance("reminders").Start(invalid); err == nil {
		t.Fatal("a turn without a chat was accepted")
	}

	stopped, stop := context.WithCancel(context.Background())
	stop()
	g := svcNewRuntimeFixture(t)
	halted := svcAgentService(t, g, stopped, g.dependencies())
	if _, err := halted.AgentTurnsForInstance("reminders").Start(svcAgentInput("job")); !errors.Is(err, context.Canceled) {
		t.Fatalf("start after shutdown = %v", err)
	}
}

// Tools are issued only for a signed-in owner and only to backends the
// owner may call: an administrators-only backend is left out for others, a
// project copy wins over a global copy of the same application, and an
// unreadable inventory is reported.
func TestApplicationToolIssuePaths(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	s := f.service(t)
	if access, err := s.IssueApplicationTools(context.Background(), runservice.ApplicationToolRequest{ChatID: "chat", ProjectID: "project"}); err != nil || access.Env != nil {
		t.Fatalf("anonymous issue = %+v, %v", access, err)
	}

	f = svcNewRuntimeFixture(t)
	f.store.listAllErr = errors.New("inventory down")
	if _, err := f.service(t).IssueApplicationTools(context.Background(), runservice.ApplicationToolRequest{Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project"}); err == nil {
		t.Fatal("an unreadable inventory issued tools")
	}

	f = svcNewRuntimeFixture(t)
	for id, application := range f.registry {
		application.Backend.Access = applications.BackendAccessAdmin
		f.registry[id] = application
	}
	if access, err := f.service(t).IssueApplicationTools(context.Background(), runservice.ApplicationToolRequest{Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project"}); err != nil || access.Env != nil {
		t.Fatalf("administrators-only tools issued to a member: %+v, %v", access, err)
	}

	f = svcNewRuntimeFixture(t)
	f.store.global = append(f.store.global, svcGlobalCopy("reminders"))
	access, err := f.service(t).IssueApplicationTools(context.Background(), runservice.ApplicationToolRequest{Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project"})
	if err != nil || access.Env["REMOTE_APPLICATION_GRANT"] == "" {
		t.Fatalf("issue = %+v, %v", access, err)
	}
	defer access.Revoke()
	if _, err := f.service(t).CallAgentApplication(context.Background(), access.Env["REMOTE_APPLICATION_GRANT"], "reminders", api.Request{}); !errors.Is(err, applications.ErrInvalidAgentGrant) {
		t.Fatalf("a grant reached another service: %v", err)
	}
}

// svcGlobalCopy is a running global copy of applicationID.
func svcGlobalCopy(applicationID string) service.Instance {
	return service.Instance{ID: "global-" + applicationID, ApplicationID: applicationID, Scope: applications.ScopeGlobal, Status: applications.StatusRunning}
}

// svcAgentService is the fixture's service with an agent runtime over deps
// whose turns end with ctx.
func svcAgentService(t *testing.T, f *svcRuntimeFixture, ctx context.Context, deps service.AgentDependencies) *service.Service {
	t.Helper()
	s := service.New(f.registry, f.store, nil, nil, nil, service.WithBackendHost(f.host),
		service.WithAgentRuntime(ctx, deps), service.WithAgentToolURL("https://remote.test"))
	t.Cleanup(s.Close)
	return s
}
