package tests

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	"github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// repairProjects is a project list whose one project's setup failed.
type repairProjects struct {
	mu        sync.Mutex
	projects  []projectservice.Meta
	listErr   error
	lists     int
	claim     bool
	claimErr  error
	setErr    error
	getErr    error
	access    bool
	accessErr error
	current   *projectservice.SetupRepair
	sets      []*projectservice.SetupRepair
}

func (p *repairProjects) List(context.Context) ([]projectservice.Meta, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lists++
	return p.projects, p.listErr
}
func (p *repairProjects) Get(context.Context, projectservice.ID) (projectservice.Meta, error) {
	return projectservice.Meta{SetupRepair: p.current}, p.getErr
}
func (p *repairProjects) HasAccess(context.Context, projectservice.ID, string) (bool, error) {
	return p.access, p.accessErr
}
func (p *repairProjects) ClaimSetupRepair(context.Context, projectservice.ID, string) (bool, error) {
	return p.claim, p.claimErr
}
func (p *repairProjects) SetSetupRepair(_ context.Context, _ projectservice.ID, repair *projectservice.SetupRepair) error {
	p.sets = append(p.sets, repair)
	if repair != nil && p.setErr == nil {
		p.current = repair
	}
	return p.setErr
}

// repairRuns starts repair runs that end with result at once.
type repairRuns struct {
	err    error
	result service.RunResult
	busy   bool
	inputs []service.StartInput
}

func (r *repairRuns) Start(input service.StartInput, _ func(servicechat.Event)) (service.RunHandle, error) {
	r.inputs = append(r.inputs, input)
	if r.err != nil {
		return service.RunHandle{}, r.err
	}
	done := make(chan service.RunResult, 1)
	done <- r.result
	close(done)
	return service.RunHandle{Done: done}, nil
}
func (r *repairRuns) ProjectBusy(projectservice.ID) bool { return r.busy }

// failingIdentities cannot say who a user is.
type failingIdentities struct{ registeredErr, adminErr error }

func (i failingIdentities) IsRegistered(context.Context, string) (bool, error) {
	return i.registeredErr == nil, i.registeredErr
}
func (i failingIdentities) IsAdmin(context.Context, string) (bool, error) { return false, i.adminErr }

// newRepairRig returns a failed project with one chat a member prompted in.
func newRepairRig(t *testing.T) (*repairProjects, *memoryChats, servicechat.Meta) {
	t.Helper()
	project := projectservice.Meta{ID: "a1b2c3d4", Status: project.StatusError, SetupFailed: true, ErrorMsg: "setup failed: exit 1"}
	chats := newMemoryChats()
	source, err := chats.Create(context.Background(), servicechat.Meta{ProjectID: servicechat.ProjectID(project.ID), Provider: harnessservice.ProviderCodex, Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := chats.AppendEvent(context.Background(), source.ID, servicechat.Event{Type: "user", UserEmail: "member@example.test"}); err != nil {
		t.Fatal(err)
	}
	return &repairProjects{projects: []projectservice.Meta{project}, claim: true, access: true}, chats, source
}

func chatCount(t *testing.T, chats *memoryChats) int {
	t.Helper()
	all, err := chats.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(all)
}

func TestRepairerReleasesTheClaimWhenTheRunCannotStart(t *testing.T) {
	for _, refused := range []error{run.ErrMaintenance, run.ErrSetupRepairRunning, project.ErrProjectBusy} {
		projects, chats, _ := newRepairRig(t)
		runs := &repairRuns{err: refused}
		if err := service.NewRepairer(projects, chats, &repairIdentities{registered: true, admin: true}, runs, nil).Reconcile(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(projects.sets) != 1 || projects.sets[0] != nil || chatCount(t, chats) != 1 {
			t.Fatalf("%v: sets = %v, chats = %d", refused, projects.sets, chatCount(t, chats))
		}
		if !strings.Contains(runs.inputs[0].Prompt, "setup failed: exit 1") || runs.inputs[0].Actor.Email != "member@example.test" || !runs.inputs[0].Actor.IsAdmin {
			t.Fatalf("repair input = %+v", runs.inputs[0])
		}
	}

	// Any other refusal fails the repair visibly.
	projects, chats, _ := newRepairRig(t)
	if err := service.NewRepairer(projects, chats, &repairIdentities{registered: true}, &repairRuns{err: errors.New("no agent")}, nil).Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(projects.sets) != 1 || projects.sets[0].State != "failed" {
		t.Fatalf("sets = %+v", projects.sets)
	}
	all, _ := chats.List(context.Background())
	events, _ := chats.ReadEvents(context.Background(), all[1].ID)
	if len(events) != 1 || events[0].Subtype != "setup_repair_failed" {
		t.Fatalf("repair chat events = %+v", events)
	}

	// Releasing the claim can fail too.
	projects, chats, _ = newRepairRig(t)
	projects.setErr = errors.New("project unwritable")
	if err := service.NewRepairer(projects, chats, &repairIdentities{registered: true, admin: true}, &repairRuns{err: run.ErrMaintenance}, nil).Reconcile(context.Background()); !errors.Is(err, projects.setErr) {
		t.Fatalf("release failure: %v", err)
	}
}

func TestRepairerDropsItsChatWithoutAClaim(t *testing.T) {
	for _, claimErr := range []error{nil, errors.New("claim failed")} {
		projects, chats, _ := newRepairRig(t)
		projects.claim, projects.claimErr = false, claimErr
		runs := &repairRuns{}
		err := service.NewRepairer(projects, chats, &repairIdentities{registered: true, admin: true}, runs, nil).Reconcile(context.Background())
		if !errors.Is(err, claimErr) || len(runs.inputs) != 0 || chatCount(t, chats) != 1 {
			t.Fatalf("claim %v: err = %v, runs = %d, chats = %d", claimErr, err, len(runs.inputs), chatCount(t, chats))
		}
	}
}

func TestRepairerRecordsOnlyItsOwnResult(t *testing.T) {
	for _, tc := range []struct {
		name     string
		projects func(*repairProjects) service.RepairProjects
		wantErr  bool
		event    bool
	}{
		{name: "verified", projects: func(p *repairProjects) service.RepairProjects { return p }, event: true},
		{name: "superseded by a newer repair", projects: func(p *repairProjects) service.RepairProjects { return supersedingProjects{p} }},
		{name: "project unreadable", projects: func(p *repairProjects) service.RepairProjects { p.getErr = errors.New("unreadable"); return p }, wantErr: true},
		{name: "result unwritable", projects: func(p *repairProjects) service.RepairProjects { p.setErr = errors.New("unwritable"); return p }, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			projects, chats, _ := newRepairRig(t)
			repairer := service.NewRepairer(tc.projects(projects), chats, &repairIdentities{registered: true, admin: true}, &repairRuns{}, nil)
			if err := repairer.Reconcile(context.Background()); (err != nil) != tc.wantErr {
				t.Fatalf("err = %v", err)
			}
			all, _ := chats.List(context.Background())
			events, _ := chats.ReadEvents(context.Background(), all[len(all)-1].ID)
			if got := len(events) == 1 && events[0].Subtype == "setup_repair_succeeded"; got != tc.event {
				t.Fatalf("repair chat events = %+v", events)
			}
		})
	}
}

// supersedingProjects reports a newer repair whenever it is read.
type supersedingProjects struct{ *repairProjects }

func (p supersedingProjects) Get(context.Context, projectservice.ID) (projectservice.Meta, error) {
	return projectservice.Meta{SetupRepair: &projectservice.SetupRepair{ChatID: "newer", State: "running"}}, nil
}

func TestRepairerNeedsAnEligibleMember(t *testing.T) {
	for _, tc := range []struct {
		name       string
		identities service.RepairIdentities
		setup      func(*repairProjects, *memoryChats, servicechat.Meta)
	}{
		{name: "identity unknown", identities: failingIdentities{registeredErr: errors.New("directory down")}},
		{name: "admin flag unknown", identities: failingIdentities{adminErr: errors.New("directory down")}},
		{name: "membership unknown", identities: &repairIdentities{registered: true}, setup: func(p *repairProjects, _ *memoryChats, _ servicechat.Meta) { p.accessErr = errors.New("acl down") }},
		{name: "application prompt", identities: &repairIdentities{registered: true, admin: true}, setup: func(_ *repairProjects, c *memoryChats, source servicechat.Meta) {
			c.mu.Lock()
			c.events[source.ID][0].ApplicationID = "scheduled-tasks"
			c.mu.Unlock()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			projects, chats, source := newRepairRig(t)
			if tc.setup != nil {
				tc.setup(projects, chats, source)
			}
			runs := &repairRuns{}
			repairer := service.NewRepairer(projects, chats, tc.identities, runs, nil)
			if err := repairer.Reconcile(context.Background()); err != nil {
				t.Fatal(err)
			}
			if len(runs.inputs) != 0 || len(projects.sets) != 1 || projects.sets[0].State != "blocked" {
				t.Fatalf("runs = %d, sets = %+v", len(runs.inputs), projects.sets)
			}
			// The same block is not written again.
			projects.projects[0].SetupRepair = projects.sets[0]
			if err := repairer.Reconcile(context.Background()); err != nil || len(projects.sets) != 1 {
				t.Fatalf("repeated block: %v %+v", err, projects.sets)
			}
		})
	}
}

func TestRepairerReconcileSkipsWhatItMustNotRepair(t *testing.T) {
	ctx := context.Background()
	projects, chats, _ := newRepairRig(t)
	projects.listErr = errors.New("list failed")
	if err := service.NewRepairer(projects, chats, &repairIdentities{}, &repairRuns{}, nil).Reconcile(ctx); !errors.Is(err, projects.listErr) {
		t.Fatalf("list failure: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := service.NewRepairer(projects, chats, &repairIdentities{}, &repairRuns{}, nil).Reconcile(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}

	projects, chats, _ = newRepairRig(t)
	runs := &repairRuns{busy: true}
	if err := service.NewRepairer(projects, chats, &repairIdentities{registered: true, admin: true}, runs, nil).Reconcile(ctx); err != nil || len(runs.inputs) != 0 {
		t.Fatalf("busy project: %v %d", err, len(runs.inputs))
	}
	projects.projects[0].SetupRepair = &projectservice.SetupRepair{State: "failed"}
	runs.busy = false
	if err := service.NewRepairer(projects, chats, &repairIdentities{registered: true, admin: true}, runs, nil).Reconcile(ctx); err != nil || len(runs.inputs) != 0 {
		t.Fatalf("failed repair retried: %v %d", err, len(runs.inputs))
	}
	projects.projects[0].SetupRepair = &projectservice.SetupRepair{State: "running", ChatID: "c"}
	projects.setErr = errors.New("unwritable")
	if err := service.NewRepairer(projects, chats, &repairIdentities{registered: true, admin: true}, runs, nil).Reconcile(ctx); !errors.Is(err, projects.setErr) {
		t.Fatalf("interrupted repair: %v", err)
	}

	// A gate that closes during the pass stops it.
	projects, chats, _ = newRepairRig(t)
	projects.projects = append(projects.projects, projects.projects[0])
	gate := &closingGate{}
	runs = &repairRuns{}
	if err := service.NewRepairer(projects, chats, &repairIdentities{registered: true, admin: true}, runs, gate).Reconcile(ctx); err != nil || len(runs.inputs) != 0 {
		t.Fatalf("gate closed: %v %d", err, len(runs.inputs))
	}
}

// closingGate opens for the first check only.
type closingGate struct{ checks int }

func (g *closingGate) Blocked() bool {
	g.checks++
	return g.checks > 1
}

func TestRepairerRunRepeatsUntilCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		projects, chats, _ := newRepairRig(t)
		projects.listErr = errors.New("list failed")
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			service.NewRepairer(projects, chats, &repairIdentities{}, &repairRuns{}, nil).Run(ctx)
			close(done)
		}()
		synctest.Wait()
		time.Sleep(run.SetupRepairInterval)
		synctest.Wait()
		projects.mu.Lock()
		lists := projects.lists
		projects.mu.Unlock()
		if lists != 2 {
			t.Fatalf("passes = %d, want one at start and one per interval", lists)
		}
		cancel()
		<-done
	})
}
