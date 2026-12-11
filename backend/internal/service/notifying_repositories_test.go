package service

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	servicepush "github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	workspacehubservice "github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	serviceuser "github.com/futrx-com/remote.futrx.com/internal/service/user"
)

// The chat alert policy itself is tested in features/push/tests. These tests
// cover the wiring: which notifyingChatRepository paths hand events to push.

// chatRepoStub is the minimum of servicechat.Repository the append path
// touches: store one chat's metadata, and echo appended events back.
type chatRepoStub struct {
	mu   sync.Mutex
	meta servicechat.Meta
	seq  int64
}

func (r *chatRepoStub) List(context.Context) ([]servicechat.Meta, error) {
	return []servicechat.Meta{r.meta}, nil
}

func (r *chatRepoStub) Create(_ context.Context, meta servicechat.Meta) (servicechat.Meta, error) {
	return meta, nil
}

func (r *chatRepoStub) Get(context.Context, servicechat.ID) (servicechat.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.meta, nil
}

func (r *chatRepoStub) Update(
	_ context.Context,
	_ servicechat.ID,
	fn func(*servicechat.Meta),
) (servicechat.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn(&r.meta)
	return r.meta, nil
}

func (r *chatRepoStub) Delete(context.Context, servicechat.ID) error { return nil }

func (r *chatRepoStub) ReadEvents(context.Context, servicechat.ID) ([]servicechat.Event, error) {
	return nil, nil
}

func (r *chatRepoStub) ReadEventsPage(
	context.Context,
	servicechat.ID,
	servicechat.EventPageQuery,
) (servicechat.EventPage, error) {
	return servicechat.EventPage{}, nil
}

func (r *chatRepoStub) ReadEventsAfter(
	context.Context,
	servicechat.ID,
	int64,
) ([]servicechat.Event, error) {
	return nil, nil
}

func (r *chatRepoStub) AppendEvent(
	_ context.Context,
	_ servicechat.ID,
	ev servicechat.Event,
) (servicechat.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	ev.Seq = r.seq
	return ev, nil
}

func (r *chatRepoStub) AppendStreamEvents(ctx context.Context, id servicechat.ID, events []servicechat.Event) error {
	for i, ev := range events {
		events[i], _ = r.AppendEvent(ctx, id, ev)
	}
	return nil
}

func (r *chatRepoStub) TruncateEventsBefore(
	context.Context,
	servicechat.ID,
	int64,
) ([]servicechat.Event, error) {
	return nil, nil
}

type capturingSender struct {
	mu       sync.Mutex
	payloads []servicepush.Notification
}

func (s *capturingSender) PublicKey() string { return "BTestKey" }

func (s *capturingSender) Send(
	_ context.Context,
	_ servicepush.Subscription,
	payload []byte,
	_ bool,
) error {
	var notification servicepush.Notification
	if err := json.Unmarshal(payload, &notification); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.payloads = append(s.payloads, notification)
	return nil
}

func (s *capturingSender) captured() []servicepush.Notification {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]servicepush.Notification(nil), s.payloads...)
}

type pushRepoStub struct {
	mu   sync.Mutex
	rows map[string][]servicepush.Subscription
}

func (r *pushRepoStub) List(_ context.Context, email string) ([]servicepush.Subscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]servicepush.Subscription(nil), r.rows[email]...), nil
}

func (r *pushRepoStub) Save(_ context.Context, email string, sub servicepush.Subscription) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for index, existing := range r.rows[email] {
		if existing.Endpoint == sub.Endpoint {
			r.rows[email][index] = sub
			return nil
		}
	}
	r.rows[email] = append(r.rows[email], sub)
	return nil
}

func (r *pushRepoStub) Delete(_ context.Context, email, endpoint string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := r.rows[email][:0]
	for _, sub := range r.rows[email] {
		if sub.Endpoint != endpoint {
			kept = append(kept, sub)
		}
	}
	r.rows[email] = kept
	return nil
}

func (r *pushRepoStub) DeleteAll(_ context.Context, email string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.rows, email)
	return nil
}

// newPushWithDevice builds an enabled push service with one registered
// device for email, and the sender that records what reaches it.
func newPushWithDevice(t *testing.T, email string) (*servicepush.Service, *capturingSender) {
	t.Helper()

	sender := &capturingSender{}
	pushService := servicepush.New(&pushRepoStub{rows: map[string][]servicepush.Subscription{}}, sender)
	subscription := servicepush.Subscription{
		Endpoint:  "https://push.example.com/device-1",
		P256dh:    "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU",
		Auth:      "AAAAAAAAAAAAAAAAAAAAAA",
		CreatedAt: 1,
	}
	if err := pushService.Subscribe(context.Background(), coreaccess.Caller{Email: email}, subscription); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return pushService, sender
}

// newNotifyingChat assembles the same wrapper services.New builds, so the test
// exercises the real append -> notify path rather than push alone.
func newNotifyingChat(t *testing.T, meta servicechat.Meta) (
	notifyingChatRepository,
	*capturingSender,
) {
	t.Helper()

	pushService, sender := newPushWithDevice(t, "owner@example.com")
	chats := &chatRepoStub{meta: meta}
	pushService.SetChatSources(servicepush.ChatSources{
		Chats:    chats,
		Users:    registeredUsers{{Email: "owner@example.com", Role: serviceuser.RoleAdmin}},
		Presence: servicepush.NewPresence(time.Now),
	})

	return notifyingChatRepository{
		Repository: chats,
		workspace:  workspacehubservice.NewHub(),
		push:       pushService,
	}, sender
}

func TestAppendingATerminalEventRaisesANotification(t *testing.T) {
	repo, sender := newNotifyingChat(t, servicechat.Meta{
		ID:    "beefcafe",
		Title: "Fix the flaky upload test",
	})

	_, err := repo.AppendEvent(context.Background(), "beefcafe", servicechat.Event{
		T:    1,
		Type: "complete",
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	repo.push.Wait()

	sent := sender.captured()
	if len(sent) != 1 {
		t.Fatalf("captured %d notifications, want 1", len(sent))
	}
	if sent[0].Title != "Remote - Agent finished" || sent[0].Body != "Open the chat to see the result." {
		t.Fatalf("notification = %+v", sent[0])
	}
	if sent[0].ChatID != "beefcafe" {
		t.Fatalf("chat id = %q", sent[0].ChatID)
	}
}

func TestAppendingCopiedHistoryDoesNotRaiseNotifications(t *testing.T) {
	repo, sender := newNotifyingChat(t, servicechat.Meta{ID: "beefcafe", Title: "Forked chat"})
	ctx := context.Background()

	for _, event := range []servicechat.Event{
		{Type: "tool_use_start", Name: "AskUserQuestion"},
		{Type: "complete"},
		{Type: "error", Message: "historical failure"},
	} {
		if _, err := repo.AppendCopiedEvent(ctx, "beefcafe", event); err != nil {
			t.Fatal(err)
		}
	}
	repo.push.Wait()

	if sent := sender.captured(); len(sent) != 0 {
		t.Fatalf("historical replay sent notifications: %+v", sent)
	}
}

func TestDeletingAChatForgetsItsNotificationState(t *testing.T) {
	repo, sender := newNotifyingChat(t, servicechat.Meta{ID: "beefcafe", Title: "Plan"})
	ctx := context.Background()

	_, _ = repo.AppendEvent(ctx, "beefcafe", servicechat.Event{Type: "tool_use_start", Name: "AskUserQuestion"})
	repo.push.Wait()
	if err := repo.Delete(ctx, "beefcafe"); err != nil {
		t.Fatal(err)
	}

	// Had push kept the chat's state, the parked question would swallow this
	// completion, and the unread question would keep the chat quiet.
	_, _ = repo.AppendEvent(ctx, "beefcafe", servicechat.Event{Type: "complete"})
	repo.push.Wait()
	if sent := sender.captured(); len(sent) != 2 || sent[1].Kind != push.KindComplete {
		t.Fatalf("captured %+v, want the question and then the completion", sent)
	}
}
