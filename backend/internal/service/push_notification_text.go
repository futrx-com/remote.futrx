package service

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	servicepush "github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// notificationText owns the title and bounded body sent through browser push.
func notificationText(
	kind servicepush.Kind,
	projectName string,
	event servicechat.Event,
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

func errorBody(detail string) string {
	detail = strings.Join(strings.Fields(detail), " ")
	if detail == "" {
		return "Open the chat to review the error."
	}
	return truncatePushText(detail, 180)
}

func completionBody(event servicechat.Event, fallback string) string {
	summary := strings.Join(strings.Fields(event.NotificationSummary), " ")
	if summary == "" {
		return fallback
	}
	return truncatePushText(summary, 240)
}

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
