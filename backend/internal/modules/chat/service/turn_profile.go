package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// turnMetricsSource scans one turn on the active branch and returns its branch tip.
type turnMetricsSource interface {
	ScanTurnMetrics(context.Context, chat.ID, string, func(chat.Event)) (int64, error)
}

// InferencePricer supplies estimates without exposing the administrator price table.
type InferencePricer interface {
	PriceInferences(context.Context, []api.AgentInference)
}

// observeTurn updates the profile in event order. A usage update is a
// snapshot, so replaying the same counts at completion cannot double them.
func observeTurn(p *api.AgentTurnProfile, e chat.Event) {
	if p.StartSeq == 0 {
		p.StartSeq = e.Seq
		p.TurnID = e.TurnID
	}
	p.EndSeq = e.Seq
	if p.Provider == "" {
		p.Provider = string(e.Provider)
	}
	switch e.Type {
	case "user":
		p.StartedAt = e.T
		p.Provider, p.AccountID, p.Model = string(e.Provider), e.AccountID, e.Model
		p.ReasoningEffort, p.ServiceTier, p.Mode = e.ReasoningEffort, e.ServiceTier, e.Mode
	case "session":
		if e.Model != "" {
			p.ReportedModel = e.Model
		}
	case "assistant_text":
		if p.FirstTextAt == 0 {
			p.FirstTextAt = e.T
		}
	case "tool_use_start":
		p.ToolCalls++
	case "tool_use_end":
		if e.IsError {
			p.ToolErrors++
		}
	case "complete":
		p.Status, p.FinishedAt = "succeeded", e.T
		if e.Status == "failed" {
			p.Status = "failed"
		}
	case "error":
		if e.Status != "retrying" && p.Status != "succeeded" && p.Status != "interrupted" {
			p.Status, p.FinishedAt = "failed", e.T
		}
	case "turn_status":
		if e.Status == "interrupted" || e.Status == "failed" {
			p.Status, p.FinishedAt = e.Status, e.T
		}
	}
}

// profileUsage reads a normalized snapshot. Old Codex events include cache
// reads in the input count.
func profileUsage(provider string, e chat.Event) (*api.AgentTurnUsage, string) {
	u, ok := harnessservice.ParseUsage(e.Usage)
	if !ok {
		return nil, ""
	}
	model := u.Model
	if provider == chat.ProviderCodex && u.SchemaVersion < harnessservice.UsageSchemaVersion {
		u = harnessservice.NormalizeInclusiveInput(u)
	}
	u.Model = ""
	if u.Empty() {
		return nil, model
	}
	return &api.AgentTurnUsage{
		TokensReported: u.HasTokens(), Partial: u.Partial, FirstTokenMs: u.FirstTokenMs, APIDurationMs: u.APIDurationMs,
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, CacheReadTokens: u.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens, ReasoningTokens: u.ReasoningTokens, TotalTokens: u.TotalTokens(),
		CostUSD: u.CostUSD, CreditsUsed: u.CreditsUsed, DurationMs: u.DurationMs, Turns: u.Turns,
	}, model
}
