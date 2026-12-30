// Package run holds the constants and sentinel errors of the run module,
// which runs agent turns. Every layer of the module imports it.
package run

import "time"

// Live event streaming. A subscriber's channel holds its replay plus
// SubscriptionLiveBuffer live events; a subscriber that falls further behind
// is dropped and its channel closed. While a run is active, consecutive
// assistant text and reasoning chunks share one durable write: the first
// chunk is written at once, and the chunks that follow within
// StreamBatchInterval are written together, at most StreamBatchSize at a
// time.
const (
	SubscriptionLiveBuffer = 4096
	StreamBatchInterval    = 16 * time.Millisecond
	StreamBatchSize        = 32
)

// The private notification trailer an agent may end its answer with. The
// text between the markers becomes the completion's notification summary,
// at most MaxNotificationSummaryBytes long, and never reaches the chat.
const (
	NotificationSummaryOpen     = "<notification_summary>"
	NotificationSummaryClose    = "</notification_summary>"
	MaxNotificationSummaryBytes = 240
)

// DirectContextDelivery is the delivery method recorded for a handoff whose
// giver's native context reached the receiver unchanged.
const DirectContextDelivery = "native_context_direct"

// OmittedToolOutputJSON replaces a tool result in history that is reduced to
// fit the receiver. It is a JSON string, written as raw JSON.
const OmittedToolOutputJSON = `"tool output omitted"`

// Setup repair. The repairer looks for projects whose setup failed every
// SetupRepairInterval and gives one agent repair at most SetupRepairTimeout.
const (
	SetupRepairInterval = 15 * time.Second
	SetupRepairTimeout  = 30 * time.Minute
)

// PromptCanceledSubtype marks the transient system event a run sends when it
// is stopped before its prompt reached the chat. The event's text is the
// prompt, so the client can put it back in the composer.
const PromptCanceledSubtype = "prompt_canceled"

// InteractionResponseQueueCapacity bounds the browser's answers waiting for
// the active provider turn to consume them.
const InteractionResponseQueueCapacity = 64

// CompactedExportsKept is how many chats' latest giver compactions the run
// service keeps, so a send retried after its receiver failed reuses the
// compaction instead of making, and paying for, another.
const CompactedExportsKept = 32

// InlineMediaMinBytes is the shortest base64 data a handoff replaces with a
// note of its type and size; shorter data is left as it is.
const InlineMediaMinBytes = 1024

// HandoffMediaPrefix starts the name of each file a handoff saves for media
// it takes out of history.
const HandoffMediaPrefix = "handoff-"

// Project CLI access is scoped to one chat per managed secret.
const (
	CLIProviderNotice    = "Using one personal subscription for multiple people can violate the provider’s terms, even through an app. Check with the provider before sharing access or automating requests."
	CLIGrantRoute        = "/api/cli/access"
	CLICatalogRoute      = "/api/cli/catalog"
	CLICompletionRoute   = "/api/cli/complete"
	CLISecretPrefix      = "REMOTE_CLI_TOKEN_"
	CLICompletionTimeout = 5 * time.Minute
)
