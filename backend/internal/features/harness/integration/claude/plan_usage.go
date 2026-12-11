package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// usageProtocol is a plan-usage read: it sends the get_usage control
// request, keeps the answer, and closes the input, which ends claude before
// any prompt.
type usageProtocol struct {
	answered bool
	report   usageReport
	err      error
}

// usageReport is the part of a get_usage answer that describes the plan:
// the rows Claude Code's /usage shows as "Current session" and "Current
// week (all models)".
type usageReport struct {
	RateLimitsAvailable bool `json:"rate_limits_available"`
	RateLimits          *struct {
		FiveHour *usageWindow `json:"five_hour"`
		SevenDay *usageWindow `json:"seven_day"`
	} `json:"rate_limits"`
}

// usageWindow is one plan window in a get_usage answer.
type usageWindow struct {
	// Utilization is the percentage of the window used, 0-100.
	Utilization *float64 `json:"utilization"`
	// ResetsAt is an ISO 8601 timestamp.
	ResetsAt *string `json:"resets_at"`
}

// controlResponse is a control_response line.
type controlResponse struct {
	Type     string `json:"type"`
	Response struct {
		Subtype   string          `json:"subtype"`
		RequestID string          `json:"request_id"`
		Error     string          `json:"error"`
		Response  json.RawMessage `json:"response"`
	} `json:"response"`
}

// readUsage runs claude headless on machine and returns the plan windows its
// get_usage answer reports, measured now.
func readUsage(ctx context.Context, machine adapter.Machine) ([]service.Quota, error) {
	usage := &usageProtocol{}
	err := machine.Converse(ctx, usage, "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose")
	switch {
	case usage.answered && usage.err != nil:
		return nil, usage.err
	case usage.answered:
		return usage.report.windows(time.Now()), nil
	case ctx.Err() != nil:
		return nil, fmt.Errorf("Claude usage read timed out: %w", ctx.Err())
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrNoUsageReport, err)
	default:
		return nil, ErrNoUsageReport
	}
}

// Start sends the get_usage control request.
func (p *usageProtocol) Start() (adapter.Output, error) {
	request, err := json.Marshal(map[string]any{
		"type":       "control_request",
		"request_id": usageRequestID,
		"request":    map[string]any{"subtype": "get_usage", "skip_behaviors": true},
	})
	if err != nil {
		return adapter.Output{}, err
	}
	return adapter.Output{Writes: [][]byte{append(request, '\n')}}, nil
}

// Decode keeps the answer to the request and closes the input, skipping
// every other line.
func (p *usageProtocol) Decode(line []byte) (adapter.Output, error) {
	var answer controlResponse
	if json.Unmarshal(line, &answer) != nil || answer.Type != "control_response" || answer.Response.RequestID != usageRequestID {
		return adapter.Output{}, nil
	}
	p.answered = true
	if answer.Response.Subtype != "success" {
		message := strings.TrimSpace(answer.Response.Error)
		if message == "" {
			message = "the request failed"
		}
		p.err = fmt.Errorf("Claude could not report usage: %s", message)
	} else if err := json.Unmarshal(answer.Response.Response, &p.report); err != nil {
		p.err = fmt.Errorf("decode Claude usage: %w", err)
	}
	return adapter.Output{CloseInput: true}, nil
}

// Send takes no input.
func (p *usageProtocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// windows returns the report's five-hour and weekly windows as quotas
// measured at now, leaving out a window without a valid utilization, as
// /usage does. It returns nil when the report has no rate limits.
func (r usageReport) windows(now time.Time) []service.Quota {
	if !r.RateLimitsAvailable || r.RateLimits == nil {
		return nil
	}
	var windows []service.Quota
	for _, pair := range []struct {
		window service.QuotaWindow
		source *usageWindow
	}{
		{service.QuotaWindowSession, r.RateLimits.FiveHour},
		{service.QuotaWindowWeekly, r.RateLimits.SevenDay},
	} {
		source := pair.source
		if source == nil || source.Utilization == nil ||
			math.IsNaN(*source.Utilization) || math.IsInf(*source.Utilization, 0) || *source.Utilization < 0 {
			continue
		}
		used := *source.Utilization
		quota := service.Quota{Window: pair.window, UsedPercent: &used, MeasuredAt: now.UnixMilli()}
		if source.ResetsAt != nil {
			if resetsAt, err := time.Parse(time.RFC3339Nano, *source.ResetsAt); err == nil {
				quota.ResetsAt = resetsAt.Unix()
			}
		}
		windows = append(windows, quota)
	}
	return windows
}
