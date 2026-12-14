package claude

import (
	"encoding/json"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// taskList is the last live snapshot, indexed by Claude task ID.
type taskList struct {
	live map[string]task
}

// task is one entry in Claude's background_tasks_changed level signal.
type task struct {
	ToolUseID   string `json:"tool_use_id"`
	ID          string `json:"task_id"`
	Run         string `json:"run_id"`
	Kind        string `json:"task_type"`
	Description string `json:"description"`
	Start       int64  `json:"start_time"`
	Ambient     bool   `json:"ambient"`
}

// observe trusts membership snapshots over task_started, which also fires
// for foreground work. A disappearance alone does not establish success.
func (l *taskList) observe(subtype string, line []byte) []adapter.Event {
	switch subtype {
	case "background_tasks_changed", "task_started", "task_progress", "task_notification":
	default:
		return nil
	}
	var m struct {
		ToolUseID   string `json:"tool_use_id"`
		Tasks       []task `json:"tasks"`
		ID          string `json:"task_id"`
		Run         string `json:"run_id"`
		Status      string `json:"status"`
		Summary     string `json:"summary"`
		Description string `json:"description"`
		LastTool    string `json:"last_tool_name"`
		Usage       struct {
			Tokens int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(line, &m) != nil {
		return nil
	}
	if subtype == "background_tasks_changed" {
		if m.Tasks == nil {
			return nil
		}
		next := map[string]task{}
		var events []adapter.Event
		for _, t := range m.Tasks {
			if t.ID == "" || t.Ambient {
				continue
			}
			if prior, ok := l.live[t.ID]; ok && prior.Run == t.Run && t.ToolUseID == "" {
				t.ToolUseID = prior.ToolUseID
			}
			next[t.ID] = t
			if l.live[t.ID] != t {
				events = append(events, t.job().Event("running"))
			}
		}
		for id, old := range l.live {
			if t, ok := next[id]; !ok || t.Run != old.Run {
				events = append(events, old.job().Event("unknown"))
			}
		}
		l.live = next
		return events
	}
	t, ok := l.live[m.ID]
	if !ok || m.Run != "" && t.Run != "" && t.Run != m.Run {
		return nil
	}
	// task_started can supply the call ID after the first snapshot. Only
	// attach it to an already tracked job, never register foreground work.
	if m.ToolUseID != "" && t.ToolUseID == "" {
		t.ToolUseID = m.ToolUseID
		l.live[m.ID] = t
	} else if subtype == "task_started" {
		return nil
	}
	j := t.job()
	j.Tokens = m.Usage.Tokens
	if subtype == "task_notification" {
		delete(l.live, m.ID)
		j.Output = m.Summary
		return []adapter.Event{j.Event(m.Status)}
	}
	j.Activity = m.Summary
	if j.Activity == "" {
		j.Activity = m.Description
	}
	if j.Activity == "" {
		j.Activity = m.LastTool
	}
	return []adapter.Event{j.Event("running")}
}

// job scopes resumed tasks to the native execution that produced the update.
func (t task) job() adapter.Job {
	kind := "task"
	switch t.Kind {
	case "local_agent", "remote_agent":
		kind = "subagent"
	case "local_bash", "local_shell":
		kind = "shell"
	}
	return adapter.Job{ToolUseID: t.ToolUseID, ID: t.ID + ":" + t.Run, Title: t.Description, StartedAt: t.Start, Kind: kind}
}
