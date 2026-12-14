package adapter

import (
	"encoding/json"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Job is a harness observation. IDs are local to the originating run.
// Output is a bounded excerpt supplied by the harness, never a path to read.
type Job struct {
	ToolUseID string `json:"toolUseId,omitempty"`
	ID        string `json:"id"`
	Kind      string `json:"kind,omitempty"`
	Title     string `json:"title,omitempty"`
	StartedAt int64  `json:"startedAt,omitempty"`
	Activity  string `json:"activity,omitempty"`
	Output    string `json:"output,omitempty"`
	Tokens    int64  `json:"tokens,omitempty"`
	Model     string `json:"model,omitempty"`
}

// Event records a job transition and the corresponding replayable chat update.
// Running observations are idempotent and can add details to an existing job.
func (j Job) Event(status string) Event {
	kind := EventJobFinished
	switch status {
	case "running":
		kind = EventJobStarted
	case "completed", "failed", "stopped", "unknown":
	default:
		status = "unknown"
	}
	if len(j.Output) > 8192 {
		j.Output = "…" + j.Output[len(j.Output)-8192:]
	}
	if len(j.Title) > 512 {
		j.Title = j.Title[:512] + "…"
	}
	if len(j.Activity) > 1024 {
		j.Activity = j.Activity[:1024] + "…"
	}
	data, _ := json.Marshal(j)
	return Event{Kind: kind, JobID: j.ID, Content: &service.Event{Type: service.EventSystem, ItemID: j.ID, Subtype: "background_task", Status: status, Data: data}}
}
