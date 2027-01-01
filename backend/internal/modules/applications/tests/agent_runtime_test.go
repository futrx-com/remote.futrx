package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// svcRuntimeAccess answers registration, administration, and membership for
// every user alike, and can be changed under a running service.
type svcRuntimeAccess struct {
	mu                        sync.Mutex
	registered, member, admin bool
}

func (a *svcRuntimeAccess) IsRegistered(context.Context, string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.registered, nil
}
func (a *svcRuntimeAccess) IsAdmin(context.Context, string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.admin, nil
}
func (a *svcRuntimeAccess) HasAccess(context.Context, project.ID, string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.member, nil
}

// svcRuntimeChats places every chat in "project" except "other", which is in
// another project, and serves events as one transcript.
type svcRuntimeChats struct{ events []chat.Event }

func (c svcRuntimeChats) Get(_ context.Context, id chat.ID) (chat.Meta, error) {
	p := chat.ProjectID("project")
	if id == "other" {
		p = "elsewhere"
	}
	return chat.Meta{ID: id, ProjectID: p}, nil
}
func (c svcRuntimeChats) EventPage(_ context.Context, _ chat.ID, q chat.EventPageQuery) (chat.EventPage, error) {
	out := []chat.Event{}
	for _, e := range c.events {
		if q.BeforeSeq == 0 || e.Seq < q.BeforeSeq {
			out = append(out, e)
		}
	}
	return chat.EventPage{Events: out}, nil
}

// svcPrivateChats gives each installed test app a different private history.
type svcPrivateChats struct{ svcRuntimeChats }

func (c svcPrivateChats) Get(_ context.Context, id chat.ID) (chat.Meta, error) {
	name := "reminders"
	if string(id) == strings.Repeat("b", 32) {
		name = "build-monitor"
	}
	if string(id) == strings.Repeat("c", 32) {
		name = "scheduler"
	}
	return chat.Meta{ID: id, ProjectID: "project", ApplicationInstanceID: name, PrivateOwner: "owner@example.com"}, nil
}

func (c svcPrivateChats) Create(ctx context.Context, _ runservice.Actor, instance string, _ chat.Meta, _ api.AgentSelection) (chat.Meta, error) {
	k := "a"
	if instance == "build-monitor" {
		k = "b"
	}
	if instance == "scheduler" {
		k = "c"
	}
	return c.Get(ctx, chat.ID(strings.Repeat(k, 32)))
}

func (c svcPrivateChats) RemoveInstance(context.Context, string) error { return nil }

// svcRuntimePrompts starts agent runs that end when the test finishes them.
type svcRuntimePrompts struct {
	mu     sync.Mutex
	inputs []runservice.StartInput
	done   []chan runservice.RunResult
	err    error
}

func (p *svcRuntimePrompts) Start(in runservice.StartInput, _ func(chat.Event)) (runservice.RunHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return runservice.RunHandle{}, p.err
	}
	done := make(chan runservice.RunResult, 1)
	p.inputs = append(p.inputs, in)
	p.done = append(p.done, done)
	return runservice.RunHandle{TurnID: fmt.Sprintf("turn-%d", len(p.inputs)), Done: done}, nil
}
func (p *svcRuntimePrompts) count() int { p.mu.Lock(); defer p.mu.Unlock(); return len(p.inputs) }
func (p *svcRuntimePrompts) finish(index int, result runservice.RunResult) {
	p.mu.Lock()
	done := p.done[index]
	p.mu.Unlock()
	done <- result
}

type svcRuntimeFixture struct {
	registry svcMapRegistry
	store    *svcFakeStore
	access   *svcRuntimeAccess
	prompts  *svcRuntimePrompts
	repo     service.AgentTurnRepository
	host     *svcRecordingHost
}

// svcNewRuntimeFixture installs reminders and build-monitor in "project",
// both running backends that may start turns, take tool calls, and run in
// the background.
func svcNewRuntimeFixture(t *testing.T) *svcRuntimeFixture {
	t.Helper()
	f := &svcRuntimeFixture{registry: svcMapRegistry{}, store: &svcFakeStore{byProject: map[string][]applications.Instance{}}, access: &svcRuntimeAccess{registered: true, member: true}, prompts: &svcRuntimePrompts{}, repo: storage.NewTurnStore(t.TempDir()), host: &svcRecordingHost{}}
	for _, id := range []string{"reminders", "build-monitor"} {
		f.registry[id] = service.Application{ID: id, Scopes: []applications.Scope{applications.ScopeProject}, Backend: &service.ApplicationBackend{AgentTurns: true, AgentTools: true, Background: true}, Skills: []string{id}}
		f.store.byProject["project"] = append(f.store.byProject["project"], applications.Instance{ID: id, ApplicationID: id, Scope: applications.ScopeProject, ProjectID: "project", Status: applications.StatusRunning})
	}
	return f
}

// dependencies are the agent services the fixture runs turns with.
func (f *svcRuntimeFixture) dependencies() service.AgentDependencies {
	return service.AgentDependencies{Chats: svcRuntimeChats{}, Private: svcPrivateChats{svcRuntimeChats{events: []chat.Event{{Seq: 1, TurnID: "turn-1", Text: "first"}, {Seq: 2, TurnID: "another", Text: "hidden"}, {Seq: 3, TurnID: "turn-1", Text: "last"}}}}, Projects: f.access, Identities: f.access, Prompts: f.prompts, Turns: f.repo}
}

func (f *svcRuntimeFixture) service(t *testing.T) *service.Service {
	t.Helper()
	s := service.New(f.registry, f.store, nil, nil, nil, service.WithBackendHost(f.host), service.WithAgentRuntime(context.Background(), f.dependencies()), service.WithAgentToolURL("https://remote.test"))
	t.Cleanup(s.Close)
	return s
}
func svcAgentInput(id string) api.AgentTurnRequest {
	return api.AgentTurnRequest{RequestID: id, ChatID: "chat", OwnerEmail: "OWNER@example.com", Prompt: "Perform app work", Context: json.RawMessage(`{"job":"42"}`)}
}

func TestAgentTurnsAreReusableScopedAndDurable(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	s := f.service(t)
	a := s.AgentTurnsForInstance("reminders")
	b := s.AgentTurnsForInstance("build-monitor")
	in := svcAgentInput("job-1")
	in.AgentSelection = api.AgentSelection{Harness: "claude", Model: "example", ReasoningEffort: "high", AccountID: "work"}
	first, err := a.Start(in)
	if err != nil || first.TurnID == "" {
		t.Fatalf("start: %+v %v", first, err)
	}
	replay, err := a.Start(in)
	if err != nil || replay.TurnID != first.TurnID || f.prompts.count() != 1 {
		t.Fatal("retry duplicated execution")
	}
	if f.prompts.inputs[0].Selection != in.AgentSelection {
		t.Fatal("missing turn settings")
	}
	changed := in
	changed.Model = "different"
	if _, err := a.Start(changed); !errors.Is(err, api.ErrAgentRequestChanged) {
		t.Fatalf("changed model: %v", err)
	}
	changed = in
	changed.Prompt = "different"
	if _, err := a.Start(changed); !errors.Is(err, api.ErrAgentRequestChanged) {
		t.Fatalf("changed input: %v", err)
	}
	if _, err := b.Read(api.AgentTurnQuery{RequestID: in.RequestID}); !errors.Is(err, api.ErrAgentTurnNotFound) {
		t.Fatalf("cross-instance receipt: %v", err)
	}
	if _, err := b.Start(in); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Start(svcAgentInput("job-2")); !errors.Is(err, api.ErrAgentBusy) {
		t.Fatalf("admission limit: %v", err)
	}
	if err := a.Forget(in.RequestID); !errors.Is(err, api.ErrAgentBusy) {
		t.Fatalf("forgot active turn: %v", err)
	}
	f.prompts.finish(0, runservice.RunResult{Output: "job done"})
	svcEventually(t, func() bool {
		turn, err := a.Read(api.AgentTurnQuery{RequestID: in.RequestID, Limit: 1})
		return err == nil && turn.Status == "succeeded"
	})
	page, err := a.Read(api.AgentTurnQuery{RequestID: in.RequestID, Limit: 1})
	if err != nil || len(page.Events) != 1 || !page.HasMore || page.NextBefore != 3 {
		t.Fatalf("page: %+v %v", page, err)
	}
	next, err := a.Read(api.AgentTurnQuery{RequestID: in.RequestID, BeforeSeq: page.NextBefore, Limit: 1})
	if err != nil || len(next.Events) != 1 || next.HasMore || next.NextBefore != 1 {
		t.Fatalf("next page: %+v %v", next, err)
	}
	s.Close()
	restarted := f.service(t)
	replay, err = restarted.AgentTurnsForInstance("reminders").Start(in)
	if err != nil || replay.Status != "succeeded" || replay.Output != "job done" || f.prompts.count() != 2 {
		t.Fatalf("receipt lost on restart: %+v %v", replay, err)
	}
	pending, err := restarted.AgentTurnsForInstance("build-monitor").Read(api.AgentTurnQuery{RequestID: in.RequestID})
	if err != nil || pending.Status != "interrupted" {
		t.Fatalf("interrupted turn: %+v %v", pending, err)
	}
	if _, err := restarted.AgentTurnsForInstance("build-monitor").Start(in); err != nil || f.prompts.count() != 3 {
		t.Fatalf("interrupted recovery: %v", err)
	}
}
func TestAgentExecutionRechecksInstallationOwnerAndProject(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	s := f.service(t)
	a := s.AgentTurnsForInstance("reminders")
	in := svcAgentInput("job")
	cross := in
	cross.ChatID = "other"
	catalog := a.(api.AgentCatalog)
	if _, err := catalog.Catalog(cross.ChatID, in.OwnerEmail); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("cross-project catalog: %v", err)
	}
	if items, err := catalog.Catalog(in.ChatID, in.OwnerEmail); err != nil || len(items) != 1 {
		t.Fatalf("catalog: %v %v", items, err)
	}
	if _, err := a.Start(cross); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("cross-project start: %v", err)
	}
	f.access.mu.Lock()
	f.access.member = false
	f.access.mu.Unlock()
	if _, err := a.Start(in); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("revoked member: %v", err)
	}
	f.access.mu.Lock()
	f.access.admin = true
	f.access.mu.Unlock()
	if _, err := a.Start(in); err != nil {
		t.Fatal(err)
	}
	f.access.mu.Lock()
	f.access.registered = false
	f.access.mu.Unlock()
	if _, err := a.Read(api.AgentTurnQuery{RequestID: "job"}); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("removed owner read: %v", err)
	}
	f.access.mu.Lock()
	f.access.registered = true
	f.access.mu.Unlock()
	i, _, _ := f.store.Get(context.Background(), "reminders")
	i.Status = applications.StatusStopped
	_ = f.store.Put(context.Background(), i)
	if _, err := a.Start(in); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("stopped backend: %v", err)
	}
}
func TestApplicationToolsFenceCallsAndStampOpaqueContext(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	s := f.service(t)
	request := runservice.ApplicationToolRequest{Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project", ApplicationInstanceID: "reminders", ApplicationRequestID: "job", Context: json.RawMessage(`{"job":42}`)}
	access, err := s.IssueApplicationTools(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	token := access.Env["REMOTE_APPLICATION_GRANT"]
	forged := api.Request{Method: "POST", Path: "own-command", Agent: &api.AgentContext{ChatID: "forged"}, Caller: api.Caller{Email: "attacker", IsAdmin: true}}
	if _, err := s.CallAgentApplication(context.Background(), token, "build-monitor", forged); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("background crossed application: %v", err)
	}
	if _, err := s.CallAgentApplication(context.Background(), token, "reminders", forged); err != nil {
		t.Fatal(err)
	}
	f.host.mu.Lock()
	received := f.host.requests[0]
	f.host.mu.Unlock()
	if received.Caller.Email != "owner@example.com" || received.Caller.IsAdmin || received.Agent.ChatID != "chat" || !received.Agent.Background || received.Agent.RequestID != "job" || string(received.Agent.Context) != `{"job":42}` {
		t.Fatalf("host context: %+v", received)
	}
	if _, err := s.CallBackend(context.Background(), "reminders", forged, svcCaller("owner@example.com", false)); err != nil {
		t.Fatal(err)
	}
	f.host.mu.Lock()
	browser := f.host.requests[1]
	f.host.mu.Unlock()
	if browser.Agent != nil {
		t.Fatal("browser forged background context")
	}
	f.access.mu.Lock()
	f.access.member = false
	f.access.mu.Unlock()
	if _, err := s.CallAgentApplication(context.Background(), token, "reminders", forged); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("stale membership: %v", err)
	}
	access.Revoke()
	if _, err := s.CallAgentApplication(context.Background(), token, "reminders", forged); !errors.Is(err, applications.ErrInvalidAgentGrant) {
		t.Fatalf("revoked grant: %v", err)
	}
}
func TestBackgroundRecoveryUsesManifestAndLifecycle(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	app := f.registry["build-monitor"]
	app.Backend = &service.ApplicationBackend{}
	f.registry["build-monitor"] = app
	_ = f.store.Put(context.Background(), applications.Instance{ID: "stopped", ApplicationID: "reminders", Scope: applications.ScopeProject, ProjectID: "project", Status: applications.StatusStopped})
	s := f.service(t)
	s.RestoreBackground(context.Background())
	s.RestoreBackground(context.Background())
	f.host.mu.Lock()
	defer f.host.mu.Unlock()
	if len(f.host.ensured) != 2 || f.host.ensured[0] != "reminders" || f.host.ensured[1] != "reminders" {
		t.Fatalf("background policy: %+v", f.host.ensured)
	}
}

func TestNoEligibleApplicationsDoNotBlockOrdinaryPromptTools(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	f.store.byProject = nil
	f.access.registered = false
	s := f.service(t)
	access, err := s.IssueApplicationTools(context.Background(), runservice.ApplicationToolRequest{Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project"})
	if err != nil || len(access.Env) != 0 {
		t.Fatalf("absent applications blocked ordinary turn: %+v %v", access, err)
	}
}

type svcFailingReceipts struct {
	service.AgentTurnRepository
	blocked  atomic.Bool
	attempts atomic.Int32
}

func (s *svcFailingReceipts) Put(ctx context.Context, id string, record applications.AgentTurnRecord) error {
	if record.Turn.Status == "succeeded" || record.Turn.Status == "failed" {
		s.attempts.Add(1)
		if s.blocked.Load() {
			return errors.New("disk unavailable")
		}
	}
	return s.AgentTurnRepository.Put(ctx, id, record)
}
func TestResultWriteFailureKeepsAcceptedTurnAndAdmission(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	receipts := &svcFailingReceipts{AgentTurnRepository: f.repo}
	receipts.blocked.Store(true)
	f.repo = receipts
	s := f.service(t)
	a := s.AgentTurnsForInstance("reminders")
	in := svcAgentInput("job")
	if _, err := a.Start(in); err != nil {
		t.Fatal(err)
	}
	f.prompts.finish(0, runservice.RunResult{Output: "done"})
	svcEventually(t, func() bool { return receipts.attempts.Load() > 0 })
	if _, err := a.Start(in); err != nil || f.prompts.count() != 1 {
		t.Fatal("failed receipt write duplicated accepted turn")
	}
	if _, err := s.AgentTurnsForInstance("build-monitor").Start(svcAgentInput("second")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Start(svcAgentInput("third")); !errors.Is(err, api.ErrAgentBusy) {
		t.Fatalf("released admission before durability: %v", err)
	}
	receipts.blocked.Store(false)
	svcEventually(t, func() bool {
		turn, err := a.Read(api.AgentTurnQuery{RequestID: "job"})
		return err == nil && turn.Status == "succeeded"
	})
	if _, err := a.Start(svcAgentInput("third")); err != nil {
		t.Fatal(err)
	}
}
func TestUninstallRemovesReceiptsAndLateCompletionCannotRestoreThem(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	s := f.service(t)
	if _, err := s.AgentTurnsForInstance("reminders").Start(svcAgentInput("job")); err != nil {
		t.Fatal(err)
	}
	if err := s.Uninstall(context.Background(), "reminders"); err != nil {
		t.Fatal(err)
	}
	f.prompts.finish(0, runservice.RunResult{Output: "late result"})
	s.Close()
	if _, found, err := f.repo.Get(context.Background(), "reminders", "job"); err != nil || found {
		t.Fatalf("uninstalled receipt recreated: %t %v", found, err)
	}
}

func (p svcPrivateChats) CatalogForScope(_ context.Context, id chat.ProjectID, a runservice.Actor) ([]api.AgentHarness, error) {
	if id != "project" || a.Email != "owner@example.com" {
		return nil, api.ErrAgentAccess
	}
	return []api.AgentHarness{{Harness: "claude"}}, nil
}

// TestPrivateAgentTurns checks that omitting the ID uses the app's own inbox,
// including retries, and a private ID cannot cross installations or owners.
func TestPrivateAgentTurns(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	s := f.service(t)
	app := s.AgentTurnsForInstance("reminders")
	in := svcAgentInput("new")
	in.ChatID = ""
	if _, err := app.(api.AgentCatalog).Catalog("", in.OwnerEmail); err != nil {
		t.Fatal(err)
	}
	first, err := app.Start(in)
	if err != nil || first.ChatID == "" || string(f.prompts.inputs[0].ChatID) != first.ChatID {
		t.Fatalf("new chat: %+v %v", first, err)
	}
	if retry, err := app.Start(in); err != nil || retry.ChatID != first.ChatID || f.prompts.count() != 1 {
		t.Fatal("new chat retry created a second turn")
	}
	in.RequestID = "next"
	in.ChatID = first.ChatID
	second := s.AgentTurnsForInstance("build-monitor")
	if _, err := second.Start(in); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("cross-installation start: %v", err)
	}
	if _, err := second.(api.AgentCatalog).Catalog(in.ChatID, in.OwnerEmail); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatal("cross-installation catalog")
	}
	other := in
	other.OwnerEmail = "other@example.com"
	if _, err := app.Start(other); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatal("cross-owner start")
	}
	f.prompts.finish(0, runservice.RunResult{Output: "done"})
	svcEventually(t, func() bool {
		turn, err := app.Read(api.AgentTurnQuery{RequestID: "new"})
		return err == nil && turn.Status == "succeeded"
	})
	if next, err := app.Start(in); err != nil || next.ChatID != first.ChatID {
		t.Fatalf("continuation: %+v %v", next, err)
	}
	f.prompts.finish(1, runservice.RunResult{Output: "done"})
}

func TestPrivateScheduledTasksPackageCannotUseProjectChat(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	id := applications.ScheduledTasksID
	app := f.registry["reminders"]
	app.ID, app.Source, app.Private = id, applications.SourceUploaded, true
	f.registry[id] = app
	err := f.store.Put(t.Context(), applications.Instance{
		ID: "scheduler", ApplicationID: id, Scope: applications.ScopeProject,
		ProjectID: "project", Status: applications.StatusRunning,
	})
	if err != nil {
		t.Fatal(err)
	}
	deps := f.dependencies()
	projectPrompts := &svcRuntimePrompts{}
	deps.ProjectPrompts = projectPrompts
	s := service.New(f.registry, f.store, nil, nil, nil, service.WithAgentRuntime(t.Context(), deps))
	defer s.Close()

	in := svcAgentInput("private-job")
	turn, err := s.AgentTurnsForInstance("scheduler").Start(in)
	if err != nil || turn.ChatID == in.ChatID || f.prompts.count() != 1 || projectPrompts.count() != 0 {
		t.Fatalf("private package routing: %+v %v", turn, err)
	}
	f.prompts.finish(0, runservice.RunResult{Output: "done"})
}

func TestAgentOverrideRetry(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	app := f.service(t).AgentTurnsForInstance("reminders")
	in := svcAgentInput("custom")
	in.Overrides = &api.AgentOverrides{SystemPrompt: "custom"}
	if _, err := app.Start(in); err != nil {
		t.Fatal(err)
	}
	f.prompts.finish(0, runservice.RunResult{Output: "done"})
	svcEventually(t, func() bool {
		turn, err := app.Read(api.AgentTurnQuery{RequestID: in.RequestID})
		return err == nil && turn.Status == "succeeded"
	})
	turn, err := app.(api.AgentStreamer).Stream(t.Context(), in, func(api.AgentStreamEvent) (api.AgentToolResult, error) {
		t.Fatal("duplicate request replayed the stream")
		return api.AgentToolResult{}, nil
	})
	if err != nil || turn.Output != "done" {
		t.Fatal(turn, err)
	}
	in.Overrides.SystemPrompt = "changed"
	if _, err := app.Start(in); !errors.Is(err, api.ErrAgentRequestChanged) {
		t.Fatal(err)
	}
	in.Overrides = nil
	if _, err := app.Start(in); !errors.Is(err, api.ErrAgentRequestChanged) {
		t.Fatal(err)
	}
}
