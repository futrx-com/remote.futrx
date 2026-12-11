package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

// memoryChats is an in-memory chat store. Like the SQLite store, it numbers
// events in order, writes a batch of streamed events all or nothing, and
// keeps each event as JSON, so it refuses an event that cannot be encoded and
// drops transient fields.
type memoryChats struct {
	mu      sync.Mutex
	nextID  int
	nextSeq int64
	metas   map[chatservice.ID]chatservice.Meta
	events  map[chatservice.ID][]chatservice.Event
	order   []chatservice.ID
	// appendErr, when set, fails every write.
	appendErr error
}

func newMemoryChats() *memoryChats {
	return &memoryChats{metas: map[chatservice.ID]chatservice.Meta{}, events: map[chatservice.ID][]chatservice.Event{}}
}

func (s *memoryChats) List(context.Context) ([]chatservice.Meta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]chatservice.Meta, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.metas[id])
	}
	return out, nil
}

func (s *memoryChats) Create(_ context.Context, meta chatservice.Meta) (chatservice.Meta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if meta.ID == "" {
		s.nextID++
		meta.ID = chatservice.ID(fmt.Sprintf("c0ffee%06x", s.nextID))
	}
	if _, ok := s.metas[meta.ID]; ok {
		return chatservice.Meta{}, fmt.Errorf("chat %s exists", meta.ID)
	}
	s.metas[meta.ID] = meta
	s.order = append(s.order, meta.ID)
	return meta, nil
}

func (s *memoryChats) Get(_ context.Context, id chatservice.ID) (chatservice.Meta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	meta, ok := s.metas[id]
	if !ok {
		return chatservice.Meta{}, chat.ErrNotFound
	}
	return meta, nil
}

func (s *memoryChats) Update(_ context.Context, id chatservice.ID, fn func(*chatservice.Meta)) (chatservice.Meta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	meta, ok := s.metas[id]
	if !ok {
		return chatservice.Meta{}, chat.ErrNotFound
	}
	fn(&meta)
	s.metas[id] = meta
	return meta, nil
}

func (s *memoryChats) Delete(_ context.Context, id chatservice.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.metas[id]; !ok {
		return chat.ErrNotFound
	}
	delete(s.metas, id)
	delete(s.events, id)
	s.order = slices.DeleteFunc(s.order, func(other chatservice.ID) bool { return other == id })
	return nil
}

func (s *memoryChats) ReadEvents(_ context.Context, id chatservice.ID) ([]chatservice.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.events[id]), nil
}

func (s *memoryChats) ReadEventsPage(context.Context, chatservice.ID, chatservice.EventPageQuery) (chatservice.EventPage, error) {
	return chatservice.EventPage{}, errors.New("not used by the run feature")
}

func (s *memoryChats) ReadEventsAfter(_ context.Context, id chatservice.ID, afterSeq int64) ([]chatservice.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []chatservice.Event
	for _, ev := range s.events[id] {
		if ev.Seq > afterSeq {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (s *memoryChats) AppendEvent(_ context.Context, id chatservice.ID, ev chatservice.Event) (chatservice.Event, error) {
	events := []chatservice.Event{ev}
	err := s.append(id, events)
	return events[0], err
}

func (s *memoryChats) AppendStreamEvents(_ context.Context, id chatservice.ID, events []chatservice.Event) error {
	return s.append(id, events)
}

func (s *memoryChats) TruncateEventsBefore(_ context.Context, id chatservice.ID, beforeT int64) ([]chatservice.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := slices.DeleteFunc(slices.Clone(s.events[id]), func(ev chatservice.Event) bool { return ev.T >= beforeT })
	s.events[id] = kept
	return slices.Clone(kept), nil
}

// append numbers and stores the events, all or none of them.
func (s *memoryChats) append(id chatservice.ID, events []chatservice.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.appendErr != nil {
		return s.appendErr
	}
	meta, ok := s.metas[id]
	if !ok {
		return chat.ErrNotFound
	}
	stored := make([]chatservice.Event, len(events))
	for i, ev := range events {
		ev.Seq = s.nextSeq + int64(i) + 1
		raw, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &stored[i]); err != nil {
			return err
		}
	}
	for i := range events {
		s.nextSeq++
		events[i].Seq = s.nextSeq
		if events[i].Type == "user" || events[i].Type == "complete" || events[i].Type == "error" {
			meta.LastMessageAt = max(events[i].T, time.Now().UnixMilli())
		}
	}
	s.metas[id] = meta
	s.events[id] = append(s.events[id], stored...)
	return nil
}

// runtimeChats adds a scripted conversation runtime to memoryChats. Each
// PrepareRun returns the next queued run, or a fresh run without history.
type runtimeChats struct {
	*memoryChats
	mu           sync.Mutex
	queue        []chatservice.PreparedRun
	preparations []chatservice.RunPreparation
	methods      []string
	acceptances  []chatservice.InputAcceptance
	outcomes     []chatservice.RunOutcome
	prepareErr   error
	recordErr    error
	acceptErr    error
	finishErr    error
}

func newRuntimeChats(queue ...chatservice.PreparedRun) *runtimeChats {
	return &runtimeChats{memoryChats: newMemoryChats(), queue: queue}
}

func (s *runtimeChats) PrepareRun(_ context.Context, prep chatservice.RunPreparation) (chatservice.PreparedRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.preparations = append(s.preparations, prep)
	if s.prepareErr != nil {
		return chatservice.PreparedRun{}, s.prepareErr
	}
	var prepared chatservice.PreparedRun
	if len(s.queue) > 0 {
		prepared, s.queue = s.queue[0], s.queue[1:]
	}
	prepared.RunReference = chatservice.RunReference{ChatID: prep.ChatID, BranchID: "branch", RunID: prep.RunID, Provider: prep.Provider, AccountID: prep.AccountID}
	return prepared, nil
}

func (s *runtimeChats) RecordRunInput(_ context.Context, _ chatservice.RunReference, method string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.methods = append(s.methods, method)
	return s.recordErr
}

func (s *runtimeChats) AcceptRunInput(_ context.Context, _ chatservice.RunReference, acceptance chatservice.InputAcceptance) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.acceptances = append(s.acceptances, acceptance)
	return s.acceptErr
}

func (s *runtimeChats) FinishRun(_ context.Context, _ chatservice.RunReference, outcome chatservice.RunOutcome) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outcomes = append(s.outcomes, outcome)
	return s.finishErr
}

// memoryProjects is an in-memory project repository. Like the file store, it
// gives each project an id and a workspace folder named after its slug.
type memoryProjects struct {
	mu            sync.Mutex
	workspaceRoot string
	next          int
	projects      map[projectservice.ID]projectservice.Meta
}

func newMemoryProjects(workspaceRoot string) *memoryProjects {
	return &memoryProjects{workspaceRoot: workspaceRoot, projects: map[projectservice.ID]projectservice.Meta{}}
}

func (r *memoryProjects) List(context.Context) ([]projectservice.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]projectservice.Meta, 0, len(r.projects))
	for _, meta := range r.projects {
		out = append(out, meta)
	}
	slices.SortFunc(out, func(a, b projectservice.Meta) int { return int(a.CreatedAt - b.CreatedAt) })
	return out, nil
}

func (r *memoryProjects) Create(_ context.Context, meta projectservice.Meta) (projectservice.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if meta.Slug == "" {
		meta.Slug = projectservice.Slugify(meta.Name)
	}
	r.next++
	meta.ID = projectservice.ID(fmt.Sprintf("a1b2c3%02x", r.next))
	meta.Cwd = filepath.Join(r.workspaceRoot, meta.Slug, "workspace")
	meta.CreatedAt = int64(r.next)
	r.projects[meta.ID] = meta
	return meta, nil
}

func (r *memoryProjects) Get(_ context.Context, id projectservice.ID) (projectservice.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	meta, ok := r.projects[id]
	if !ok {
		return projectservice.Meta{}, project.ErrNotFound
	}
	return meta, nil
}

func (r *memoryProjects) GetBySlug(_ context.Context, slug string) (projectservice.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, meta := range r.projects {
		if meta.Slug == slug {
			return meta, nil
		}
	}
	return projectservice.Meta{}, project.ErrNotFound
}

func (r *memoryProjects) Update(_ context.Context, id projectservice.ID, fn func(*projectservice.Meta)) (projectservice.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	meta, ok := r.projects[id]
	if !ok {
		return projectservice.Meta{}, project.ErrNotFound
	}
	fn(&meta)
	r.projects[id] = meta
	return meta, nil
}

func (r *memoryProjects) SetStatus(ctx context.Context, id projectservice.ID, status projectservice.Status, errMsg string) (projectservice.Meta, error) {
	return r.Update(ctx, id, func(m *projectservice.Meta) {
		m.Status = status
		m.ErrorMsg = errMsg
	})
}

func (r *memoryProjects) Delete(_ context.Context, id projectservice.ID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.projects, id)
	return nil
}

// awaitScheduleRun waits for a run's result.
func awaitScheduleRun(t *testing.T, handle service.RunHandle) service.RunResult {
	t.Helper()
	select {
	case result, ok := <-handle.Done:
		if !ok {
			t.Fatal("run result channel closed without a result")
		}
		return result
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for run result")
		return service.RunResult{}
	}
}

// awaitIdle waits for a run's result and then for the chat to be idle.
func awaitIdle(t *testing.T, handle service.RunHandle) service.RunResult {
	t.Helper()
	result := awaitScheduleRun(t, handle)
	for range handle.Done {
	}
	return result
}

// receiveEvent waits for the next event of a subscription.
func receiveEvent(t *testing.T, sub *service.Subscription) chatservice.Event {
	t.Helper()
	select {
	case ev := <-sub.Events():
		return ev
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
		return chatservice.Event{}
	}
}

// policyStore is an in-memory coreaccess.Repository: the policy the permission
// service loads at startup and mutates under its lock.
type policyStore struct {
	mu    sync.Mutex
	state coreaccess.State
}

func (s *policyStore) Load(context.Context) (coreaccess.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Clone(), nil
}

func (s *policyStore) Mutate(_ context.Context, change func(coreaccess.State) (coreaccess.State, []coreaccess.AuditEvent, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, events, err := change(s.state.Clone())
	if err != nil || len(events) == 0 {
		return err
	}
	if err := next.ValidateStructure(); err != nil {
		return err
	}
	s.state = next.Clone()
	return nil
}
