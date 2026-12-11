package tests

import (
	"strings"
	"testing"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
)

func TestChatEventSelectsOnlyEventsWorthInterrupting(t *testing.T) {
	for _, tc := range []struct {
		name       string
		event      chatservice.Event
		wantKind   service.Kind
		wantUrgent bool
		wantOK     bool
	}{
		{
			name:       "agent asks a question",
			event:      chatservice.Event{Type: "tool_use_start", Name: "AskUserQuestion"},
			wantKind:   push.KindQuestion,
			wantUrgent: true,
			wantOK:     true,
		},
		{
			name:   "any other tool call",
			event:  chatservice.Event{Type: "tool_use_start", Name: "Bash"},
			wantOK: false,
		},
		{
			name:     "interactive turn finishes",
			event:    chatservice.Event{Type: "complete"},
			wantKind: push.KindComplete,
			wantOK:   true,
		},
		{
			name:     "interactive run fails",
			event:    chatservice.Event{Type: "error", Message: "boom"},
			wantKind: push.KindError,
			wantOK:   true,
		},
		{
			name:     "application turn finishes",
			event:    chatservice.Event{Type: "complete", ApplicationID: "build-monitor"},
			wantKind: push.KindApplication,
			wantOK:   true,
		},
		{
			name:     "application turn fails",
			event:    chatservice.Event{Type: "error", ApplicationID: "build-monitor"},
			wantKind: push.KindApplication,
			wantOK:   true,
		},
		{
			name:     "scheduled tasks uses the application contract",
			event:    chatservice.Event{Type: "complete", ApplicationID: "scheduled-tasks"},
			wantKind: push.KindApplication,
			wantOK:   true,
		},
		{
			name:     "application identity takes precedence over legacy marker",
			event:    chatservice.Event{Type: "complete", ApplicationID: "build-monitor", ScheduledTaskID: "old-task"},
			wantKind: push.KindApplication,
			wantOK:   true,
		},
		{
			name:     "scheduled run finishes",
			event:    chatservice.Event{Type: "complete", ScheduledTaskID: "task-1"},
			wantKind: push.KindScheduled,
			wantOK:   true,
		},
		{
			name:     "scheduled run fails",
			event:    chatservice.Event{Type: "error", ScheduledTaskID: "task-1"},
			wantKind: push.KindScheduled,
			wantOK:   true,
		},
		{name: "streaming text", event: chatservice.Event{Type: "assistant_text", Text: "hi"}},
		{name: "reasoning", event: chatservice.Event{Type: "thinking", Text: "hmm"}},
		{name: "tool result", event: chatservice.Event{Type: "tool_use_end"}},
		{name: "user prompt", event: chatservice.Event{Type: "user", Text: "go"}},
		{name: "session bookkeeping", event: chatservice.Event{Type: "session"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newChatAlertFixture(t, chatservice.Meta{ID: "beefcafe"})
			f.append("beefcafe", tc.event)

			sent := f.sent(t)
			if ok := len(sent) == 1; ok != tc.wantOK {
				t.Fatalf("sent %+v, want a notification: %v", sent, tc.wantOK)
			}
			if !tc.wantOK {
				return
			}
			if sent[0].Kind != tc.wantKind {
				t.Fatalf("kind = %q, want %q", sent[0].Kind, tc.wantKind)
			}
			if urgent := f.sender.sentUrgent()[0]; urgent != tc.wantUrgent {
				t.Fatalf("urgent = %v, want %v", urgent, tc.wantUrgent)
			}
		})
	}
}

// projectAlert is the notification one event raises in a fresh project chat
// whose project is called projectName.
func projectAlert(t *testing.T, projectName string, event chatservice.Event) service.Notification {
	t.Helper()
	f := newChatAlertFixture(t, chatservice.Meta{ID: "abcdef12", ProjectID: "aabbccdd"})
	f.projects.names["aabbccdd"] = projectName
	f.projects.members["aabbccdd"] = []string{ownerEmail}
	f.append("abcdef12", event)
	sent := f.sent(t)
	if len(sent) != 1 {
		t.Fatalf("sent %+v, want one notification", sent)
	}
	return sent[0]
}

func TestNotificationTextUsesProjectTitleAndResult(t *testing.T) {
	const projectName = "Upload project"

	got := projectAlert(t, projectName, chatservice.Event{Type: "tool_use_start", Name: "AskUserQuestion"})
	if got.Title != "Upload project - Agent needs your answer" || got.Body != "Open the chat to answer the question." {
		t.Fatalf("question = %q / %q", got.Title, got.Body)
	}

	got = projectAlert(t, projectName, chatservice.Event{Type: "error", Message: "claude exit: status 1"})
	if got.Title != "Upload project - Agent encountered an error" || got.Body != "claude exit: status 1" {
		t.Fatalf("error = %q / %q", got.Title, got.Body)
	}

	got = projectAlert(t, projectName, chatservice.Event{Type: "error", ScheduledTaskID: "task-1"})
	if got.Title != "Upload project - Agent encountered an error" || got.Body != "Open the chat to review the error." {
		t.Fatalf("scheduled failure = %q / %q", got.Title, got.Body)
	}
	got = projectAlert(t, projectName, chatservice.Event{Type: "complete", ScheduledTaskID: "task-1", NotificationSummary: "Fixed the upload test"})
	if got.Title != "Upload project - Agent finished" || got.Body != "Fixed the upload test" {
		t.Fatalf("scheduled success = %q / %q", got.Title, got.Body)
	}
}

func TestNotificationTextFallsBackWithoutSummaryOrProject(t *testing.T) {
	got := projectAlert(t, "   ", chatservice.Event{Type: "complete"})
	if got.Title != "Remote - Agent finished" || got.Body != "Open the chat to see the result." {
		t.Fatalf("notification = %q / %q", got.Title, got.Body)
	}
}

func TestApplicationNotificationTextUsesNeutralFallbackAndResults(t *testing.T) {
	for _, tc := range []struct {
		name  string
		event chatservice.Event
		title string
		body  string
	}{
		{"success without summary", chatservice.Event{Type: "complete"}, "Remote - Agent finished", "An application-started turn finished."},
		{"success with summary", chatservice.Event{Type: "complete", NotificationSummary: "Build passed"}, "Remote - Agent finished", "Build passed"},
		{"failure without detail", chatservice.Event{Type: "error"}, "Remote - Agent encountered an error", "Open the chat to review the error."},
		{"failure with detail", chatservice.Event{Type: "error", Message: "build failed"}, "Remote - Agent encountered an error", "build failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.event.ApplicationID = "build-monitor"
			got := projectAlert(t, "Remote", tc.event)
			if got.Title != tc.title || got.Body != tc.body {
				t.Fatalf("application notification = %q / %q, want %q / %q", got.Title, got.Body, tc.title, tc.body)
			}
		})
	}
}

func TestNotificationPayloadStaysSmallWithLongUnicodeNames(t *testing.T) {
	f := newChatAlertFixture(t, chatservice.Meta{ID: "abcdef12", ProjectID: "aabbccdd"})
	f.projects.names["aabbccdd"] = strings.Repeat("世界", 100)
	f.projects.members["aabbccdd"] = []string{ownerEmail}

	f.append("abcdef12", chatservice.Event{Type: "complete", NotificationSummary: strings.Repeat("🌍", 200)})

	payloads := f.sender.sentPayloads()
	if len(payloads) != 1 {
		t.Fatalf("sent %d payloads, want 1", len(payloads))
	}
	if len(payloads[0]) > 600 {
		t.Fatalf("push payload is %d bytes", len(payloads[0]))
	}
	sent := f.sent(t)
	if !strings.HasSuffix(sent[0].Body, "…") || !strings.Contains(sent[0].Title, "… - Agent finished") {
		t.Fatalf("notification = %q / %q, want both cut short", sent[0].Title, sent[0].Body)
	}
}

func TestErrorBodyFlattensAndTruncatesAgentOutput(t *testing.T) {
	got := projectAlert(t, "Remote", chatservice.Event{Type: "error", Message: "line one\nline two"})
	if got.Body != "line one line two" {
		t.Fatalf("got %q", got.Body)
	}

	// The body has to survive an encrypted push payload, so it is bounded.
	got = projectAlert(t, "Remote", chatservice.Event{Type: "error", Message: strings.Repeat("error ", 40)})
	if len([]byte(got.Body)) > 180 {
		t.Fatalf("detail was not truncated: %d bytes", len(got.Body))
	}
}

func TestANilServiceIsSafeToCallWithChatEvents(t *testing.T) {
	var svc *service.Service
	svc.ChatEvent("beefcafe", chatservice.Event{Type: "complete"})
	svc.ChatDeleted("beefcafe")
}

// Chat events can flow while the wiring is still building the services that
// supply the audience; until SetChatSources they are ignored, not a panic.
func TestChatEventsBeforeSetChatSourcesAreIgnored(t *testing.T) {
	svc, _, sender := newTestService()
	_ = svc.Subscribe(t.Context(), caller(ownerEmail), validSubscription(deviceOf(ownerEmail)))

	svc.ChatEvent("beefcafe", chatservice.Event{Type: "tool_use_start", Name: "AskUserQuestion"})
	svc.ChatDeleted("beefcafe")
	svc.Wait()

	if got := sender.endpoints(); len(got) != 0 {
		t.Fatalf("delivered to %v before chat alerts were switched on", got)
	}
}

func TestChatAlertsStayQuietWhilePushIsDisabled(t *testing.T) {
	svc := service.New(newMemoryRepo(), nil)
	chats := newChatDirectory(chatservice.Meta{ID: "beefcafe"})
	svc.SetChatSources(service.ChatSources{Chats: chats, Members: &projectDirectory{}})

	svc.ChatEvent("beefcafe", chatservice.Event{Type: "tool_use_start", Name: "AskUserQuestion"})
	svc.Wait()

	if reads := chats.readCount(); reads != 0 {
		t.Fatalf("a disabled service read the chat %d times, want never", reads)
	}
}

// Only registered users are notified, so without a user directory there is
// nobody to notify, even about a loose chat.
func TestWithoutAUserDirectoryNobodyIsNotified(t *testing.T) {
	svc, _, sender := newTestService()
	_ = svc.Subscribe(t.Context(), caller(ownerEmail), validSubscription(deviceOf(ownerEmail)))
	svc.SetChatSources(service.ChatSources{Chats: newChatDirectory(chatservice.Meta{ID: "beefcafe"})})

	svc.ChatEvent("beefcafe", chatservice.Event{Type: "tool_use_start", Name: "AskUserQuestion"})
	svc.Wait()

	if got := sender.endpoints(); len(got) != 0 {
		t.Fatalf("delivered to %v, want nobody", got)
	}
}
