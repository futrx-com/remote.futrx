package push

import "errors"

var (
	// ErrDisabled reports that the deployment has no usable VAPID key, so
	// push notifications are switched off.
	ErrDisabled = errors.New("push notifications are not configured")
	// ErrInvalidIdentity reports a caller without an email to key their
	// devices by.
	ErrInvalidIdentity = errors.New("push subscriptions require an authenticated user")
	// ErrInvalidEndpoint reports a subscription endpoint that is not a public
	// https URL.
	ErrInvalidEndpoint = errors.New("push subscription endpoint must be a public https URL")
	// ErrInvalidKeys reports subscription keys that are not a P-256 public key
	// and a 16-byte authentication secret.
	ErrInvalidKeys = errors.New("push subscription keys are malformed")
	// ErrTooManySubscription reports that the user already holds
	// MaxSubscriptionsPerUser devices.
	ErrTooManySubscription = errors.New("too many push subscriptions for this user")
	// ErrGone is what a Sender returns when the push service has permanently
	// retired an endpoint. The service prunes those subscriptions.
	ErrGone = errors.New("push subscription is gone")
	// ErrPresenceRevisionRequired reports a presence report without the
	// revision that orders it against the client's other reports.
	ErrPresenceRevisionRequired = errors.New("presence revision is required")
	// ErrUnsafeEndpoint means a subscription attempted to direct the server
	// to a local, private, reserved, or otherwise non-public network address.
	ErrUnsafeEndpoint = errors.New("unsafe web push endpoint")
)
