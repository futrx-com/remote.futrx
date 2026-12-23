// Package push holds the constants and sentinel errors of the push module.
// Every layer of the module imports it.
package push

import "time"

// Routes of the module's HTTP API.
const (
	ConfigRoute             = "/api/push/config"
	SubscriptionsRoute      = "/api/push/subscriptions"
	SubscriptionStatusRoute = "/api/push/subscriptions/status"
	TestRoute               = "/api/push/test"
	PresenceRoute           = "/api/push/presence"
)

// MaxRequestBytes is the largest request body the API reads.
const MaxRequestBytes = 1 << 15

// SubscriptionsDir is the folder in DATA_DIR that holds one subscriptions
// file per user.
const SubscriptionsDir = "push-subscriptions"

// VAPIDKeyFile holds the application server key pair, directly in DATA_DIR.
// It is a long-lived secret: rotating it invalidates every browser
// subscription on the box.
const VAPIDKeyFile = "webpush-vapid.json"

// MaxSubscriptionsPerUser bounds one user's stored devices. Browsers mint a new
// subscription whenever their old one is invalidated, so without a cap a single
// user's file would grow forever.
const MaxSubscriptionsPerUser = 20

// Limits on what a browser may submit as a subscription.
const (
	MaxEndpointLength  = 2048
	MaxUserAgentLength = 256
	// SubscriptionPublicKeyBytes is the length of an uncompressed P-256
	// public key, the p256dh every payload is encrypted to.
	SubscriptionPublicKeyBytes = 65
	// SubscriptionAuthSecretBytes is the length of the auth secret.
	SubscriptionAuthSecretBytes = 16
)

// Notification kinds label why a notification was raised. The service worker
// uses them to pick an icon and whether to demand attention.
const (
	// KindQuestion is the agent blocking on an AskUserQuestion tool call.
	KindQuestion = "question"
	// KindComplete is a finished interactive turn.
	KindComplete = "complete"
	// KindError is a failed run.
	KindError = "error"
	// KindApplication is an application-started turn finishing, successfully or not.
	KindApplication = "application"
	// KindScheduled identifies legacy scheduled-task events.
	KindScheduled = "scheduled"
	// KindTest is the "send me one now" button in settings.
	KindTest = "test"
)

// The notification the "send me one now" button delivers to the caller's own
// devices.
const (
	TestNotificationTitle = "Notifications are working"
	TestNotificationBody  = "You will be notified when an agent asks a question or finishes a turn."
	TestNotificationTag   = "push-test"
)

// AskUserQuestionTool is the agent tool that blocks a run on a human answer.
// The frontend renders it as an inline question card; the same event is what
// makes a push notification worth sending.
const AskUserQuestionTool = "AskUserQuestion"

// AudienceTimeout bounds the reads that resolve who to notify about a chat
// event. The delivery itself runs separately, within DeliveryTimeout.
const AudienceTimeout = 5 * time.Second

// DeliveryTimeout bounds one background fan-out. Push services are third
// parties on the public internet; a wedged one must not pin a goroutine
// forever.
const DeliveryTimeout = 30 * time.Second

// How long a push service may hold an undelivered message.
const (
	// DeliveryTTL is the default.
	DeliveryTTL = 12 * time.Hour
	// UrgentDeliveryTTL applies to urgent notifications. A question only
	// matters while the run is still parked on it; there is no point waking a
	// device about it hours later.
	UrgentDeliveryTTL = time.Hour
)

// PresenceTTL is how long one heartbeat keeps a claim alive. It has to outlast
// the client's heartbeat interval by enough to ride out a dropped request, and
// stay short enough that a browser that dies without saying goodbye starts
// notifying its owner again quickly.
const PresenceTTL = 55 * time.Second

// MaxPresenceClientsPerUser bounds one user's tracked clients and ordering
// tombstones. Once the cap is reached, the oldest report is retired first.
const MaxPresenceClientsPerUser = 20

// MaxPresenceClientIDLength caps a client id, so an opaque string cannot set
// the key size.
const MaxPresenceClientIDLength = 128

// ImplicitPresenceClient is the client a report without a client id is
// tracked as.
const ImplicitPresenceClient = "-"

// MaxResponseDetailBytes bounds how much of a push service's failure response
// is read and quoted in the error.
const MaxResponseDetailBytes = 512

// Lengths of the decoded VAPID key pair.
const (
	VAPIDPrivateKeyBytes = 32
	VAPIDPublicKeyBytes  = 65
)

// ExpoTransport identifies subscriptions for the installed mobile app.
const ExpoTransport = "expo"

// ExpoSendEndpoint is the fixed destination for native notifications.
const ExpoSendEndpoint = "https://exp.host/--/api/v2/push/send"
