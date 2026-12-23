// Package workspacehub holds the constants of the workspacehub module.
// Every layer of the module imports it.
package workspacehub

import "time"

// Route is the WebSocket that streams the workspace to the browser.
const Route = "/ws/workspace"

// NotificationsQuery is the query parameter an app without Web Push sets to
// "1" on Route to receive its user's alerts on the socket.
const NotificationsQuery = "notifications"

// Message types the socket sends. Each event and the snapshot carry one in
// their "type" field.
const (
	// EventChatUpsert carries a created or changed chat in "chat".
	EventChatUpsert = "chat.upsert"
	// EventChatDelete carries the id of a deleted chat in "id".
	EventChatDelete = "chat.delete"
	// EventProjectUpsert carries a created or changed project in "project".
	EventProjectUpsert = "project.upsert"
	// EventProjectDelete carries the id of a deleted project, or of one the
	// caller can no longer reach, in "id".
	EventProjectDelete = "project.delete"
	// EventNotification carries an alert for one person in "notification".
	// Only sockets that asked for alerts are sent it.
	EventNotification = "notification"
	// MessageSnapshot is the first message on a socket: every chat and
	// project the caller may see.
	MessageSnapshot = "workspace.snapshot"
	// MessageError reports, in "message", why the snapshot could not be
	// read. The socket closes after it.
	MessageError = "error"
)

// SubscriptionBuffer is how many events may wait for one subscriber. A
// subscriber that falls this far behind is dropped and its channel closed,
// so a stalled browser can never hold up a publisher.
const SubscriptionBuffer = 256

// AccessCheckTimeout bounds one membership check made for a live
// project.upsert. It runs on its own context, because a long-lived socket's
// request context may already be done.
const AccessCheckTimeout = 5 * time.Second

// Socket timings and limits.
const (
	// MaxMessageBytes is the largest message read from the browser, which
	// sends nothing the server uses.
	MaxMessageBytes = 1 << 16
	// PingInterval is how often the server pings an idle socket.
	PingInterval = 25 * time.Second
	// WriteTimeout bounds each write and ping.
	WriteTimeout = 15 * time.Second
	// PingPayload is the body of each ping.
	PingPayload = "ping"
)
