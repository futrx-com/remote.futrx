package compaction

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// NativeLimit recognizes normalized protocol errors and common terminal CLI diagnostics.
func NativeLimit(e service.Event) bool {
	return e.Subtype == "context_limit" || LimitDiagnostic(e.Message)
}

// LimitDiagnostic matches terminal provider diagnostics only. User content
// and tool output never enter this classifier.
func LimitDiagnostic(message string) bool {
	m := strings.ToLower(strings.TrimSpace(message))
	for _, prefix := range []string{"prompt is too long", "prompt too long", "context_length_exceeded", "context length exceeded", "maximum context length", "context window exceeded", "context window limit exceeded", "your input exceeds the context window", "the input exceeds the context window", "your input exceeds the context length", "this model's maximum context length"} {
		if strings.HasPrefix(m, prefix) || strings.HasPrefix(m, "api error: "+prefix) {
			return true
		}
	}
	return false
}
