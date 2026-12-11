package tests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
)

// Callers the auth middleware would have recorded.
var (
	admin  = coreaccess.Caller{Email: "admin@test.com", IsAdmin: true}
	member = coreaccess.Caller{Email: "user@test.com"}
)

// errListFailed is what a failing fake lister returns.
var errListFailed = errors.New("disk unavailable")

// fakeChats is an in-memory chat service.
type fakeChats struct {
	chats []chatservice.Meta
	err   error
	calls int
	mu    sync.Mutex
}

func (f *fakeChats) List(context.Context) ([]chatservice.Meta, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return append([]chatservice.Meta(nil), f.chats...), nil
}

func (f *fakeChats) listed() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// fakeProjects is an in-memory project service with a membership table.
// A membership check consults failing first, then members. When gate is set,
// every check signals entered and then waits for gate to be closed.
type fakeProjects struct {
	mu       sync.Mutex
	projects []projectservice.Meta
	listErr  error
	members  map[string]bool
	failing  map[projectservice.ID]bool
	checks   []accessCheck
	gate     chan struct{}
	entered  chan struct{}
	listings int
}

// accessCheck is one HasAccess call as the fake saw it.
type accessCheck struct {
	id          projectservice.ID
	email       string
	hasDeadline bool
	ctxErr      error
}

func newFakeProjects(projects ...projectservice.Meta) *fakeProjects {
	return &fakeProjects{projects: projects, members: map[string]bool{}, failing: map[projectservice.ID]bool{}}
}

func (f *fakeProjects) List(context.Context) ([]projectservice.Meta, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listings++
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]projectservice.Meta(nil), f.projects...), nil
}

func (f *fakeProjects) HasAccess(ctx context.Context, id projectservice.ID, email string) (bool, error) {
	f.mu.Lock()
	gate, entered := f.gate, f.entered
	f.mu.Unlock()
	if gate != nil {
		entered <- struct{}{}
		<-gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	_, hasDeadline := ctx.Deadline()
	f.checks = append(f.checks, accessCheck{id: id, email: email, hasDeadline: hasDeadline, ctxErr: ctx.Err()})
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if f.failing[id] {
		return false, errors.New("membership store unavailable")
	}
	return f.members[string(id)+":"+email], nil
}

// grant makes email a member of id; revoke removes them.
func (f *fakeProjects) grant(id, email string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.members[id+":"+email] = true
}

func (f *fakeProjects) revoke(id, email string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.members, id+":"+email)
}

// fail makes every membership check of id fail.
func (f *fakeProjects) fail(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failing[projectservice.ID(id)] = true
}

// holdChecks makes membership checks wait until release is called. Each
// check sends on entered once it starts waiting.
func (f *fakeProjects) holdChecks() (entered <-chan struct{}, release func()) {
	gate, signal := make(chan struct{}), make(chan struct{}, 1)
	f.mu.Lock()
	f.gate, f.entered = gate, signal
	f.mu.Unlock()
	var once sync.Once
	return signal, func() { once.Do(func() { close(gate) }) }
}

func (f *fakeProjects) accessChecks() []accessCheck {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]accessCheck(nil), f.checks...)
}

func (f *fakeProjects) listed() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listings
}

func project(id string) projectservice.Meta {
	return projectservice.Meta{ID: projectservice.ID(id), Name: "Project " + id}
}

func chat(id, projectID string) chatservice.Meta {
	return chatservice.Meta{ID: chatservice.ID(id), Title: "Chat " + id, ProjectID: chatservice.ProjectID(projectID)}
}

// workspace is a Service over fakes, with the hub its writers publish to.
type workspace struct {
	hub      *service.Hub
	chats    *fakeChats
	projects *fakeProjects
	service  *service.Service
}

func newWorkspace(chats []chatservice.Meta, projects ...projectservice.Meta) *workspace {
	w := &workspace{
		hub:      service.NewHub(),
		chats:    &fakeChats{chats: chats},
		projects: newFakeProjects(projects...),
	}
	w.service = service.New(w.hub, w.chats, w.projects)
	return w
}

// open opens caller's feed and closes it when the test ends.
func (w *workspace) open(t *testing.T, caller coreaccess.Caller) *service.Feed {
	t.Helper()
	feed, err := w.service.Open(context.Background(), caller)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(feed.Close)
	return feed
}

// receive waits for the next event on events, failing the test if none
// arrives or the channel is closed.
func receive(t *testing.T, events <-chan service.Event) service.Event {
	t.Helper()
	select {
	case ev, ok := <-events:
		if !ok {
			t.Fatal("events channel closed, want an event")
		}
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("no event within 2s")
	}
	return service.Event{}
}

// deliver publishes ev, receives it on feed, and returns what the caller may
// see of it.
func (w *workspace) deliver(t *testing.T, feed *service.Feed, ev service.Event) (service.Event, bool) {
	t.Helper()
	w.hub.Publish(ev)
	return feed.Visible(receive(t, feed.Events()))
}

// assertClosed fails the test unless events is closed once its buffered
// events are drained.
func assertClosed(t *testing.T, events <-chan service.Event) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("events channel still open after 2s")
		}
	}
}
