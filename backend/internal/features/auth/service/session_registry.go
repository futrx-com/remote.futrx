package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// SessionRegistry owns SecurityPreferences (the three independent
// single-session/history/alert toggles), the currently active session id
// per account, bounded sign-in history, and any pending recovery-code
// alert. Mutex + in-memory cache per the LocalAdminAuthenticator shape: an
// account's record - including a confirmed "nothing enabled" (nil) result -
// is cached lazily on first access, so accounts that never touch any of the
// three flags pay at most one file read per process lifetime, not one per
// request.
type SessionRegistry struct {
	store        SessionRegistryStore
	historyLimit int

	// account serializes each account's read-modify-write of its record so
	// concurrent sign-ins cannot clobber each other's history or active
	// session id; mu only guards the cache map itself.
	account keyedMutex

	mu    sync.RWMutex
	cache map[string]*SessionRegistryRecord
}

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
	Preferences     SecurityPreferences `json:"preferences"`
	ActiveSessionID string              `json:"activeSessionId,omitempty"`
	History         SessionHistory      `json:"history"`
	Alert           *SecurityAlert      `json:"alert,omitempty"`
}

// SecuritySummary is the aggregate view the Security settings tab (and its
// GET /api/me/security endpoint) renders: 2FA status, the three independent
// SecurityPreferences flags, sign-in history, and any pending alert.
type SecuritySummary struct {
	TwoFactorEnabled         bool            `json:"twoFactorEnabled"`
	RecoveryCodesRemaining   int             `json:"recoveryCodesRemaining"`
	SingleSessionEnabled     bool            `json:"singleSessionEnabled"`
	HistoryEnabled           bool            `json:"historyEnabled"`
	RecoveryCodeAlertEnabled bool            `json:"recoveryCodeAlertEnabled"`
	Sessions                 []SessionRecord `json:"sessions"`
	SecurityAlert            *SecurityAlert  `json:"securityAlert,omitempty"`
}

// SessionRegistryStore persists one SessionRegistryRecord per account, keyed
// by email. Get returns (nil, nil) when the account has never touched any of
// the three SecurityPreferences flags - that absence is the correct
// "nothing enabled" state, not an error.
type SessionRegistryStore interface {
	Get(ctx context.Context, email string) (*SessionRegistryRecord, error)
	Save(ctx context.Context, email string, record SessionRegistryRecord) error
	Delete(ctx context.Context, email string) error
}

// SecurityPreferencesUpdate is a partial account-security preference change.
// Nil fields retain their current value.
type SecurityPreferencesUpdate struct {
	SingleSessionEnabled     *bool `json:"singleSessionEnabled"`
	HistoryEnabled           *bool `json:"historyEnabled"`
	RecoveryCodeAlertEnabled *bool `json:"recoveryCodeAlertEnabled"`
}

// SecurityPreferencesUpdateResult carries the refreshed view and any session
// cookie reissued while applying the change.
type SecurityPreferencesUpdateResult struct {
	Summary            SecuritySummary
	SessionCookieValue string
}

// NewSessionRegistry returns a SessionRegistry over store that keeps at most
// historyLimit sign-in history entries per account.
func NewSessionRegistry(store SessionRegistryStore, historyLimit int) *SessionRegistry {
	return &SessionRegistry{
		store:        store,
		historyLimit: historyLimit,
		cache:        map[string]*SessionRegistryRecord{},
	}
}

// newSessionID returns a random 128-bit session id, hex encoded.
func newSessionID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate session id: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// Load returns email's registry record (nil if none), reading the store once
// and caching the result. It does not take the per-account lock.
func (r *SessionRegistry) Load(ctx context.Context, email string) (*SessionRegistryRecord, error) {
	email = NormalizeEmail(email)
	r.mu.RLock()
	if record, ok := r.cache[email]; ok {
		r.mu.RUnlock()
		return record, nil
	}
	r.mu.RUnlock()

	record, err := r.store.Get(ctx, email)
	if err != nil {
		return nil, err
	}
	r.SetCache(email, record)
	return record, nil
}

// SetCache replaces the cached registry record for email.
func (r *SessionRegistry) SetCache(email string, record *SessionRegistryRecord) {
	r.mu.Lock()
	r.cache[NormalizeEmail(email)] = record
	r.mu.Unlock()
}

// Preferences returns email's current SecurityPreferences, defaulting to
// all-off for an account that has never saved any.
func (r *SessionRegistry) Preferences(ctx context.Context, email string) (SecurityPreferences, error) {
	record, err := r.Load(ctx, email)
	if err != nil {
		return SecurityPreferences{}, err
	}
	if record == nil {
		return SecurityPreferences{}, nil
	}
	return record.Preferences, nil
}

// SetPreferences overwrites email's SecurityPreferences. Callers do their
// own read-modify-write for partial updates.
func (r *SessionRegistry) SetPreferences(ctx context.Context, email string, prefs SecurityPreferences) error {
	email = NormalizeEmail(email)
	defer r.account.lock(email)()
	record, err := r.Load(ctx, email)
	if err != nil {
		return err
	}
	updated := SessionRegistryRecord{}
	if record != nil {
		updated = *record
	}
	updated.Preferences = prefs
	if err := r.store.Save(ctx, email, updated); err != nil {
		return err
	}
	r.SetCache(email, &updated)
	return nil
}

// IssueForAccount records a new sign-in for email under method, applying
// whichever of the three independent SecurityPreferences flags are on:
// SingleSessionEnabled marks the new session id active and supersedes the
// previous one; HistoryEnabled appends a bounded (configured-limit,
// newest-first)
// history record; RecoveryCodeAlertEnabled sets an unacknowledged alert
// when method used a recovery code. It always returns a freshly generated
// session id, even when every flag is off, so callers can uniformly embed
// it in the signed session (harmless when nothing consults it).
func (r *SessionRegistry) IssueForAccount(ctx context.Context, email string, method SignInMethod, ip, userAgent string) (string, error) {
	email = NormalizeEmail(email)
	sid, err := newSessionID()
	if err != nil {
		return "", err
	}

	defer r.account.lock(email)()
	record, err := r.Load(ctx, email)
	if err != nil {
		return "", err
	}
	updated := SessionRegistryRecord{}
	if record != nil {
		updated = *record
	}

	now := time.Now().Unix()
	if updated.Preferences.SingleSessionEnabled {
		updated.ActiveSessionID = sid
	}
	if updated.Preferences.HistoryEnabled {
		entry := SessionRecord{SID: sid, Method: method, IP: ip, UserAgent: userAgent, IssuedAt: now}
		entries := append([]SessionRecord{entry}, updated.History.Entries...)
		if len(entries) > r.historyLimit {
			entries = entries[:r.historyLimit]
		}
		updated.History.Entries = entries
	}
	if updated.Preferences.RecoveryCodeAlertEnabled && method.usedRecoveryCode() {
		updated.Alert = &SecurityAlert{
			Method:     method,
			IP:         ip,
			UserAgent:  userAgent,
			OccurredAt: now,
		}
	}

	if err := r.store.Save(ctx, email, updated); err != nil {
		return "", err
	}
	r.SetCache(email, &updated)
	return sid, nil
}

// IsActive reports whether sid is still the account's active session. Only
// meaningful (and only ever false for a previously-issued sid) once
// SingleSessionEnabled is on; before that, or for an account with no
// record, every issued sid is treated as active.
func (r *SessionRegistry) IsActive(ctx context.Context, email, sid string) bool {
	record, err := r.Load(ctx, email)
	if err != nil || record == nil {
		return true
	}
	if !record.Preferences.SingleSessionEnabled {
		return true
	}
	return record.ActiveSessionID == sid
}

// Revoke replaces email's active session id with an unissued id (used on
// logout), a no-op if the account has no registry record. Keeping the revoked
// marker non-empty prevents legacy cookies without a SID from matching it.
func (r *SessionRegistry) Revoke(ctx context.Context, email string) error {
	email = NormalizeEmail(email)
	defer r.account.lock(email)()
	record, err := r.Load(ctx, email)
	if err != nil {
		return err
	}
	if record == nil {
		return nil
	}
	updated := *record
	if updated.Preferences.SingleSessionEnabled {
		revokedSessionID, err := newSessionID()
		if err != nil {
			return err
		}
		updated.ActiveSessionID = revokedSessionID
	} else {
		updated.ActiveSessionID = ""
	}
	if err := r.store.Save(ctx, email, updated); err != nil {
		return err
	}
	r.SetCache(email, &updated)
	return nil
}

// History returns email's bounded sign-in history, empty if the account has
// never enabled HistoryEnabled or has no registry record.
func (r *SessionRegistry) History(ctx context.Context, email string) (SessionHistory, error) {
	record, err := r.Load(ctx, email)
	if err != nil {
		return SessionHistory{}, err
	}
	if record == nil {
		return SessionHistory{}, nil
	}
	return record.History, nil
}

// PendingAlert returns email's unacknowledged SecurityAlert, or nil if there
// is none.
func (r *SessionRegistry) PendingAlert(ctx context.Context, email string) (*SecurityAlert, error) {
	record, err := r.Load(ctx, email)
	if err != nil || record == nil {
		return nil, err
	}
	return record.Alert, nil
}

// AckAlert clears email's pending alert, a no-op if there is none.
func (r *SessionRegistry) AckAlert(ctx context.Context, email string) error {
	email = NormalizeEmail(email)
	defer r.account.lock(email)()
	record, err := r.Load(ctx, email)
	if err != nil {
		return err
	}
	if record == nil || record.Alert == nil {
		return nil
	}
	updated := *record
	updated.Alert = nil
	if err := r.store.Save(ctx, email, updated); err != nil {
		return err
	}
	r.SetCache(email, &updated)
	return nil
}
