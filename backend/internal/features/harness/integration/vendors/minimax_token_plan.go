package vendors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// TokenPlanQuota returns the reader of a MiniMax Token Plan key's limits
// from the plan's remains endpoint at url. A key that is not a Token Plan
// key has none.
func TokenPlanQuota(url string) func(ctx context.Context, key string) ([]service.Quota, error) {
	return func(ctx context.Context, key string) ([]service.Quota, error) {
		if !strings.HasPrefix(key, tokenPlanKeyPrefix) {
			return nil, nil
		}
		rows, err := tokenPlanRows(ctx, httpClient(nil), url, key)
		if err != nil {
			return nil, err
		}
		return tokenPlanWindows(rows, time.Now())
	}
}

// tokenPlanRows asks MiniMax's remains endpoint at url, with client, for
// key's plan and returns its model_remains rows. A rejected key is
// auth.ErrAPIKeyRejected; any other failure ErrTokenPlanUnavailable.
func tokenPlanRows(ctx context.Context, client *http.Client, url, key string) ([]json.RawMessage, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, ErrTokenPlanUnavailable
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+key)
	response, err := client.Do(request)
	if err != nil {
		return nil, ErrTokenPlanUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return nil, auth.ErrAPIKeyRejected
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("%w (HTTP %d)", ErrTokenPlanUnavailable, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxTokenPlanBytes+1))
	if err != nil || len(body) > maxTokenPlanBytes {
		return nil, ErrTokenPlanUnavailable
	}
	var plan struct {
		BaseResponse *struct {
			StatusCode int `json:"status_code"`
		} `json:"base_resp"`
		ModelRemains *[]json.RawMessage `json:"model_remains"`
	}
	if err := json.Unmarshal(body, &plan); err != nil || plan.BaseResponse == nil {
		return nil, ErrTokenPlanUnavailable
	}
	switch plan.BaseResponse.StatusCode {
	case 0:
		if plan.ModelRemains == nil {
			return nil, ErrTokenPlanUnavailable
		}
		return *plan.ModelRemains, nil
	case 1004, 1008, 2049:
		return nil, auth.ErrAPIKeyRejected
	default:
		return nil, ErrTokenPlanUnavailable
	}
}

// tokenPlanWindows returns the session and weekly windows of the plan's
// coding limit among rows, which also list image, speech, and video
// buckets: the general row, or else the first MiniMax-M one. It reads the
// remaining percentages MiniMax reports, since some plans report counts
// left in the usage_count fields.
func tokenPlanWindows(rows []json.RawMessage, now time.Time) ([]service.Quota, error) {
	type modelRemain struct {
		ModelName                string   `json:"model_name"`
		IntervalRemainingPercent *float64 `json:"current_interval_remaining_percent"`
		WeeklyRemainingPercent   *float64 `json:"current_weekly_remaining_percent"`
		EndTime                  int64    `json:"end_time"`
		WeeklyEndTime            int64    `json:"weekly_end_time"`
		RemainsTime              int64    `json:"remains_time"`
		WeeklyRemainsTime        int64    `json:"weekly_remains_time"`
	}
	var selected *modelRemain
	for _, raw := range rows {
		var row modelRemain
		if json.Unmarshal(raw, &row) != nil {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(row.ModelName))
		if name == "general" && (row.IntervalRemainingPercent != nil || row.WeeklyRemainingPercent != nil) {
			selected = &row
			break
		}
		if selected == nil && strings.HasPrefix(name, "minimax-m") {
			selected = &row
		}
	}
	if selected == nil {
		return nil, errors.New("MiniMax did not report a coding Token Plan limit")
	}
	measured := now.UnixMilli()
	var windows []service.Quota
	appendWindow := func(kind service.QuotaWindow, remaining *float64, endMillis, remainingMillis int64) {
		if remaining == nil || math.IsNaN(*remaining) || math.IsInf(*remaining, 0) || *remaining < 0 || *remaining > 100 {
			return
		}
		used := 100 - *remaining
		reset := endMillis / 1000
		if reset <= 0 && remainingMillis > 0 {
			reset = now.Add(time.Duration(remainingMillis) * time.Millisecond).Unix()
		}
		windows = append(windows, service.Quota{Window: kind, UsedPercent: &used, ResetsAt: reset, MeasuredAt: measured})
	}
	appendWindow(service.QuotaWindowSession, selected.IntervalRemainingPercent, selected.EndTime, selected.RemainsTime)
	appendWindow(service.QuotaWindowWeekly, selected.WeeklyRemainingPercent, selected.WeeklyEndTime, selected.WeeklyRemainsTime)
	if len(windows) == 0 {
		return nil, errors.New("MiniMax did not report a percentage for its coding Token Plan")
	}
	return windows, nil
}
