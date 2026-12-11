package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	"github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type repairLifecycle struct {
	projectservice.ContainerLifecycle
}

func (repairLifecycle) Ensure(context.Context, projectservice.Meta) error { return nil }
func (repairLifecycle) State(context.Context, string) (projectservice.ContainerState, error) {
	return project.ContainerStateRunning, nil
}
func (repairLifecycle) Busy(context.Context, string) (bool, error) { return false, nil }

// Exercise real shell failure/repair, using an isolated workspace. The usersetup
// adapter's tests separately exercise its production wrapper and markers.
type shellSetup struct {
	workspace string
	calls     int
}

func (s *shellSetup) Ensure(ctx context.Context, _ string, _ map[string]string) error {
	s.calls++
	cmd := exec.CommandContext(ctx, "bash", "-e", filepath.Join(s.workspace, "setup.sh"))
	cmd.Dir = s.workspace
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", project.ErrSetupFailed, out)
	}
	return nil
}
func (s *shellSetup) Verify(ctx context.Context, name string, env map[string]string) error {
	return s.Ensure(ctx, name, env)
}

type repairIdentities struct{ registered, admin bool }

func (i *repairIdentities) IsRegistered(context.Context, string) (bool, error) {
	return i.registered, nil
}
func (i *repairIdentities) IsAdmin(context.Context, string) (bool, error) { return i.admin, nil }

type repairGate struct{ blocked bool }

func (g *repairGate) Blocked() bool { return g.blocked }

type repairAgent struct {
	projects          *projectservice.Service
	workspace         string
	requests          []harnessservice.RunRequest
	fail, leaveBroken bool
	entered           chan struct{}
	resume            <-chan struct{}
}

func (*repairAgent) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return harnessservice.PromptWithHistory(history, prompt)
}

func (*repairAgent) ID() harnessservice.ProviderID                              { return harnessservice.ProviderCodex }
func (*repairAgent) Parser(harnessservice.RunRequest) harnessservice.LineParser { return nil }
func (*repairAgent) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{}, nil
}
func (p *repairAgent) Run(ctx context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	p.requests = append(p.requests, req)
	if _, err := p.projects.StartForHarness(ctx, projectservice.ID(req.ProjectID)); err != nil {
		return err
	}
	if p.entered != nil {
		close(p.entered)
	}
	if p.resume != nil {
		select {
		case <-p.resume:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if p.fail {
		return errors.New("agent authentication unavailable")
	}
	if !p.leaveBroken {
		if err := os.WriteFile(filepath.Join(p.workspace, "setup.sh"), []byte("#!/bin/bash\nprintf 'restored' > restored-tool\n"), 0700); err != nil {
			return err
		}
	}
	emit(harnessservice.Event{Type: harnessservice.EventRunCompleted, T: time.Now().UnixMilli(), Usage: json.RawMessage(`{"input_tokens":25,"output_tokens":10}`)})
	return nil
}

type repairUsage struct{ events []usageservice.RunEvent }

func (u *repairUsage) RecordRun(_ context.Context, event usageservice.RunEvent) {
	u.events = append(u.events, event)
}

type repairFixture struct {
	worker     *service.Repairer
	projects   *projectservice.Service
	chats      *memoryChats
	prompts    *service.Service
	project    projectservice.Meta
	source     servicechat.Meta
	provider   *repairAgent
	setup      *shellSetup
	identities *repairIdentities
	gate       *repairGate
	usage      *repairUsage
}

func newRepairFixture(t *testing.T) *repairFixture {
	t.Helper()
	ctx := context.Background()
	repo := newMemoryProjects(t.TempDir())
	meta, err := repo.Create(ctx, projectservice.Meta{Name: "repair", Slug: "repair", Status: project.StatusRunning})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(meta.Cwd, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(meta.Cwd, "setup.sh"), []byte("#!/bin/bash\nbash missing-installer.sh\n"), 0700); err != nil {
		t.Fatal(err)
	}
	setup := &shellSetup{workspace: meta.Cwd}
	projects := projectservice.New(repo, projectservice.ContainerDependencies{Lifecycle: repairLifecycle{}, Setup: setup}, nil, nil)
	meta, err = projects.Start(coreaccess.ContextWithSystemActor(ctx), meta.ID)
	if !errors.Is(err, project.ErrSetupFailed) {
		t.Fatal(err)
	}
	chats := newMemoryChats()
	source, err := chats.Create(ctx, servicechat.Meta{Title: "existing project chat", ProjectID: servicechat.ProjectID(meta.ID), Provider: harnessservice.ProviderCodex, AccountID: "saved-account", Model: "chosen-model", Mode: "plan", ApprovalPolicy: "on-request", SandboxPolicy: "workspace-write", Cwd: meta.Cwd})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := chats.AppendEvent(ctx, source.ID, servicechat.Event{Type: "user", UserEmail: "member@example.test", Text: "work on my project"}); err != nil {
		t.Fatal(err)
	}
	provider := &repairAgent{projects: projects, workspace: meta.Cwd}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	gate := &repairGate{}
	usage := &repairUsage{}
	prompts := service.New(chats, projects, service.NewHub(chats), registry, service.WithStartGate(gate), service.WithUsageRecorder(usage))
	identities := &repairIdentities{registered: true, admin: true}
	f := &repairFixture{projects: projects, chats: chats, prompts: prompts, project: meta, source: source, provider: provider, setup: setup, identities: identities, gate: gate, usage: usage}
	f.worker = service.NewRepairer(projects, chats, identities, prompts, gate)
	return f
}
func (f *repairFixture) meta(t *testing.T) projectservice.Meta {
	t.Helper()
	m, err := f.projects.Get(context.Background(), f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAutomaticRepairRunsAgentAndVerifiesRealScript(t *testing.T) {
	f := newRepairFixture(t)
	if err := f.worker.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	m := f.meta(t)
	if m.Status != project.StatusRunning || m.SetupFailed || m.SetupRepair.State != "succeeded" {
		t.Fatalf("repair result=%+v", m)
	}
	if f.setup.calls != 2 {
		t.Fatalf("setup ran %d times; want initial failure and independent verification", f.setup.calls)
	}
	if len(f.provider.requests) != 1 {
		t.Fatalf("agent attempts=%d", len(f.provider.requests))
	}
	r := f.provider.requests[0]
	if r.AccountID != "saved-account" || r.Model != "chosen-model" || r.Mode != "default" || r.Preferences.ApprovalPolicy != "on-request" || r.Preferences.SandboxPolicy != servicechat.NormalizeSandboxPolicy(f.source.SandboxPolicy) || r.ResumeID != "" {
		t.Fatalf("agent configuration not preserved: %+v", r)
	}
	if !strings.Contains(r.Prompt, "missing-installer.sh") || !strings.Contains(r.Prompt, "Do not hide failures") {
		t.Fatal("repair prompt missing diagnosis or repair boundaries")
	}
	if data, err := os.ReadFile(filepath.Join(f.project.Cwd, "restored-tool")); err != nil || string(data) != "restored" {
		t.Fatalf("tool was not restored: %q %v", data, err)
	}
	chat, err := f.chats.Get(context.Background(), servicechat.ID(m.SetupRepair.ChatID))
	if err != nil || !chat.SetupRepair || chat.Title != "Automatic setup repair" {
		t.Fatalf("missing visible repair chat: %+v %v", chat, err)
	}
	events, _ := f.chats.ReadEvents(context.Background(), chat.ID)
	if events[0].UserEmail != "member@example.test" {
		t.Fatal("repair lost originating actor")
	}
	// A new worker represents a backend restart. Successful repair stays done.
	worker := service.NewRepairer(f.projects, f.chats, f.identities, f.prompts, f.gate)
	if err := worker.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.provider.requests) != 1 {
		t.Fatal("restart repeated completed repair")
	}
}

func TestFailedOrUnverifiedRepairsDoNotLoopAfterRestart(t *testing.T) {
	for _, agentFailure := range []bool{false, true} {
		t.Run(fmt.Sprint(agentFailure), func(t *testing.T) {
			f := newRepairFixture(t)
			f.provider.fail = agentFailure
			f.provider.leaveBroken = !agentFailure
			if err := f.worker.Reconcile(context.Background()); err != nil {
				t.Fatal(err)
			}
			m := f.meta(t)
			if !m.NeedsSetupRepair() || m.SetupRepair.State != "failed" {
				t.Fatalf("failed repair hidden: %+v", m)
			}
			events, _ := f.chats.ReadEvents(context.Background(), servicechat.ID(m.SetupRepair.ChatID))
			for _, e := range events {
				if e.Type == "complete" && e.Status != "failed" {
					t.Fatal("reported success before setup verification")
				}
			}
			if !agentFailure && (len(f.usage.events) != 1 || len(f.usage.events[0].Usage) == 0) {
				t.Fatal("failed verification discarded the completed agent's usage")
			}
			worker := service.NewRepairer(f.projects, f.chats, f.identities, f.prompts, f.gate)
			if err := worker.Reconcile(context.Background()); err != nil {
				t.Fatal(err)
			}
			if len(f.provider.requests) != 1 {
				t.Fatal("unsuccessful repair retried automatically")
			}
			// The failed repair must not lock users out of their harness.
			if _, err := f.projects.StartForHarness(context.Background(), m.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRecoveryWaitsForMaintenanceAndEligibleActor(t *testing.T) {
	f := newRepairFixture(t)
	f.gate.blocked = true
	if err := f.worker.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.meta(t).SetupRepair != nil || len(f.provider.requests) > 0 {
		t.Fatal("repair ran during update")
	}
	f.gate.blocked = false
	f.identities.registered = false
	if err := f.worker.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.meta(t).SetupRepair.State != "blocked" || len(f.provider.requests) > 0 {
		t.Fatal("repair used removed identity")
	}
	f.identities.registered = true
	f.identities.admin = false // no project membership
	if err := f.worker.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.provider.requests) > 0 {
		t.Fatal("repair used identity without project access")
	}
	f.identities.admin = true
	if err := f.worker.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.meta(t).SetupRepair.State != "succeeded" {
		t.Fatal("blocked recovery did not resume after valid identity")
	}
}

func TestInterruptedClaimIsNotAutomaticallyReissued(t *testing.T) {
	f := newRepairFixture(t)
	claimed, err := f.projects.ClaimSetupRepair(context.Background(), f.project.ID, string(f.source.ID))
	if err != nil || !claimed {
		t.Fatalf("claim=%v %v", claimed, err)
	}
	if err := f.worker.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.provider.requests) > 0 || f.meta(t).SetupRepair.State != "failed" {
		t.Fatal("interrupted claim launched another run")
	}
}

func TestRepairReservesProjectUntilVerificationCompletes(t *testing.T) {
	f := newRepairFixture(t)
	f.provider.entered = make(chan struct{})
	resume := make(chan struct{})
	f.provider.resume = resume
	done := make(chan error, 1)
	go func() { done <- f.worker.Reconcile(context.Background()) }()
	select {
	case <-f.provider.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("repair did not start")
	}
	_, err := f.prompts.Start(service.StartInput{ChatID: f.source.ID, Prompt: "concurrent work"}, nil)
	if !errors.Is(err, run.ErrSetupRepairRunning) {
		t.Errorf("interactive prompt overlapped repair: %v", err)
	}
	close(resume)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type hangingPrompts struct{}

func (hangingPrompts) ProjectBusy(projectservice.ID) bool { return false }
func (hangingPrompts) Start(service.StartInput, func(servicechat.Event)) (service.RunHandle, error) {
	return service.RunHandle{Done: make(chan service.RunResult)}, nil
}

func TestRecoveryDeadlineBoundsAnUnresponsiveAgent(t *testing.T) {
	f := newRepairFixture(t)
	synctest.Test(t, func(t *testing.T) {
		worker := service.NewRepairer(f.projects, f.chats, f.identities, hangingPrompts{}, f.gate)
		started := time.Now()
		if err := worker.Reconcile(context.Background()); err != nil {
			t.Fatal(err)
		}
		if time.Since(started) != 30*time.Minute {
			t.Fatalf("unexpected recovery deadline: %s", time.Since(started))
		}
		if f.meta(t).SetupRepair.State != "failed" {
			t.Fatal("timed-out recovery left running state")
		}
	})
}

type partiallyUnavailableProjects struct {
	*projectservice.Service
	first projectservice.Meta
	err   error
}

func (p partiallyUnavailableProjects) List(ctx context.Context) ([]projectservice.Meta, error) {
	projects, err := p.Service.List(ctx)
	return append([]projectservice.Meta{p.first}, projects...), err
}

func (p partiallyUnavailableProjects) ClaimSetupRepair(ctx context.Context, id projectservice.ID, chatID string) (bool, error) {
	if id == p.first.ID {
		return false, p.err
	}
	return p.Service.ClaimSetupRepair(ctx, id, chatID)
}

func TestOneUnavailableContainerDoesNotBlockFleetRecovery(t *testing.T) {
	f := newRepairFixture(t)
	unavailable := f.project
	unavailable.ID = "deadbeef"
	source, err := f.chats.Create(context.Background(), servicechat.Meta{ProjectID: servicechat.ProjectID(unavailable.ID), Provider: harnessservice.ProviderCodex})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.chats.AppendEvent(context.Background(), source.ID, servicechat.Event{Type: "user", UserEmail: "member@example.test"}); err != nil {
		t.Fatal(err)
	}
	inspectionErr := errors.New("container inspection failed")
	projects := partiallyUnavailableProjects{Service: f.projects, first: unavailable, err: inspectionErr}
	worker := service.NewRepairer(projects, f.chats, f.identities, f.prompts, f.gate)
	if err := worker.Reconcile(context.Background()); !errors.Is(err, inspectionErr) {
		t.Fatalf("inspection failure not reported: %v", err)
	}
	if f.meta(t).SetupRepair == nil || f.meta(t).SetupRepair.State != "succeeded" {
		t.Fatal("first container failure blocked later project recovery")
	}
}
