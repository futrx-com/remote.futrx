package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"context"
	"errors"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
)

// Any accidental use of the legacy copying path fails immediately, without
// allocating a fixture proportional to a long conversation's history.
type branchOnlyRepository struct {
	*forkRepository
	forkCalls   int
	rewindCalls int
	cutoff      int64
	forkMeta    service.Meta
	branchErr   error
	gate        *branchIdleGate
}

func (*branchOnlyRepository) ReadEvents(context.Context, service.ID) ([]service.Event, error) {
	panic("branch operation must not load full history")
}
func (*branchOnlyRepository) Create(context.Context, service.Meta) (service.Meta, error) {
	panic("branch operation must not create a copied chat")
}
func (*branchOnlyRepository) AppendEvent(context.Context, service.ID, service.Event) (service.Event, error) {
	panic("branch operation must not copy events")
}
func (*branchOnlyRepository) TruncateEventsBefore(context.Context, service.ID, int64) ([]service.Event, error) {
	panic("branch rewind must not materialize legacy history")
}
func (r *branchOnlyRepository) ForkChat(_ context.Context, id service.ID, meta service.Meta, cutoff int64) (service.Meta, error) {
	if id != r.source.ID {
		panic("wrong fork source")
	}
	r.forkCalls++
	r.cutoff = cutoff
	r.forkMeta = meta
	meta.ID = "feedface"
	return meta, r.branchErr
}
func (r *branchOnlyRepository) RewindBranch(_ context.Context, id service.ID, cutoff int64) error {
	if id != r.source.ID {
		panic("wrong rewind target")
	}
	if r.gate != nil && !r.gate.inside {
		panic("rewind happened outside idle gate")
	}
	r.rewindCalls++
	r.cutoff = cutoff
	return r.branchErr
}

type branchIdleGate struct {
	running, inside bool
	calls           int
}

func (g *branchIdleGate) IsRunning(service.ID) bool                { return g.running }
func (g *branchIdleGate) Cancel(context.Context, service.ID) error { return nil }
func (g *branchIdleGate) MutateIdle(_ service.ID, fn func() error) error {
	g.calls++
	if g.running {
		return chat.ErrChatRunning
	}
	g.inside = true
	defer func() { g.inside = false }()
	return fn()
}

func TestForkUsesBranchPortWithoutReadingOrCopyingHistory(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[fail], func(t *testing.T) {
			repo := &branchOnlyRepository{forkRepository: &forkRepository{source: service.Meta{
				ID: "deadbeef", Title: "Source", Provider: chat.ProviderCodex, AccountID: "account", ProjectID: "project",
				Sessions: service.SessionIDs{chat.ProviderCodex: "native-codex", chat.ProviderClaude: "native-claude"},
			}}}
			if fail {
				repo.branchErr = errors.New("branch failed")
			}
			svc := service.New(repo, nil, nil, service.WithBranchForker(repo), service.WithSessionPolicy(forkSessionPolicy{string(chat.ProviderCodex): true}))
			fork, err := svc.Fork(coreaccess.ContextWithSystemActor(context.Background()), "deadbeef")
			if !errors.Is(err, repo.branchErr) {
				t.Fatalf("error %v", err)
			}
			if repo.forkCalls != 1 || repo.cutoff != -1 {
				t.Fatalf("calls=%d cutoff=%d", repo.forkCalls, repo.cutoff)
			}
			if len(repo.forkMeta.Sessions) != 0 || repo.forkMeta.ForkPending || repo.forkMeta.CodexSessionID != "" {
				t.Fatalf("fork reused native context: %+v", repo.forkMeta)
			}
			if fork.Provider != chat.ProviderCodex || fork.AccountID != "account" || fork.ProjectID != "project" {
				t.Fatalf("fork routing changed: %+v", fork)
			}
		})
	}
}

func TestRewindUsesBranchPortInsideIdleGateWithoutLoadingHistory(t *testing.T) {
	for _, tc := range []struct {
		name      string
		running   bool
		branchErr error
	}{
		{name: "success"}, {name: "running", running: true}, {name: "failed", branchErr: errors.New("rewind failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gate := &branchIdleGate{running: tc.running}
			repo := &branchOnlyRepository{forkRepository: &forkRepository{source: service.Meta{ID: "deadbeef"}}, gate: gate, branchErr: tc.branchErr}
			svc := service.New(repo, nil, gate, service.WithBranchRewinder(repo))
			events, err := svc.Rewind(context.Background(), "deadbeef", 123)
			wantErr := tc.branchErr
			if tc.running {
				wantErr = chat.ErrChatRunning
			}
			if !errors.Is(err, wantErr) {
				t.Fatalf("error=%v want=%v", err, wantErr)
			}
			if len(events) != 0 {
				t.Fatal("rewind returned full history")
			}
			if gate.calls != 1 {
				t.Fatalf("idle gate calls=%d", gate.calls)
			}
			wantCalls := 1
			if tc.running {
				wantCalls = 0
			}
			if repo.rewindCalls != wantCalls {
				t.Fatalf("branch calls=%d want=%d", repo.rewindCalls, wantCalls)
			}
		})
	}
}

func TestBranchForkStillAuthorizesBeforeStorage(t *testing.T) {
	repo := &branchOnlyRepository{forkRepository: &forkRepository{source: service.Meta{ID: "deadbeef", ProjectID: "project", Provider: chat.ProviderCodex}}}
	svc := service.New(repo, nil, nil, service.WithBranchForker(repo), service.WithAuthorizer(&denyCreation{}))
	if _, err := svc.Fork(context.Background(), "deadbeef"); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("error=%v", err)
	}
	if repo.forkCalls != 0 {
		t.Fatal("denied branch fork reached storage")
	}
}
