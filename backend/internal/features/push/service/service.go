// Package service is the push feature's business logic: per-user Web Push
// registrations, fanning notifications out to them, and which chat each user
// has on screen right now. It knows nothing about why a notification was
// raised: callers decide the audience and the copy.
//
// The feature's constants and errors are in the push package one folder up.
// Code outside the feature imports this package as pushservice.
package service

import (
	"context"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/push"
)

// Service is the stable Push entry point. Registration policy and notification
// delivery are delegated to separate collaborators because they have different
// lifecycles and reasons to change.
type Service struct {
	repo          Repository
	sender        Sender
	subscriptions subscriptionRegistry
	deliveries    notificationDispatcher
}

// Repository stores each user's registered devices, keyed by lowercased email.
// storage.Store implements it.
type Repository interface {
	List(ctx context.Context, email string) ([]Subscription, error)
	Save(ctx context.Context, email string, subscription Subscription) error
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
	Send(ctx context.Context, subscription Subscription, payload []byte, urgent bool) error
}

// Status is what the settings page needs to offer notifications to the
// caller: whether push is configured, the key to subscribe with, and whether
// any of the caller's devices is already registered.
type Status struct {
	Enabled    bool
	PublicKey  string
	Subscribed bool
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
func (s *Service) Subscribe(ctx context.Context, caller coreaccess.Caller, subscription Subscription) error {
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

// Wait blocks until background deliveries finish. Used by tests.
func (s *Service) Wait() {
	if s == nil {
		return
	}
	s.deliveries.wait()
}
