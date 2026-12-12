package service

import (
	"context"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
)

// subscriptionRegistry owns device-registration validation and capacity
// policy. Persistence remains behind Repository.
type subscriptionRegistry struct {
	repo Repository
	now  func() time.Time
}

// newSubscriptionRegistry returns a registry over repo that stamps new
// subscriptions with the wall clock.
func newSubscriptionRegistry(repo Repository) subscriptionRegistry {
	return subscriptionRegistry{repo: repo, now: time.Now}
}

// subscribe validates subscription and stores it for email, refusing a new
// device once the user holds MaxSubscriptionsPerUser.
func (r subscriptionRegistry) subscribe(
	ctx context.Context,
	email string,
	subscription push.Subscription,
) error {
	email = push.NormalizeEmail(email)
	if email == "" {
		return push.ErrInvalidIdentity
	}
	if err := subscription.Validate(); err != nil {
		return err
	}

	existing, err := r.repo.List(ctx, email)
	if err != nil {
		return err
	}
	// Re-subscribing the same endpoint is a refresh, not a new device, so it
	// never counts against the cap.
	known := false
	for _, candidate := range existing {
		if candidate.Endpoint == subscription.Endpoint {
			known = true
			subscription.CreatedAt = candidate.CreatedAt
			break
		}
	}
	if !known && len(existing) >= push.MaxSubscriptionsPerUser {
		return push.ErrTooManySubscription
	}
	if subscription.CreatedAt == 0 {
		subscription.CreatedAt = r.now().UnixMilli()
	}
	return r.repo.Save(ctx, email, subscription)
}

// unsubscribe removes one of email's devices by endpoint.
func (r subscriptionRegistry) unsubscribe(ctx context.Context, email, endpoint string) error {
	email = push.NormalizeEmail(email)
	if email == "" {
		return push.ErrInvalidIdentity
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return push.ErrInvalidEndpoint
	}
	return r.repo.Delete(ctx, email, endpoint)
}

// unsubscribeAll removes every device of email.
func (r subscriptionRegistry) unsubscribeAll(ctx context.Context, email string) error {
	email = push.NormalizeEmail(email)
	if email == "" {
		return push.ErrInvalidIdentity
	}
	return r.repo.DeleteAll(ctx, email)
}

// has reports whether email has any device registered.
func (r subscriptionRegistry) has(ctx context.Context, email string) (bool, error) {
	subscriptions, err := r.repo.List(ctx, push.NormalizeEmail(email))
	if err != nil {
		return false, err
	}
	return len(subscriptions) > 0, nil
}

// owns reports whether endpoint is one of email's devices.
func (r subscriptionRegistry) owns(ctx context.Context, email, endpoint string) (bool, error) {
	email = push.NormalizeEmail(email)
	if email == "" {
		return false, push.ErrInvalidIdentity
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return false, push.ErrInvalidEndpoint
	}
	subscriptions, err := r.repo.List(ctx, email)
	if err != nil {
		return false, err
	}
	for _, subscription := range subscriptions {
		if subscription.Endpoint == endpoint {
			return true, nil
		}
	}
	return false, nil
}
