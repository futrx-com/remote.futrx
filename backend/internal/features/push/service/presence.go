package service

import (
	"strings"
	"sync"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/push"
)

// Presence tracks which chat each user is looking at right now.
//
// It exists because a service worker can only silence the device it runs on:
// with no shared signal, a phone still buzzes about a question its owner is
// reading on a laptop. Clients heartbeat what they are watching, and the push
// notifier skips a user whose own eyes are already on the chat.
//
// State is in-memory and expires on its own. It is a hint about this moment,
// nothing worth persisting, and the cost of losing it is one extra
// notification rather than a missed one.
//
// Claims are tracked per client rather than per user so that clients stay
// independent: a background tab signing off cannot cancel the claim of the
// focused tab beside it, whichever order their requests land in.
type Presence struct {
	clock func() time.Time

	mu    sync.Mutex
	users map[string]*userPresence
}

// PresenceReport is one client's ordered statement of what it currently has
// on screen. A blank ChatID is a release tombstone.
type PresenceReport struct {
	ClientID string
	ChatID   string
	Revision uint64
}

// userPresence is one user's latest reports, keyed by client. Reports include
// both live claims and release tombstones.
type userPresence struct {
	byClient map[string]clientPresence
}

// clientPresence is one client's latest ordered report. Blank chat IDs are
// release tombstones: keeping them is what prevents a delayed older claim from
// reviving presence after the client has already left.
type clientPresence struct {
	chatID   string
	seenAt   time.Time
	revision uint64
}

// NewPresence builds an empty tracker that ages claims by clock, which is
// time.Now outside tests.
func NewPresence(clock func() time.Time) *Presence {
	return &Presence{clock: clock, users: map[string]*userPresence{}}
}

// newUserPresence returns a user with no reports yet.
func newUserPresence() *userPresence {
	return &userPresence{byClient: map[string]clientPresence{}}
}

// Record applies one ordered report from one of the caller's clients. Every
// report needs a revision, or ErrPresenceRevisionRequired is returned. Blank
// chat IDs are retained as release tombstones so a delayed older claim cannot
// revive stale presence. A nil tracker records nothing.
func (p *Presence) Record(caller coreaccess.Caller, report PresenceReport) error {
	if report.Revision == 0 {
		return push.ErrPresenceRevisionRequired
	}
	if p == nil {
		return nil
	}
	email := push.NormalizeEmail(caller.Email)
	if email == "" {
		return push.ErrInvalidIdentity
	}
	clientID := clientKey(report.ClientID)
	chatID := strings.TrimSpace(report.ChatID)

	p.mu.Lock()
	defer p.mu.Unlock()
	user := p.users[email]
	if user == nil {
		user = newUserPresence()
		p.users[email] = user
	}
	user.update(clientID, chatID, report.Revision, p.clock())
	return nil
}

// IsWatching reports whether any of a user's live clients has this chat on
// screen.
func (p *Presence) IsWatching(email, chatID string) bool {
	if p == nil {
		return false
	}
	email, chatID = push.NormalizeEmail(email), strings.TrimSpace(chatID)
	if email == "" || chatID == "" {
		return false
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	user := p.users[email]
	return user != nil && user.isWatching(chatID, p.clock())
}

// Filter drops the recipients who are already watching this chat. A nil
// tracker filters nothing, so a deployment without presence tracking notifies
// exactly as it did before.
func (p *Presence) Filter(recipients []string, chatID string) []string {
	if p == nil || len(recipients) == 0 || strings.TrimSpace(chatID) == "" {
		return recipients
	}
	kept := make([]string, 0, len(recipients))
	for _, email := range recipients {
		if p.IsWatching(email, chatID) {
			continue
		}
		kept = append(kept, email)
	}
	return kept
}

// clientKey addresses one client. A caller that sends no id still gets a slot
// — as a single implicit client — rather than being silently untracked, and an
// oversized id is cut down so an opaque string cannot set the key size.
func clientKey(clientID string) string {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return push.ImplicitPresenceClient
	}
	if len(clientID) > push.MaxPresenceClientIDLength {
		return clientID[:push.MaxPresenceClientIDLength]
	}
	return clientID
}

// update applies a client report only when it is newer than the last one seen.
// This makes concurrently arriving claims/releases deterministic.
func (u *userPresence) update(clientID, chatID string, revision uint64, now time.Time) {
	if current, known := u.byClient[clientID]; known && revision <= current.revision {
		return
	}
	if _, known := u.byClient[clientID]; !known && len(u.byClient) >= push.MaxPresenceClientsPerUser {
		u.evictOldest()
	}
	u.byClient[clientID] = clientPresence{chatID: chatID, seenAt: now, revision: revision}
}

// isWatching reports whether any of the user's live clients has chatID on
// screen.
func (u *userPresence) isWatching(chatID string, now time.Time) bool {
	for _, client := range u.byClient {
		if client.chatID == chatID && client.isLive(now) {
			return true
		}
	}
	return false
}

// evictOldest forgets the client whose latest report is the oldest.
func (u *userPresence) evictOldest() {
	var oldestID string
	var oldest time.Time
	for clientID, client := range u.byClient {
		if oldestID == "" || client.seenAt.Before(oldest) {
			oldestID, oldest = clientID, client.seenAt
		}
	}
	delete(u.byClient, oldestID)
}

// isLive reports whether the report is a claim seen within PresenceTTL.
func (c clientPresence) isLive(now time.Time) bool {
	return c.chatID != "" && c.seenAt.After(now.Add(-push.PresenceTTL))
}
