package service

// Notification is the payload delivered to the service worker. It is
// deliberately small: push services cap the encrypted body, and the page
// re-fetches real state once the user taps through.
type Notification struct {
	Kind   Kind   `json:"kind"`
	ChatID string `json:"chatId,omitempty"`
	Title  string `json:"title"`
	Body   string `json:"body,omitempty"`
	// Tag collapses notifications: a newer one replaces the tray entry of an
	// older one sharing its tag, so a busy chat cannot spam the shade.
	Tag string `json:"tag,omitempty"`
	// Urgent asks the device to deliver promptly rather than batch with the
	// next wakeup. Reserved for the agent actually waiting on an answer.
	Urgent bool `json:"-"`
}

// Kind labels why a notification was raised, such as push.KindQuestion. The
// service worker uses it to pick an icon and whether to demand attention.
type Kind string
