package kimi

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// printTasks correlates Kimi's print-mode tool records. The CLI itself owns
// draining and follow-up turns. A completed tool call can merely launch a job.
type printTasks struct {
	calls map[string]wireToolCall
	live  map[string]adapter.Job
}

// remember limits task metadata parsing to Kimi's own relevant tool results.
func (t *printTasks) remember(c wireToolCall) {
	switch c.Function.Name {
	case "Bash", "Agent", "TaskOutput", "TaskStop":
		if t.calls == nil {
			t.calls = map[string]wireToolCall{}
		}
		t.calls[c.ID] = c
	}
}

// observe accepts a launch receipt or a status for a previously seen task.
// Tool output after the metadata is never interpreted as a status.
func (t *printTasks) observe(id, text string) []adapter.Event {
	c, ok := t.calls[id]
	if !ok {
		return nil
	}
	delete(t.calls, id)
	meta, output, _ := strings.Cut(text, "\n[output]\n")
	meta, _, _ = strings.Cut(meta, "\n\n")
	fields := map[string]string{}
	for _, line := range strings.Split(meta, "\n") {
		key, value, ok := strings.Cut(line, ": ")
		if ok && fields[key] == "" {
			fields[key] = strings.TrimSpace(value)
		}
	}
	taskID, status := fields["task_id"], fields["status"]
	if taskID == "" || status == "" {
		return nil
	}
	var args struct {
		ID          string `json:"task_id"`
		Description string `json:"description"`
		Command     string `json:"command"`
	}
	if json.Unmarshal([]byte(c.Function.Arguments), &args) != nil {
		return nil
	}
	j, known := t.live[taskID]
	switch c.Function.Name {
	case "Bash", "Agent":
		if status != "running" || fields["automatic_notification"] != "true" || !strings.HasPrefix(text, "task_id: ") {
			return nil
		}
		kind := "shell"
		if c.Function.Name == "Agent" {
			kind = "subagent"
		}
		title := args.Description
		if title == "" {
			title = args.Command
		}
		j = adapter.Job{ID: taskID, ToolUseID: id, Kind: kind, Title: title, StartedAt: time.Now().UnixMilli()}
		if t.live == nil {
			t.live = map[string]adapter.Job{}
		}
		t.live[taskID] = j
	default:
		if !known || args.ID != taskID {
			return nil
		}
		j.Output = output
		if status == "killed" {
			status = "stopped"
		}
		if status == "timed_out" {
			status = "failed"
		}
		if status != "running" {
			delete(t.live, taskID)
		}
	}
	return []adapter.Event{j.Event(status)}
}

// close reports unknown for jobs whose outcome print mode did not expose.
func (t *printTasks) close() []adapter.Event {
	var events []adapter.Event
	for _, j := range t.live {
		events = append(events, j.Event("unknown"))
	}
	clear(t.live)
	return events
}
