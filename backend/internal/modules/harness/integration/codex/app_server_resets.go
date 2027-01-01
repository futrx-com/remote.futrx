package codex

import (
	"encoding/json"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// appServerResets is the part of an account/rateLimits/read answer about the
// resets earned on the plan. Credits is null when only the count is known.
type appServerResets struct {
	RateLimitResetCredits *struct {
		AvailableCount int                    `json:"availableCount"`
		Credits        []appServerResetCredit `json:"credits"`
	} `json:"rateLimitResetCredits"`
}

// appServerResetCredit is one earned reset. ExpiresAt is a Unix second, and
// null when it does not expire.
type appServerResetCredit struct {
	ID          string  `json:"id"`
	Status      string  `json:"status"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
	ExpiresAt   *int64  `json:"expiresAt"`
}

// appServerResetOutcome is the answer to account/rateLimitResetCredit/consume.
// The server's outcome names are service's.
type appServerResetOutcome struct {
	Outcome service.LimitResetOutcome `json:"outcome"`
}

// limitResets reads the available resets from an account/rateLimits/read
// answer, or returns nil when it does not mention them.
func limitResets(raw json.RawMessage) *service.LimitResets {
	var answer appServerResets
	if json.Unmarshal(raw, &answer) != nil || answer.RateLimitResetCredits == nil {
		return nil
	}
	resets := &service.LimitResets{Available: max(0, answer.RateLimitResetCredits.AvailableCount)}
	for _, credit := range answer.RateLimitResetCredits.Credits {
		if credit.ID == "" || credit.Status != "available" {
			continue
		}
		item := service.LimitReset{ID: credit.ID}
		if credit.Title != nil {
			item.Title = *credit.Title
		}
		if credit.Description != nil {
			item.Description = *credit.Description
		}
		if credit.ExpiresAt != nil {
			item.ExpiresAt = *credit.ExpiresAt
		}
		resets.Items = append(resets.Items, item)
	}
	return resets
}
