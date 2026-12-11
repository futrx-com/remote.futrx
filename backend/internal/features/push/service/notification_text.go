package service

import (
	"strings"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/push"
)

// notificationText owns the title and bounded body sent through browser push.
func notificationText(
	kind Kind,
	projectName string,
	event chatservice.Event,
) (title, body string) {
	projectName = truncatePushText(strings.TrimSpace(projectName), 120)
	if projectName == "" {
		projectName = "Remote"
	}

	switch kind {
	case push.KindQuestion:
		return projectName + " - Agent needs your answer", "Open the chat to answer the question."
	case push.KindComplete:
		return projectName + " - Agent finished", completionBody(event, "Open the chat to see the result.")
	case push.KindError:
		return projectName + " - Agent encountered an error", errorBody(event.Message)
	case push.KindApplication:
		if event.Type == "error" {
			return projectName + " - Agent encountered an error", errorBody(event.Message)
		}
		return projectName + " - Agent finished", completionBody(event, "An application-started turn finished.")
	case push.KindScheduled:
		if event.Type == "error" {
			return projectName + " - Agent encountered an error", errorBody(event.Message)
		}
		return projectName + " - Agent finished", completionBody(event, "A scheduled task finished.")
	default:
		return projectName, ""
	}
}

// errorBody is a failed run's error detail on one line, bounded to fit an
// encrypted push payload, or a pointer to the chat when there is none.
func errorBody(detail string) string {
	detail = strings.Join(strings.Fields(detail), " ")
	if detail == "" {
		return "Open the chat to review the error."
	}
	return truncatePushText(detail, 180)
}

// completionBody is the run's private summary on one line, bounded to fit an
// encrypted push payload, or fallback when the run left none.
func completionBody(event chatservice.Event, fallback string) string {
	summary := strings.Join(strings.Fields(event.NotificationSummary), " ")
	if summary == "" {
		return fallback
	}
	return truncatePushText(summary, 240)
}

// truncatePushText cuts value to at most maxBytes on a rune boundary, ending
// it with an ellipsis when anything was cut.
func truncatePushText(value string, maxBytes int) string {
	if len(value) <= maxBytes {
		return value
	}
	cut := 0
	for index := range value {
		if index > maxBytes-3 {
			break
		}
		cut = index
	}
	return value[:cut] + "…"
}
