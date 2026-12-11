package service

import (
	"context"
	"log"
	"strings"
	"sync"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/push"
)

// chatAlerts turns stored chat events into push notifications. The chat
// repository hands the Service every appended event, so every path that
// appends one — interactive prompts, application turns, recovery — is covered
// by construction.
type chatAlerts struct {
	chats    ChatReader
	projects ProjectReader
	audience audience
	presence *Presence

	// parked records chats whose run stopped on an unanswered question. A run
	// ends right after AskUserQuestion, so without this the "turn finished"
	// notification that follows would replace the question in the tray —
	// burying the one notification that actually needs the user.
	mu     sync.Mutex
	parked map[chatservice.ID]struct{}

	// notified records, per chat, the chat's read marker at the moment its
	// last notification went out. Until that marker moves forward the user
	// has not seen the chat since, so later turns stay quiet instead of
	// piling up: iOS ignores the per-chat tag and stacks every notification.
	// Held in memory; a restart costs at most one extra notification per chat.
	notified map[chatservice.ID]unreadNotice
	claims   uint64
}

// unreadNotice is one chat's outstanding notification. claim identifies the
// send that recorded it, so a failed delivery can undo only its own record.
type unreadNotice struct {
	readAt int64
	claim  uint64
}

// alert is a notification chatAlerts decided to send: who receives it, what
// it says, and the unread claim to release if no device accepts it.
type alert struct {
	recipients   []string
	notification Notification
	claim        uint64
}

// newChatAlerts returns chat alerts that read from sources and hold no
// per-chat state yet.
func newChatAlerts(sources ChatSources) *chatAlerts {
	return &chatAlerts{
		chats:    sources.Chats,
		projects: sources.Projects,
		audience: audience{members: sources.Members, users: sources.Users},
		presence: sources.Presence,
		parked:   map[chatservice.ID]struct{}{},
		notified: map[chatservice.ID]unreadNotice{},
	}
}

// alertFor decides whether an appended event deserves a notification and, if
// so, who receives it and what it says. It reads the chat, its project, and
// the audience within AudienceTimeout, and never touches a push service.
func (a *chatAlerts) alertFor(chatID chatservice.ID, event chatservice.Event) (alert, bool) {
	a.trackUserPrompt(chatID, event)
	kind, urgent, ok := notificationKind(event)
	if !a.trackParkedRun(chatID, event, ok && kind == push.KindQuestion) {
		return alert{}, false
	}
	if !ok {
		return alert{}, false
	}

	ctx, cancel := context.WithTimeout(context.Background(), push.AudienceTimeout)
	defer cancel()

	meta, err := a.chats.Get(ctx, chatID)
	if err != nil {
		log.Printf("push: resolve chat %s: %v", chatID, err)
		return alert{}, false
	}
	recipients, err := a.audience.recipients(ctx, meta)
	if err != nil {
		log.Printf("push: resolve audience for chat %s: %v", chatID, err)
		return alert{}, false
	}
	// Someone with this chat on screen is already watching the thing the
	// notification would announce. Dropping them here silences every device
	// they own, which the service worker cannot do: it only sees the tabs of
	// the browser it runs in, so their other phone would buzz regardless.
	recipients = a.presence.Filter(recipients, string(chatID))
	if len(recipients) == 0 {
		return alert{}, false
	}
	claim, ok := a.claimUnreadSlot(chatID, meta.LastReadAt, kind == push.KindQuestion)
	if !ok {
		return alert{}, false
	}

	projectName := "Remote"
	if meta.ProjectID != "" && a.projects != nil {
		if project, err := a.projects.Get(ctx, projectservice.ID(meta.ProjectID)); err == nil {
			projectName = project.Name
		}
	}
	title, body := notificationText(kind, projectName, event)
	return alert{
		recipients: recipients,
		notification: Notification{
			Kind:   kind,
			ChatID: string(chatID),
			Title:  title,
			Body:   body,
			// One tag per chat: a later notification replaces the chat's
			// earlier tray entry instead of stacking behind it.
			Tag:    "chat:" + string(chatID),
			Urgent: urgent,
		},
		claim: claim,
	}, true
}

// claimUnreadSlot reports whether the chat may notify again and, if so,
// records the read marker the notification is about to go out against. A
// question always goes through: the run is blocked on the user, and an older
// "finished" notification must not hide that.
//
// The slot is claimed before delivery so two events racing through here
// cannot both send; releaseUnreadSlot hands it back if nothing arrived.
func (a *chatAlerts) claimUnreadSlot(
	chatID chatservice.ID,
	lastReadAt int64,
	isQuestion bool,
) (uint64, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if notice, pending := a.notified[chatID]; pending && lastReadAt <= notice.readAt && !isQuestion {
		return 0, false
	}
	a.claims++
	a.notified[chatID] = unreadNotice{readAt: lastReadAt, claim: a.claims}
	return a.claims, true
}

// releaseUnreadSlot forgets a claim whose notification reached no device, so
// the chat is not kept quiet about something the user never saw. A newer
// claim for the same chat is left alone.
func (a *chatAlerts) releaseUnreadSlot(chatID chatservice.ID, claim uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if notice, ok := a.notified[chatID]; ok && notice.claim == claim {
		delete(a.notified, chatID)
	}
}

// forget drops everything held for a chat that no longer exists.
func (a *chatAlerts) forget(chatID chatservice.ID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.parked, chatID)
	delete(a.notified, chatID)
}

// trackUserPrompt treats a prompt the user typed as having seen the chat, so
// the run it starts may notify again. An application or legacy scheduled prompt
// does not indicate that the user has seen the chat and leaves it unread.
func (a *chatAlerts) trackUserPrompt(chatID chatservice.ID, event chatservice.Event) {
	if event.Type != "user" || strings.TrimSpace(event.ScheduledTaskID) != "" || event.ApplicationID != "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.notified, chatID)
}

// trackParkedRun maintains the "waiting on an answer" flag and reports whether
// the event should still be allowed to notify. It swallows exactly one
// terminal event per parked run: the one the agent emits when it stops to ask.
func (a *chatAlerts) trackParkedRun(
	chatID chatservice.ID,
	event chatservice.Event,
	isQuestion bool,
) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	switch {
	case isQuestion:
		a.parked[chatID] = struct{}{}
		return true
	case event.Type == "user":
		// A new prompt answers the question and starts a fresh run.
		delete(a.parked, chatID)
		return true
	case event.Type == "complete" || event.Type == "error":
		if _, waiting := a.parked[chatID]; waiting {
			delete(a.parked, chatID)
			return false
		}
		return true
	default:
		return true
	}
}

// notificationKind maps a chat event onto a notification, or reports that the
// event is not worth interrupting anyone for. Streaming deltas, tool traffic,
// and session bookkeeping all fall through.
func notificationKind(event chatservice.Event) (kind Kind, urgent, ok bool) {
	application := event.ApplicationID != ""
	legacyScheduled := strings.TrimSpace(event.ScheduledTaskID) != ""
	switch event.Type {
	case "tool_use_start":
		if event.Name != push.AskUserQuestionTool {
			return "", false, false
		}
		// The run is now parked waiting on a human, so this one is urgent.
		return push.KindQuestion, true, true
	case "complete":
		if application {
			return push.KindApplication, false, true
		}
		if legacyScheduled {
			return push.KindScheduled, false, true
		}
		return push.KindComplete, false, true
	case "error":
		if application {
			return push.KindApplication, false, true
		}
		if legacyScheduled {
			return push.KindScheduled, false, true
		}
		return push.KindError, false, true
	default:
		return "", false, false
	}
}
