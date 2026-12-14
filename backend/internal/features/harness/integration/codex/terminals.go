package codex

import (
	"encoding/json"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// terminals follows command items across turn/completed. Only commands still
// open at that boundary are background work. List replies reconcile membership,
// while item/completed is authoritative for the result.
type terminals struct {
	pending     map[string]*terminal
	listed      map[string]bool
	requested   time.Time
	unsupported bool
}

// terminal retains a bounded tail while a unified exec process is live.
type terminal struct {
	job     adapter.Job
	missing bool
	dirty   bool
}

// observe tracks root command notifications. It returns true for late output
// handled here so the native stream does not store a second copy of each delta.
func (t *terminals) observe(e appServerEnvelope, p *protocol) bool {
	switch e.Method {
	case "item/commandExecution/outputDelta":
		var d struct {
			ItemID string
			Delta  string
		}
		if json.Unmarshal(e.Params, &d) == nil {
			if c := t.pending[d.ItemID]; c != nil {
				c.job.Output += d.Delta
				if n := len(c.job.Output); n > 8192 {
					c.job.Output = c.job.Output[n-8192:]
				}
				c.dirty = true
				return p.ended
			}
		}
	case "item/started", "item/completed":
		var params appServerItemParams
		if json.Unmarshal(e.Params, &params) != nil {
			return false
		}
		item := params.Item
		if item.Type != "commandExecution" || item.ID == "" {
			return false
		}
		if e.Method == "item/started" {
			if !p.ended && item.ProcessID != "" && item.Source != "unifiedExecInteraction" {
				if t.pending == nil {
					t.pending = map[string]*terminal{}
				}
				t.pending[item.ID] = &terminal{job: adapter.Job{ID: "terminal:" + item.ID, Kind: "shell", Title: item.Command, StartedAt: time.Now().UnixMilli()}}
			}
		} else if c := t.pending[item.ID]; c != nil {
			delete(t.pending, item.ID)
			if p.ended {
				if item.AggregatedOutput != "" {
					c.job.Output = item.AggregatedOutput
				}
				status := "unknown"
				if appServerItemFailed(item) {
					status = "failed"
				} else if item.Status == "completed" || item.ExitCode != nil {
					status = "completed"
				}
				for _, event := range p.parser.ParseNotification(e.Method, e.Params) {
					p.emit(adapter.Event{Kind: adapter.EventContent, Content: &event, Background: true})
				}
				p.emit(c.job.Event(status))
				return true
			}
		}
	}
	return false
}

// poll batches output and checks for lost completions. Older servers without
// the list method continue to report command completion via notifications.
func (t *terminals) poll(p *protocol) {
	if len(t.pending) == 0 {
		return
	}
	for _, c := range t.pending {
		if c.dirty {
			p.emit(c.job.Event("running"))
			c.dirty = false
		}
	}
	if t.unsupported {
		return
	}
	if !t.requested.IsZero() {
		if time.Since(t.requested) > 15*time.Second {
			t.unsupported = true
		}
		return
	}
	t.requested = time.Now()
	t.listed = map[string]bool{}
	t.request(p, "")
}

// request fetches one page from the thread that owns the open commands.
func (t *terminals) request(p *protocol, cursor string) {
	args := map[string]string{"threadId": p.threadID}
	if cursor != "" {
		args["cursor"] = cursor
	}
	p.request("thread/backgroundTerminals/list", appServerTerminalsRequestID, args)
}

// reconcile requires two complete snapshots without an item before declaring
// it unknown, allowing for an exit racing an in-flight response.
func (t *terminals) reconcile(p *protocol, e appServerEnvelope) {
	if t.requested.IsZero() || t.unsupported {
		return
	}
	var page struct {
		Data       []struct{ ItemID string }
		NextCursor string
	}
	if e.Error != nil || json.Unmarshal(e.Result, &page) != nil || page.Data == nil {
		t.unsupported = true
		return
	}
	for _, entry := range page.Data {
		t.listed[entry.ItemID] = true
	}
	if page.NextCursor != "" {
		t.request(p, page.NextCursor)
		return
	}
	t.requested = time.Time{}
	for id, c := range t.pending {
		if !t.listed[id] && c.missing {
			p.emit(c.job.Event("unknown"))
			delete(t.pending, id)
		} else {
			c.missing = !t.listed[id]
		}
	}
}
