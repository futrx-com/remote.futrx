package auth

// SessionRecord is one entry in an account's bounded sign-in history.
type SessionRecord struct {
	SID       string       `json:"sid"`
	Method    SignInMethod `json:"method"`
	IP        string       `json:"ip"`
	UserAgent string       `json:"userAgent"`
	IssuedAt  int64        `json:"issuedAt"`
}

// SessionHistory is the bounded (newest-first), bounded-size list of past
// sign-ins for one account. Only populated while HistoryEnabled is on.
type SessionHistory struct {
	Entries []SessionRecord `json:"entries"`
}

// SecurityAlert is set when a sign-in used a recovery code while
// RecoveryCodeAlertEnabled is on, and cleared on acknowledgement.
type SecurityAlert struct {
	Method       SignInMethod `json:"method"`
	IP           string       `json:"ip"`
	UserAgent    string       `json:"userAgent"`
	OccurredAt   int64        `json:"occurredAt"`
	Acknowledged bool         `json:"acknowledged"`
}

// SecurityPreferences holds the three independent, per-account toggles this
// plan introduces alongside 2FA. Each defaults to false (off). Single active
// session and history are meaningful with or without 2FA; the alert flag is
// only settable while 2FA is enabled, since it fires on recovery-code use.
type SecurityPreferences struct {
	SingleSessionEnabled     bool `json:"singleSessionEnabled"`
	HistoryEnabled           bool `json:"historyEnabled"`
	RecoveryCodeAlertEnabled bool `json:"recoveryCodeAlertEnabled"`
}

// SessionRegistryRecord is the per-account file SessionRegistryStore
// persists: preferences, the currently active session id (single-session
// enforcement), bounded history, and any pending alert.
type SessionRegistryRecord struct {
	// Unix nanoseconds. Older cookies without a precise timestamp predate the first password change.
	SessionsValidAfter int64               `json:"sessionsValidAfter,omitempty"`
	Preferences        SecurityPreferences `json:"preferences"`
	ActiveSessionID    string              `json:"activeSessionId,omitempty"`
	History            SessionHistory      `json:"history"`
	Alert              *SecurityAlert      `json:"alert,omitempty"`
}
