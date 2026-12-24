package tests

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// codexharnessTurnEvents runs req against an app server that opens threadID
// and, once the turn starts, writes notifications. It returns the events the
// run emitted and its error.
func codexharnessTurnEvents(t *testing.T, req service.RunRequest, label, threadID string, notifications ...string) ([]service.Event, error) {
	t.Helper()
	return codexharnessNewAppServer(t).thread(threadID, "gpt-test").turn(notifications...).run(t, req, label, nil)
}

func TestCodexharnessAppServerNormalizesInclusiveInputUsage(t *testing.T) {
	events, err := codexharnessNewAppServer(t).thread("thread-1", "gpt-5.6-sol").turn(
		`{"method":"thread/tokenUsage/updated","params":{
			"tokenUsage":{"total":{"inputTokens":10000},"last":{
				"inputTokens":10,
				"cachedInputTokens":3,
				"cacheWriteInputTokens":2,
				"outputTokens":4,
				"reasoningOutputTokens":2
			}}
		}}`,
		`{"method":"turn/completed","params":{"turn":{"status":"completed"}}}`,
	).run(t, service.RunRequest{
		Provider:       service.ProviderCodex,
		ConversationID: "chat-1",
		Model:          "gpt-5.6-sol",
	}, "Codex", nil)
	if err != nil {
		t.Fatal(err)
	}
	completions := codexharnessNativeEvents(events, "turn/completed")
	if len(completions) != 1 || completions[0].Type != service.EventRunCompleted {
		t.Fatalf("events = %#v", events)
	}
	usage, ok := service.ParseUsage(completions[0].Usage)
	if !ok {
		t.Fatalf("usage not parsed from %s", completions[0].Usage)
	}
	if usage.InputTokens != 5 || usage.CacheReadTokens != 3 ||
		usage.CacheWriteTokens != 2 || usage.OutputTokens != 4 {
		t.Fatalf("usage = %#v", usage)
	}
	if usage.Model != "gpt-5.6-sol" {
		t.Fatalf("model = %q, want gpt-5.6-sol", usage.Model)
	}
	if completions[0].ContextTokens != 14 {
		t.Fatalf("last context = %d, want 14", completions[0].ContextTokens)
	}
	if usage.TotalTokens() != 14 {
		t.Fatalf("total tokens = %d, want 14", usage.TotalTokens())
	}
}

// codexharnessTokens is a token usage notification of turn: the last call's
// and the thread's total input, cached, output, and reasoning counts.
func codexharnessTokens(turn string, last, total [4]int) string {
	counts := func(c [4]int) string {
		return fmt.Sprintf(`{"inputTokens":%d,"cachedInputTokens":%d,"outputTokens":%d,"reasoningOutputTokens":%d}`, c[0], c[1], c[2], c[3])
	}
	return fmt.Sprintf(`{"method":"thread/tokenUsage/updated","params":{"threadId":"thread-1","turnId":%q,"tokenUsage":{"last":%s,"total":%s}}}`, turn, counts(last), counts(total))
}

func TestCodexharnessAppServerCountsEachCallOfTheTurnOnce(t *testing.T) {
	first, second := [4]int{10, 4, 4, 2}, [4]int{20, 10, 9, 5}
	for _, test := range []struct {
		name          string
		notifications []string
	}{
		{"new thread", []string{
			codexharnessTokens("turn-1", first, first),
			codexharnessTokens("turn-1", second, [4]int{30, 14, 13, 7}),
		}},
		{"repeated totals", []string{
			codexharnessTokens("turn-1", first, first),
			codexharnessTokens("turn-1", first, first),
			codexharnessTokens("turn-1", second, [4]int{30, 14, 13, 7}),
			codexharnessTokens("turn-1", second, [4]int{30, 14, 13, 7}),
		}},
		{"resumed thread", []string{
			codexharnessTokens("turn-1", first, [4]int{1010, 904, 104, 52}),
			codexharnessTokens("turn-1", second, [4]int{1030, 914, 113, 57}),
		}},
		{"resumed thread that replays its last turn", []string{
			codexharnessTokens("turn-0", [4]int{500, 400, 50, 25}, [4]int{1000, 900, 100, 50}),
			codexharnessTokens("turn-1", first, [4]int{1010, 904, 104, 52}),
			codexharnessTokens("turn-1", second, [4]int{1030, 914, 113, 57}),
		}},
		{"counter reset between calls", []string{
			codexharnessTokens("turn-1", first, [4]int{1010, 904, 104, 52}),
			codexharnessTokens("turn-1", second, second),
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			events, err := codexharnessTurnEvents(t, service.RunRequest{Provider: service.ProviderCodex, ConversationID: "chat-1"}, "Codex", "thread-1",
				append(test.notifications, `{"method":"turn/completed","params":{"turn":{"id":"turn-1","status":"completed"}}}`)...)
			if err != nil {
				t.Fatal(err)
			}
			completed := events[len(events)-1]
			usage, ok := service.ParseUsage(completed.Usage)
			if completed.Type != service.EventRunCompleted || !ok {
				t.Fatalf("last event = %+v", completed)
			}
			// 30 input tokens, 14 of them cached, and 13 output tokens, 7 of
			// them reasoning: 43 in all.
			if usage.InputTokens != 16 || usage.CacheReadTokens != 14 || usage.OutputTokens != 13 || usage.ReasoningTokens != 7 || usage.TotalTokens() != 43 {
				t.Fatalf("usage = %+v (total %d)", usage, usage.TotalTokens())
			}
			if completed.ContextTokens != 29 {
				t.Fatalf("context = %d, want the last call's 29", completed.ContextTokens)
			}
		})
	}
}

func TestCodexharnessAppServerPreservesCompletedSubagentMessages(t *testing.T) {
	events, err := codexharnessTurnEvents(t, service.RunRequest{
		Provider: service.ProviderCodex, ConversationID: "chat-1",
	}, "Codex", "parent", `{"method":"item/completed","params":{
		"threadId":"parent","turnId":"turn-1","item":{
			"id":"collab-1","type":"collabAgentToolCall","tool":"spawn_agent","status":"completed",
			"senderThreadId":"parent","receiverThreadIds":["child-1"],
			"agentsStates":{"child-1":{"status":"completed","message":"final child report"}}
		}
	}}`, codexharnessTurnCompleted)
	if err != nil {
		t.Fatal(err)
	}
	completed := codexharnessNativeEvents(events, "item/completed")
	if len(completed) != 1 || completed[0].Type != service.EventCollaboration {
		t.Fatalf("events = %#v", events)
	}
	if completed[0].Native.ItemID != "collab-1" ||
		!strings.Contains(string(completed[0].Data), "final child report") {
		t.Fatalf("collaboration event = %#v", completed[0])
	}
}

func TestCodexharnessAppServerKeepsEmptyWaitLifecycleAsHiddenNativeTelemetry(t *testing.T) {
	events, err := codexharnessTurnEvents(t, service.RunRequest{
		Provider: service.ProviderCodex, ConversationID: "chat-1",
	}, "Codex", "parent", `{"method":"item/completed","params":{
		"threadId":"parent","turnId":"turn-1","item":{
			"id":"wait-1","type":"collabAgentToolCall","tool":"wait","status":"completed",
			"senderThreadId":"parent","receiverThreadIds":[],"agentsStates":{}
		}
	}}`, codexharnessTurnCompleted)
	if err != nil {
		t.Fatal(err)
	}
	completed := codexharnessNativeEvents(events, "item/completed")
	if len(completed) != 1 || completed[0].Type != service.EventProviderNative ||
		len(codexharnessCollaborationEvents(events)) != 0 {
		t.Fatalf("events = %#v", events)
	}
}

func TestCodexharnessAppServerUnknownNotificationHasNativeFallback(t *testing.T) {
	events, err := codexharnessTurnEvents(t, service.RunRequest{
		Provider: service.ProviderCodex, ConversationID: "chat-1",
	}, "Codex", "thread-1", `{"method":"future/notification","params":{"threadId":"thread-1","future":true}}`, codexharnessTurnCompleted)
	if err != nil {
		t.Fatal(err)
	}
	future := codexharnessNativeEvents(events, "future/notification")
	if len(future) != 1 || future[0].Type != service.EventProviderNative {
		t.Fatalf("events = %#v", events)
	}
}

func TestCodexharnessAppServerInterruptedTurnIsNotCompleted(t *testing.T) {
	events, err := codexharnessTurnEvents(t, service.RunRequest{Provider: service.ProviderCodex}, "Codex", "thread-1",
		`{"method":"turn/completed","params":{"turn":{"id":"turn-1","status":"interrupted"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	terminal := codexharnessNativeEvents(events, "turn/completed")
	if len(terminal) != 1 || terminal[0].Type != service.EventRunInterrupted ||
		len(codexharnessEventsOfType(events, service.EventRunCompleted)) != 0 {
		t.Fatalf("events = %#v", events)
	}
}

func TestCodexharnessAppServerUsesSelectedProviderInFallbackMessages(t *testing.T) {
	events, err := codexharnessTurnEvents(t, service.RunRequest{Provider: service.ProviderCodex}, "Codex", "thread-1",
		`{"method":"turn/completed","params":{"turn":{"status":"failed"}}}`)
	if !errors.Is(err, service.ErrRunFailed) {
		t.Fatalf("error = %v, want ErrRunFailed", err)
	}
	failed := codexharnessNativeEvents(events, "turn/completed")
	if len(failed) != 1 || failed[0].Provider != service.ProviderCodex ||
		failed[0].Message != "Codex turn failed" {
		t.Fatalf("events = %#v", events)
	}
}

// A final error arrives twice: as an error notification that will not be
// retried, then on the failed turn. The failed turn still ends the run, with
// the limit subtype, but without repeating the message.
func TestCodexharnessAppServerFailedTurnDoesNotRepeatTheReportedError(t *testing.T) {
	limit := `{"message":"You've hit your usage limit.","codexErrorInfo":"usageLimitExceeded"}`
	events, _ := codexharnessTurnEvents(t, service.RunRequest{Provider: service.ProviderCodex}, "Codex", "thread-1",
		`{"method":"error","params":{"error":`+limit+`,"willRetry":false}}`,
		`{"method":"turn/completed","params":{"turn":{"id":"turn-1","status":"failed","error":`+limit+`}}}`)
	reported := codexharnessNativeEvents(events, "error")
	if len(reported) != 1 || reported[0].Type != service.EventError || reported[0].Message != "You've hit your usage limit." {
		t.Fatalf("error notification events = %#v", reported)
	}
	failed := codexharnessNativeEvents(events, "turn/completed")
	if len(failed) != 1 || failed[0].Type != service.EventRunFailed || failed[0].Message != "" || failed[0].Subtype != "quota_limit" {
		t.Fatalf("failed turn events = %#v, want a failure without the repeated message", failed)
	}

	// A different failure, or one after a retried error, keeps its message.
	events, _ = codexharnessTurnEvents(t, service.RunRequest{Provider: service.ProviderCodex}, "Codex", "thread-1",
		`{"method":"error","params":{"error":{"message":"stream disconnected"},"willRetry":true}}`,
		`{"method":"turn/completed","params":{"turn":{"status":"failed","error":{"message":"stream disconnected"}}}}`)
	failed = codexharnessNativeEvents(events, "turn/completed")
	if len(failed) != 1 || failed[0].Message != "stream disconnected" {
		t.Fatalf("failed turn after a retried error = %#v", failed)
	}
}
