package service

import (
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// timeline projects event boundaries without reading any text or tool bodies.
type timeline struct {
	profile   *api.AgentTurnProfile
	last      int64
	lastDelta string
	tools     map[string]bool
	requests  map[string]bool
	approvals int
	retrying  bool
	readings  map[string]api.AgentTurnUsage
}

// newTimeline keeps independent counters for work running in parallel.
func newTimeline(p *api.AgentTurnProfile) *timeline {
	return &timeline{profile: p, tools: map[string]bool{}, requests: map[string]bool{}, readings: map[string]api.AgentTurnUsage{}}
}

// advance counts overlapping tool calls once. Waiting for interaction takes
// precedence over the blocked tool. Stream time measures adjacent deltas.
func (t *timeline) advance(at int64, kind string) {
	p := &t.profile.Performance
	if t.last > 0 && at > t.last {
		elapsed := at - t.last
		switch {
		case len(t.requests) > 0:
			p.InteractionMs += elapsed
			if t.approvals > 0 {
				p.ApprovalMs += elapsed
			}
		case t.retrying:
			p.RetryWaitMs += elapsed
		case len(t.tools) > 0:
			p.ToolMs += elapsed
		case t.lastDelta == kind:
			switch kind {
			case "assistant_text":
				p.OutputStreamMs += elapsed
			case "thinking":
				p.ReasoningStreamMs += elapsed
			}
		}
	}
	t.last = max(at, t.last)
	t.lastDelta = kind
}

// observe updates the execution state, timers and usage independently.
func (t *timeline) observe(e chat.Event) {
	p := t.profile
	observeTurn(p, e)
	t.advance(e.T, e.Type)
	switch e.Type {
	case "thinking", "assistant_text":
		if p.Performance.FirstDeltaAt == 0 {
			p.Performance.FirstDeltaAt = e.T
		}
		t.retrying = false
	case "tool_use_start":
		t.retrying = false
		t.tools[e.ID] = true
	case "tool_use_end":
		delete(t.tools, e.ID)
	case "interaction_request":
		if _, ok := t.requests[e.ID]; !ok {
			t.requests[e.ID] = e.Status == "approval"
			if t.requests[e.ID] {
				t.approvals++
			}
		}
	case "interaction_resolved":
		if t.requests[e.ID] {
			t.approvals--
		}
		delete(t.requests, e.ID)
	case "error", "turn_status":
		if e.Status == "retrying" {
			p.Performance.Retries++
			t.retrying = true
		}
	case "usage_component":
		if e.Subtype == "retry" {
			p.Performance.Retries++
			t.retrying = true
			p.Status, p.FinishedAt, p.Usage = "", 0, nil
			delete(t.readings, "")
			return
		}
	}
	if len(e.Usage) == 0 {
		return
	}
	provider := p.Provider
	if e.Provider != "" {
		provider = string(e.Provider)
	}
	u, model := profileUsage(provider, e)
	source, kind := "", "prompt"
	if e.Type == "usage_component" {
		source, kind = e.ID, e.Subtype
		if model == "" {
			model = e.Model
		}
	} else {
		if model != "" {
			p.ReportedModel = model
		}
		if u != nil {
			p.Usage = u
		}
		if e.Model != "" {
			model = e.Model
		}
		if model == "" {
			model = p.ReportedModel
		}
		if model == "" {
			model = p.Model
		}
		if e.ParentToolUseID != "" {
			kind = "subagent"
		}
	}
	if u == nil || !u.TokensReported || (e.Type != "usage_update" && e.Type != "usage_component") {
		return
	}
	prev := t.readings[source]
	t.readings[source] = *u
	delta := *u
	delta.InputTokens -= prev.InputTokens
	delta.OutputTokens -= prev.OutputTokens
	delta.CacheReadTokens -= prev.CacheReadTokens
	delta.CacheWriteTokens -= prev.CacheWriteTokens
	delta.ReasoningTokens -= prev.ReasoningTokens
	delta.TotalTokens -= prev.TotalTokens
	if delta.TotalTokens <= 0 || min(delta.InputTokens, delta.OutputTokens, delta.CacheReadTokens, delta.CacheWriteTokens, delta.ReasoningTokens) < 0 {
		return
	}
	if prev.TokensReported {
		// A cumulative price or timing is not a per-call observation.
		delta.CostUSD, delta.CreditsUsed, delta.FirstTokenMs = nil, nil, nil
		delta.DurationMs, delta.APIDurationMs, delta.Turns = 0, 0, 0
	}
	p.Inferences = append(p.Inferences, api.AgentInference{At: e.T, Model: model, Kind: kind, Usage: delta})
}

// finish closes open intervals only while a turn is known to be running.
// Output throughput includes tool and approval time.
func (t *timeline) finish() {
	p := t.profile
	end := p.FinishedAt
	if p.Status == "running" {
		end = time.Now().UnixMilli()
		t.advance(end, "")
	}
	if p.Usage != nil && p.Status != "succeeded" {
		p.Usage.Partial = true
	}
	if p.StartedAt <= 0 || end <= p.StartedAt {
		return
	}
	p.Performance.ElapsedMs = end - p.StartedAt
	if p.Usage != nil && p.Usage.TokensReported {
		rate := float64(p.Usage.OutputTokens) * 1000 / float64(p.Performance.ElapsedMs)
		p.Performance.OutputTokensPerSecond = &rate
	}
}
