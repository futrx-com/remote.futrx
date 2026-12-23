// Package service is the push module's business logic: per-user Web Push
// registrations, fanning notifications out to them, which chat each user has
// on screen right now, and chat alerts.
//
// Delivery is independent of why a notification was raised: Notify and
// NotifyAsync take any recipients and copy. Chat alerts sit on top of it and
// hold the chat policy: ChatEvent picks the stored chat events worth a
// notification, who receives it, and what it says, and keeps an unread chat
// from piling up notifications.
//
// The module's constants and errors are in the push package one folder up.
// Code outside the module imports this package as pushservice.
package service

import (
	"context"
	"log"
	"sync/atomic"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/push"
	"github.com/futrx-com/remote.futrx.com/internal/modules/push/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
)

// Service is the stable Push entry point. Registration policy, notification
// delivery, and chat alerts are delegated to separate collaborators because
// they have different lifecycles and reasons to change.
type Service struct {
	repo          Repository
	sender        Sender
	subscriptions subscriptionRegistry
	deliveries    notificationDispatcher
	// chatAlerts is empty until SetChatSources switches chat alerts on. It is
	// atomic because chat events may arrive on other goroutines while the
	// wiring is still starting up.
	chatAlerts atomic.Pointer[chatAlerts]
}

// Repository stores each user's registered devices, keyed by lowercased email.
// storage.Store implements it.
type Repository interface {
	List(ctx context.Context, email string) ([]push.Subscription, error)
	Save(ctx context.Context, email string, subscription push.Subscription) error
	Delete(ctx context.Context, email, endpoint string) error
	// DeleteAll removes every device of one account. Removing an account
	// with no devices is not an error.
	DeleteAll(ctx context.Context, email string) error
}

// Sender delivers one encrypted notification. The composition layer supplies
// the Web Push client from integration/webpush; tests supply a recorder.
type Sender interface {
	// PublicKey is the VAPID application server key browsers subscribe with.
	PublicKey() string
	// Send returns push.ErrGone when the push service has retired the
	// subscription.
	Send(ctx context.Context, subscription push.Subscription, payload []byte, urgent bool) error
}

// ChatSources is what chat alerts read: the chat an event belongs to, its
// project's name and members, the registered users, and who is watching.
// Chats and Members are required. Without Projects every title names Remote,
// without Users nobody is registered to notify, and without Presence nobody
// is skipped for watching.
type ChatSources struct {
	Chats    ChatReader
	Projects ProjectReader
	Members  MemberLister
	Users    UserLister
	Presence *Presence
}

// ChatReader reads a chat's metadata: its project and when it was last read.
// The chat repository implements it.
type ChatReader interface {
	Get(ctx context.Context, id chat.ID) (chat.Meta, error)
}

// ProjectReader reads a project's metadata for the project name a chat
// alert's title starts with. The project repository implements it.
type ProjectReader interface {
	Get(ctx context.Context, id project.ID) (project.Meta, error)
}

// MemberLister lists the emails with access to a project. The project service
// implements it; chat alerts call it as the system actor.
type MemberLister interface {
	ListAccess(ctx context.Context, id project.ID) ([]string, error)
}

// UserLister lists the registered users, the only people a chat alert
// reaches. The user service implements it.
type UserLister interface {
	List(ctx context.Context) ([]user.User, error)
}

// Status is what the settings page needs to offer notifications to the
// caller: whether push is configured, the key to subscribe with, and whether
// any of the caller's devices is already registered.
type Status struct {
	Enabled    bool
	PublicKey  string
	Subscribed bool
}

var _ Repository = (*storage.Store)(nil)

// Open returns a Service over the device subscriptions and the VAPID key
// pair in dataDir. The pair is created with generate the first time and
// handed to connect, which builds the Web Push sender. Open fails only when
// the store cannot be opened: a key or sender failure leaves notifications
// switched off, and is logged, rather than refusing to boot.
func Open(
	dataDir string,
	generate func() (private string, public string, err error),
	connect func(private, public string) (Sender, error),
) (*Service, error) {
	store, err := storage.New(dataDir)
	if err != nil {
		return nil, err
	}
	private, public, err := store.VAPIDKeys(generate)
	if err != nil {
		log.Printf("push: notifications disabled: %v", err)
		return New(store, nil), nil
	}
	sender, err := connect(private, public)
	if err != nil {
		log.Printf("push: notifications disabled: %v", err)
		return New(store, nil), nil
	}
	return New(store, sender), nil
}

// New builds a Service. A nil repo or sender leaves push disabled: every
// entry point degrades to a no-op or ErrDisabled instead of panicking.
func New(repo Repository, sender Sender) *Service {
	return &Service{
		repo:          repo,
		sender:        sender,
		subscriptions: newSubscriptionRegistry(repo),
		deliveries:    newNotificationDispatcher(repo, sender),
	}
}

// SetLiveDelivery also hands every notification to live, which reaches apps
// that have no Web Push, such as the desktop app. Call it before anything
// notifies.
func (s *Service) SetLiveDelivery(live func(email string, notification Notification) bool) {
	s.deliveries.live = live
}

// Enabled reports whether push is configured. It is false when the deployment
// could not build a VAPID key, and every entry point degrades to a no-op.
func (s *Service) Enabled() bool {
	return s != nil && s.repo != nil && s.sender != nil
}

// Status reports whether push is configured and, if it is, the
// applicationServerKey the browser needs to subscribe and whether the caller
// has any device registered, so the UI can show whether this account is
// reachable at all.
func (s *Service) Status(ctx context.Context, caller coreaccess.Caller) (Status, error) {
	if !s.Enabled() {
		return Status{}, nil
	}
	subscribed, err := s.subscriptions.has(ctx, caller.Email)
	if err != nil {
		return Status{}, err
	}
	return Status{Enabled: true, PublicKey: s.sender.PublicKey(), Subscribed: subscribed}, nil
}

// Subscribe registers (or refreshes) one of the caller's devices.
func (s *Service) Subscribe(ctx context.Context, caller coreaccess.Caller, subscription push.Subscription) error {
	if !s.Enabled() {
		return push.ErrDisabled
	}
	return s.subscriptions.subscribe(ctx, caller.Email, subscription)
}

// Unsubscribe drops one of the caller's devices. Removing an endpoint that was
// never stored is not an error: the browser may be retrying a cleanup.
func (s *Service) Unsubscribe(ctx context.Context, caller coreaccess.Caller, endpoint string) error {
	if !s.Enabled() {
		return push.ErrDisabled
	}
	return s.subscriptions.unsubscribe(ctx, caller.Email, endpoint)
}

// OwnsSubscription reports whether this exact browser endpoint belongs to the
// caller. Browser push subscriptions are origin-wide, so merely finding one
// locally is not proof that it belongs to the current user.
func (s *Service) OwnsSubscription(ctx context.Context, caller coreaccess.Caller, endpoint string) (bool, error) {
	if s == nil || s.repo == nil {
		return false, nil
	}
	return s.subscriptions.owns(ctx, caller.Email, endpoint)
}

// UnsubscribeAll removes every device registration of one account, so a
// removed user is never notified again. It works whenever a store is wired,
// even with push disabled, and is idempotent so account-removal cleanup can be
// retried safely.
func (s *Service) UnsubscribeAll(ctx context.Context, email string) error {
	if s == nil || s.repo == nil {
		return nil
	}
	return s.subscriptions.unsubscribeAll(ctx, email)
}

// SendTest delivers one notification to the caller's own devices, which is
// the only way to tell a broken subscription from a quiet agent.
func (s *Service) SendTest(ctx context.Context, caller coreaccess.Caller) error {
	if !s.Enabled() {
		return push.ErrDisabled
	}
	s.Notify(ctx, []string{caller.Email}, Notification{
		Kind:  push.KindTest,
		Title: push.TestNotificationTitle,
		Body:  push.TestNotificationBody,
		Tag:   push.TestNotificationTag,
	})
	return nil
}

// SendDeviceTest only contacts the requested device if it belongs to the caller.
func (s *Service) SendDeviceTest(ctx context.Context, caller coreaccess.Caller, endpoint string) error {
	if !s.Enabled() {
		return push.ErrDisabled
	}
	devices, err := s.repo.List(ctx, caller.Email)
	if err != nil {
		return err
	}
	for _, device := range devices {
		if device.Endpoint == endpoint {
			return s.deliveries.testDevice(ctx, caller.Email, device)
		}
	}
	return push.ErrInvalidEndpoint
}

// Notify delivers to every device of every recipient, pruning subscriptions
// the push service reports as retired, and returns how many devices accepted
// it. It blocks; use NotifyAsync from latency-sensitive paths.
func (s *Service) Notify(ctx context.Context, recipients []string, notification Notification) int {
	if !s.Enabled() || len(recipients) == 0 {
		return 0
	}
	return s.deliveries.notify(ctx, recipients, notification)
}

// NotifyAsync runs Notify on its own goroutine with an independent deadline.
// Chat events are appended on the streaming hot path, and a slow push service
// must never hold that up. done, when set, receives the delivered count.
func (s *Service) NotifyAsync(recipients []string, notification Notification, done func(delivered int)) {
	if !s.Enabled() || len(recipients) == 0 {
		if done != nil {
			done(0)
		}
		return
	}
	s.deliveries.notifyAsync(recipients, notification, done)
}

// SetChatSources switches chat alerts on, reading from sources. The wiring
// calls it once, before chat events flow. It is a setter rather than an
// argument to New because of a cycle: the chat repository that calls
// ChatEvent is built first, and the project and user services that supply
// Members and Users are built on top of it.
func (s *Service) SetChatSources(sources ChatSources) {
	s.chatAlerts.Store(newChatAlerts(sources))
}

// ChatEvent raises the notification a stored chat event deserves, if any:
// an agent asking a question (urgent), or a run finishing or failing. It
// reads who to notify within push.AudienceTimeout and delivers in the
// background, so the chat event path never waits on a push service. A claim
// on the chat's unread slot is released when no device accepts the
// notification. It does nothing while push is disabled or before
// SetChatSources.
func (s *Service) ChatEvent(chatID chat.ID, event chat.Event) {
	if !s.Enabled() {
		return
	}
	alerts := s.chatAlerts.Load()
	if alerts == nil {
		return
	}
	alert, ok := alerts.alertFor(chatID, event)
	if !ok {
		return
	}
	s.NotifyAsync(alert.recipients, alert.notification, func(delivered int) {
		if delivered == 0 {
			alerts.releaseUnreadSlot(chatID, alert.claim)
		}
	})
}

// ChatDeleted drops everything chat alerts hold for a chat that no longer
// exists.
func (s *Service) ChatDeleted(chatID chat.ID) {
	if s == nil {
		return
	}
	if alerts := s.chatAlerts.Load(); alerts != nil {
		alerts.forget(chatID)
	}
}

// Wait blocks until background deliveries finish. Used by tests.
func (s *Service) Wait() {
	if s == nil {
		return
	}
	s.deliveries.wait()
}
