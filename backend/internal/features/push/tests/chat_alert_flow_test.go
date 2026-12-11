package tests

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
)

// ownerEmail is the administrator every chat alert fixture registers, with
// one device.
const ownerEmail = "owner@example.com"

// chatAlertFixture is a push service with chat alerts switched on, one
// device for the owner, and the fakes the alerts read.
type chatAlertFixture struct {
	svc      *service.Service
	sender   *recordingSender
	chats    *chatDirectory
	projects *projectDirectory
	users    *userDirectory
	presence *service.Presence
}

func newChatAlertFixture(t *testing.T, chats ...chatservice.Meta) *chatAlertFixture {
	t.Helper()
	svc, _, sender := newTestService()
	f := &chatAlertFixture{
		svc:    svc,
		sender: sender,
		chats:  newChatDirectory(chats...),
		projects: &projectDirectory{
			names:   map[projectservice.ID]string{},
			members: map[projectservice.ID][]string{},
		},
		users:    &userDirectory{users: []userservice.User{{Email: ownerEmail, Role: user.RoleAdmin}}},
		presence: service.NewPresence(time.Now),
	}
	f.register(t, ownerEmail)
	svc.SetChatSources(service.ChatSources{
		Chats:    f.chats,
		Projects: f.projects,
		Members:  f.projects,
		Users:    f.users,
		Presence: f.presence,
	})
	return f
}

// deviceOf is the endpoint of the one device register gives email.
func deviceOf(email string) string {
	return "https://push.example.com/" + email
}

// register gives email one device.
func (f *chatAlertFixture) register(t *testing.T, email string) {
	t.Helper()
	if err := f.svc.Subscribe(context.Background(), caller(email), validSubscription(deviceOf(email))); err != nil {
		t.Fatalf("subscribe %s: %v", email, err)
	}
}

// append hands the service a stored chat event, as the chat repository does,
// and waits for any delivery it starts.
func (f *chatAlertFixture) append(chatID chatservice.ID, event chatservice.Event) {
	f.svc.ChatEvent(chatID, event)
	f.svc.Wait()
}

// watch records that email has chatID on screen; a blank chatID releases it.
func (f *chatAlertFixture) watch(t *testing.T, email string, chatID string, revision uint64) {
	t.Helper()
	if err := f.presence.Record(caller(email), service.PresenceReport{ClientID: "laptop", ChatID: chatID, Revision: revision}); err != nil {
		t.Fatal(err)
	}
}

// sent decodes every notification a device accepted, in order.
func (f *chatAlertFixture) sent(t *testing.T) []service.Notification {
	t.Helper()
	var out []service.Notification
	for _, payload := range f.sender.sentPayloads() {
		var notification service.Notification
		if err := json.Unmarshal(payload, &notification); err != nil {
			t.Fatal(err)
		}
		out = append(out, notification)
	}
	return out
}

func TestATerminalEventRaisesANotification(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Fix the flaky upload test"})

	f.append("beefcafe", chatservice.Event{T: 1, Type: "complete"})

	sent := f.sent(t)
	if len(sent) != 1 {
		t.Fatalf("captured %d notifications, want 1", len(sent))
	}
	if sent[0].Title != "Remote - Agent finished" || sent[0].Body != "Open the chat to see the result." {
		t.Fatalf("notification = %+v", sent[0])
	}
	if sent[0].ChatID != "beefcafe" {
		t.Fatalf("chat id = %q", sent[0].ChatID)
	}
	// The tag is what lets a busy chat replace its own tray entry instead of
	// stacking a new one per turn.
	if sent[0].Tag != "chat:beefcafe" {
		t.Fatalf("tag = %q", sent[0].Tag)
	}
	if urgent := f.sender.sentUrgent(); urgent[0] {
		t.Fatal("a finished turn was sent as urgent")
	}
}

func TestProjectCompletionUsesProjectNameAndPrivateSummary(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{
		ID: "abcdef12", ProjectID: "aabbccdd", Title: "An unrelated chat title",
	})
	f.projects.names["aabbccdd"] = "Website"
	f.projects.members["aabbccdd"] = []string{ownerEmail}

	f.append("abcdef12", chatservice.Event{
		Type: "complete", NotificationSummary: "Fixed settings refresh and chat links.",
	})

	sent := f.sent(t)
	if len(sent) != 1 || sent[0].Title != "Website - Agent finished" || sent[0].Body != "Fixed settings refresh and chat links." || sent[0].ChatID != "abcdef12" {
		t.Fatalf("notification = %+v", sent)
	}
}

func TestAProjectWhoseNameCannotBeReadIsTitledRemote(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "abcdef12", ProjectID: "aabbccdd"})
	f.projects.members["aabbccdd"] = []string{ownerEmail}
	f.projects.getErr = errors.New("project store unavailable")

	f.append("abcdef12", chatservice.Event{Type: "complete"})

	if sent := f.sent(t); len(sent) != 1 || sent[0].Title != "Remote - Agent finished" {
		t.Fatalf("notification = %+v", sent)
	}
}

func TestProjectAudienceExcludesAccessEntriesForRemovedUsers(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "abcdef12", ProjectID: "beefcafe"})
	f.projects.members["beefcafe"] = []string{"Active@Example.com", "removed@example.com"}
	f.users.users = []userservice.User{
		{Email: "active@example.com", Role: ""},
		{Email: "admin@example.com", Role: user.RoleAdmin},
		{Email: "outsider@example.com", Role: ""},
	}
	for _, email := range []string{"active@example.com", "removed@example.com", "admin@example.com", "outsider@example.com"} {
		f.register(t, email)
	}

	f.append("abcdef12", chatservice.Event{Type: "complete"})

	got := f.sender.endpoints()
	slices.Sort(got)
	want := []string{deviceOf("active@example.com"), deviceOf("admin@example.com")}
	if !slices.Equal(got, want) {
		t.Fatalf("delivered to %v, want the active member and the admin", got)
	}
}

func TestAMemberWhoIsAlsoAnAdminIsNotifiedOnce(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "abcdef12", ProjectID: "beefcafe"})
	f.projects.members["beefcafe"] = []string{ownerEmail}

	f.append("abcdef12", chatservice.Event{Type: "complete"})

	if got := f.sender.endpoints(); !slices.Equal(got, []string{deviceOf(ownerEmail)}) {
		t.Fatalf("delivered to %v, want the owner's device once", got)
	}
}

func TestALooseChatReachesEveryRegisteredUser(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe"})
	f.users.users = append(f.users.users, userservice.User{Email: " Member@Example.com ", Role: ""})
	f.register(t, "member@example.com")
	f.register(t, "unregistered@example.com")

	f.append("beefcafe", chatservice.Event{Type: "complete"})

	got := f.sender.endpoints()
	slices.Sort(got)
	want := []string{deviceOf("member@example.com"), deviceOf(ownerEmail)}
	if !slices.Equal(got, want) {
		t.Fatalf("delivered to %v, want every registered user", got)
	}
}

func TestAnAudienceThatCannotBeResolvedRaisesNothing(t *testing.T) {
	for name, broken := range map[string]func(*chatAlertFixture){
		"chat unreadable":    func(f *chatAlertFixture) { f.chats.err = errors.New("chat store unavailable") },
		"chat missing":       func(f *chatAlertFixture) { delete(f.chats.chats, "beefcafe") },
		"users unreadable":   func(f *chatAlertFixture) { f.users.err = errors.New("user store unavailable") },
		"members unreadable": func(f *chatAlertFixture) { f.projects.listErr = errors.New("access store unavailable") },
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", ProjectID: "aabbccdd"})
			f.projects.members["aabbccdd"] = []string{ownerEmail}
			broken(f)

			f.append("beefcafe", chatservice.Event{Type: "tool_use_start", Name: push.AskUserQuestionTool})

			if sent := f.sent(t); len(sent) != 0 {
				t.Fatalf("captured %+v, want nothing", sent)
			}
		})
	}
}

func TestAQuestionRaisesAnUrgentNotification(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan the migration"})

	f.append("beefcafe", chatservice.Event{T: 1, Type: "tool_use_start", ID: "tool-1", Name: "AskUserQuestion"})

	sent := f.sent(t)
	if len(sent) != 1 {
		t.Fatalf("captured %d notifications, want 1", len(sent))
	}
	if sent[0].Kind != push.KindQuestion {
		t.Fatalf("kind = %q", sent[0].Kind)
	}
	if urgent := f.sender.sentUrgent(); !urgent[0] {
		t.Fatal("a question was not sent as urgent")
	}
}

func TestStreamingEventsRaiseNothing(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Chat"})

	for _, event := range []chatservice.Event{
		{Type: "user", Text: "go"},
		{Type: "assistant_text", Text: "working"},
		{Type: "thinking", Text: "hmm"},
		{Type: "tool_use_start", Name: "Bash"},
		{Type: "tool_use_end", ID: "tool-1"},
		{Type: "session"},
	} {
		f.append("beefcafe", event)
	}

	if sent := f.sent(t); len(sent) != 0 {
		t.Fatalf("captured %+v, want nothing", sent)
	}
}

func TestScheduledRunsAreLabelledSeparately(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Nightly audit"})

	f.append("beefcafe", chatservice.Event{T: 1, Type: "complete", ScheduledTaskID: "task-7"})

	sent := f.sent(t)
	if len(sent) != 1 || sent[0].Kind != push.KindScheduled {
		t.Fatalf("notifications = %+v", sent)
	}
	if sent[0].Title != "Remote - Agent finished" || sent[0].Body != "A scheduled task finished." {
		t.Fatalf("body = %q", sent[0].Body)
	}
}

func TestApplicationTurnsNotifyWithoutResettingUnreadSuppression(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Build monitor"})

	f.append("beefcafe", chatservice.Event{T: 10, Type: "complete", ApplicationID: "build-monitor"})
	f.append("beefcafe", chatservice.Event{T: 20, Type: "user", ApplicationID: "build-monitor"})
	f.append("beefcafe", chatservice.Event{T: 30, Type: "complete", ApplicationID: "build-monitor"})
	if sent := f.sent(t); len(sent) != 1 || sent[0].Kind != push.KindApplication || sent[0].Body != "An application-started turn finished." {
		t.Fatalf("notifications = %+v, want one neutral application result", sent)
	}

	// Reading the chat admits another application result.
	f.chats.markRead("beefcafe", 40)
	f.append("beefcafe", chatservice.Event{T: 50, Type: "error", ApplicationID: "build-monitor", Message: "build failed"})
	if sent := f.sent(t); len(sent) != 2 || sent[1].Kind != push.KindApplication || sent[1].Body != "build failed" {
		t.Fatalf("notifications = %+v, want the application failure after reading", sent)
	}

	// A prompt typed by the user still reopens the notification slot.
	f.append("beefcafe", chatservice.Event{T: 60, Type: "user"})
	f.append("beefcafe", chatservice.Event{T: 70, Type: "complete"})
	if sent := f.sent(t); len(sent) != 3 || sent[2].Kind != push.KindComplete {
		t.Fatalf("notifications = %+v, want the interactive completion", sent)
	}
}

func TestAQuestionSuppressesTheTurnFinishedThatFollowsIt(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan the migration"})

	// The agent asks, then the run ends immediately — the answer arrives as a
	// fresh prompt, not a tool result.
	f.append("beefcafe", chatservice.Event{Type: "tool_use_start", Name: "AskUserQuestion"})
	f.append("beefcafe", chatservice.Event{Type: "complete"})

	sent := f.sent(t)
	if len(sent) != 1 {
		t.Fatalf("captured %+v, want only the question", sent)
	}
	if sent[0].Kind != push.KindQuestion {
		t.Fatalf("kind = %q", sent[0].Kind)
	}

	// Answering starts a new run, whose completion notifies normally again.
	f.append("beefcafe", chatservice.Event{Type: "user", Text: "the second option"})
	f.append("beefcafe", chatservice.Event{Type: "complete"})

	sent = f.sent(t)
	if len(sent) != 2 || sent[1].Kind != push.KindComplete {
		t.Fatalf("captured %+v, want the follow-up completion", sent)
	}
}

func TestASecondRunAfterAnAbandonedQuestionStillNotifies(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan"})

	f.append("beefcafe", chatservice.Event{Type: "tool_use_start", Name: "AskUserQuestion"})
	f.append("beefcafe", chatservice.Event{Type: "complete"})

	// A run that fails outright later must not stay swallowed by the stale
	// parked flag.
	f.append("beefcafe", chatservice.Event{Type: "user", Text: "never mind"})
	f.append("beefcafe", chatservice.Event{Type: "error", Message: "boom"})

	sent := f.sent(t)
	if len(sent) != 2 || sent[1].Kind != push.KindError {
		t.Fatalf("captured %+v", sent)
	}
}

// The reason presence exists: the service worker can only silence the browser
// it runs in, so without a server-side signal the owner's other phone buzzes
// about a question they are reading right now.
func TestWatchingAChatSilencesEveryDeviceTheUserOwns(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan"})
	f.watch(t, ownerEmail, "beefcafe", 1)

	f.append("beefcafe", chatservice.Event{Type: "tool_use_start", Name: "AskUserQuestion"})

	if sent := f.sent(t); len(sent) != 0 {
		t.Fatalf("captured %+v, want nothing while the user is watching", sent)
	}
}

func TestWatchingADifferentChatStillNotifies(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan"})
	// Reading one chat is no reason to miss another agent needing an answer.
	f.watch(t, ownerEmail, "otherchat", 1)

	f.append("beefcafe", chatservice.Event{Type: "complete"})

	if sent := f.sent(t); len(sent) != 1 {
		t.Fatalf("captured %d notifications, want 1", len(sent))
	}
}

func TestLeavingAChatRestoresNotifications(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan"})

	f.watch(t, ownerEmail, "beefcafe", 1)
	f.append("beefcafe", chatservice.Event{Type: "complete"})

	// Backgrounding the tab withdraws the claim, and the next turn lands.
	f.watch(t, ownerEmail, "", 2)
	f.append("beefcafe", chatservice.Event{Type: "complete"})

	if sent := f.sent(t); len(sent) != 1 {
		t.Fatalf("captured %+v, want only the notification raised after leaving", sent)
	}
}

// iOS ignores the per-chat tag and stacks every notification, so an unread
// chat raises one notification and then stays quiet until it is read.
func TestAnUnreadChatDoesNotNotifyAgainUntilItIsRead(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan"})

	f.append("beefcafe", chatservice.Event{T: 10, Type: "complete"})
	f.append("beefcafe", chatservice.Event{T: 20, Type: "error", Message: "boom"})
	f.append("beefcafe", chatservice.Event{T: 30, Type: "user", Text: "nightly", ScheduledTaskID: "task1"})
	f.append("beefcafe", chatservice.Event{T: 40, Type: "complete", ScheduledTaskID: "task1"})
	if sent := f.sent(t); len(sent) != 1 {
		t.Fatalf("captured %+v, want only the first notification", sent)
	}

	// A question still gets through: the run is blocked on the user.
	f.append("beefcafe", chatservice.Event{T: 50, Type: "tool_use_start", Name: "AskUserQuestion"})
	if sent := f.sent(t); len(sent) != 2 || sent[1].Kind != push.KindQuestion {
		t.Fatalf("captured %+v, want the question as well", sent)
	}

	// The next scheduled run starts; its completion would still stay quiet.
	f.append("beefcafe", chatservice.Event{T: 55, Type: "user", Text: "nightly", ScheduledTaskID: "task1"})
	// Reading the chat reopens it for the next notification.
	f.chats.markRead("beefcafe", 55)
	f.append("beefcafe", chatservice.Event{T: 60, Type: "complete", ScheduledTaskID: "task1"})
	if sent := f.sent(t); len(sent) != 3 {
		t.Fatalf("captured %+v, want a notification after the read", sent)
	}
}

// A question marks the chat as notified too, so a scheduled run that finishes
// after it must not stack a second entry before the user has read the chat.
func TestAScheduledFinishAfterAQuestionStaysQuietUntilRead(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan"})

	f.append("beefcafe", chatservice.Event{T: 10, Type: "tool_use_start", Name: "AskUserQuestion"})
	f.append("beefcafe", chatservice.Event{T: 20, Type: "complete"})
	f.append("beefcafe", chatservice.Event{T: 30, Type: "user", Text: "nightly", ScheduledTaskID: "task1"})
	f.append("beefcafe", chatservice.Event{T: 40, Type: "complete", ScheduledTaskID: "task1"})
	if sent := f.sent(t); len(sent) != 1 || sent[0].Kind != push.KindQuestion {
		t.Fatalf("captured %+v, want only the question", sent)
	}

	f.chats.markRead("beefcafe", 45)
	f.append("beefcafe", chatservice.Event{T: 50, Type: "user", Text: "nightly", ScheduledTaskID: "task1"})
	f.append("beefcafe", chatservice.Event{T: 60, Type: "complete", ScheduledTaskID: "task1"})
	if sent := f.sent(t); len(sent) != 2 || sent[1].Kind != push.KindScheduled {
		t.Fatalf("captured %+v, want the scheduled finish after the read", sent)
	}
}

// Suppression exists to avoid repeating a notification the user already has.
// One that never reached a device must not silence the chat.
func TestAFailedDeliveryDoesNotSilenceTheChat(t *testing.T) {
	captureLog(t)
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan"})

	f.sender.failEndpoint(deviceOf(ownerEmail), errors.New("503 service unavailable"))
	f.append("beefcafe", chatservice.Event{T: 10, Type: "complete"})
	if sent := f.sent(t); len(sent) != 0 {
		t.Fatalf("captured %+v, want nothing while delivery fails", sent)
	}

	f.sender.failEndpoint(deviceOf(ownerEmail), nil)
	f.append("beefcafe", chatservice.Event{T: 20, Type: "error", Message: "boom"})
	if sent := f.sent(t); len(sent) != 1 || sent[0].Kind != push.KindError {
		t.Fatalf("captured %+v, want the next event to notify", sent)
	}
}

func TestDeletingAChatForgetsItsNotificationState(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe", Title: "Plan"})

	f.append("beefcafe", chatservice.Event{Type: "tool_use_start", Name: "AskUserQuestion"})
	f.svc.ChatDeleted("beefcafe")

	// Had the chat kept its state, the parked question would swallow this
	// completion, and the unread question would keep the chat quiet.
	f.append("beefcafe", chatservice.Event{Type: "complete"})
	if sent := f.sent(t); len(sent) != 2 || sent[1].Kind != push.KindComplete {
		t.Fatalf("captured %+v, want the question and then the completion", sent)
	}
}
