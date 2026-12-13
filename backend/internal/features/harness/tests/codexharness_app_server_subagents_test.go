package tests

import (
	"encoding/json"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// codexharnessSubagentTool is one tool call listed in a subagent's
// collaboration event data.
type codexharnessSubagentTool struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Status      string          `json:"status"`
	Input       json.RawMessage `json:"input,omitempty"`
	Output      string          `json:"output,omitempty"`
	IsError     bool            `json:"isError,omitempty"`
	StartedAt   int64           `json:"startedAt,omitempty"`
	CompletedAt int64           `json:"completedAt,omitempty"`
	DurationMs  *int64          `json:"durationMs,omitempty"`
}

func TestCodexharnessAppServerSubagentTrackerCapturesMCPToolDetails(t *testing.T) {
	events, err := codexharnessTurnEvents(t, service.RunRequest{
		Provider:       service.ProviderCodex,
		ConversationID: "chat-1",
	}, "Codex", "parent", `{"method":"item/started","params":{
		"threadId":"child","turnId":"child-turn","item":{
			"id":"tool-1","type":"mcpToolCall","server":"files","tool":"read",
			"status":"inProgress","arguments":{"path":"/workspace/file.txt"}
		}
	}}`, `{"method":"item/completed","params":{
		"threadId":"child","turnId":"child-turn","item":{
			"id":"tool-1","type":"mcpToolCall","server":"files","tool":"read",
			"status":"completed","arguments":{"path":"/workspace/file.txt"},
			"result":{"content":"complete output"}
		}
	}}`, codexharnessTurnCompleted)
	if err != nil {
		t.Fatal(err)
	}
	completed := codexharnessNativeEvents(events, "item/completed")
	if len(completed) != 1 || completed[0].Type != service.EventCollaboration {
		t.Fatalf("events = %#v", events)
	}
	var data struct {
		Tools []codexharnessSubagentTool `json:"tools"`
	}
	if err := json.Unmarshal(completed[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Tools) != 1 {
		t.Fatalf("tools = %#v", data.Tools)
	}
	tool := data.Tools[0]
	var input map[string]any
	if err := json.Unmarshal(tool.Input, &input); err != nil {
		t.Fatal(err)
	}
	if tool.ID != "tool-1" || tool.Name != "files/read" || tool.Status != "completed" ||
		input["path"] != "/workspace/file.txt" || tool.Output != `{"content":"complete output"}` ||
		tool.IsError || tool.StartedAt == 0 || tool.CompletedAt < tool.StartedAt || tool.DurationMs == nil {
		t.Fatalf("tool = %#v, input = %#v", tool, input)
	}
}
