package service

import (
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const MaxSubscriptionTokenLimit int64 = 9_007_199_254_740_991

func validateSubscriptionTokenLimits(limits ...*int64) error {
	for _, limit := range limits {
		if limit != nil && (*limit < -1 || *limit > MaxSubscriptionTokenLimit) {
			return infraerrors.BadRequest("INVALID_TOKEN_LIMIT", "token limit is outside the supported integer range")
		}
	}
	return nil
}

func normalizeTokenLimit(limit *int64) *int64 {
	if limit == nil || *limit <= 0 {
		return nil
	}
	return limit
}

func (g *Group) HasTokenLimits() bool {
	return g != nil && (normalizeTokenLimit(g.DailyTokenLimit) != nil || normalizeTokenLimit(g.WeeklyTokenLimit) != nil || normalizeTokenLimit(g.MonthlyTokenLimit) != nil)
}

func (s *UserSubscription) CheckTokenLimits(group *Group) error {
	if group == nil {
		return nil
	}
	if limit := normalizeTokenLimit(group.DailyTokenLimit); limit != nil && s.DailyTokenUsage >= *limit {
		return ErrDailyLimitExceeded
	}
	if limit := normalizeTokenLimit(group.WeeklyTokenLimit); limit != nil && s.WeeklyTokenUsage >= *limit {
		return ErrWeeklyLimitExceeded
	}
	if limit := normalizeTokenLimit(group.MonthlyTokenLimit); limit != nil && s.MonthlyTokenUsage >= *limit {
		return ErrMonthlyLimitExceeded
	}
	return nil
}

func (c *UsageBillingCommand) TotalTokens() int64 {
	return int64(max(c.InputTokens, 0)) + int64(max(c.OutputTokens, 0)) + int64(max(c.CacheCreationTokens, 0)) + int64(max(c.CacheReadTokens, 0))
}

type TokenWindowProgress struct {
	Limit      int64      `json:"limit"`
	Used       int64      `json:"used"`
	Remaining  int64      `json:"remaining"`
	Percentage float64    `json:"percentage"`
	ResetsAt   *time.Time `json:"resets_at,omitempty"`
}

func tokenWindowProgress(limit *int64, used int64, resetsAt *time.Time) *TokenWindowProgress {
	if normalizeTokenLimit(limit) == nil {
		return nil
	}
	remaining := *limit - used
	if remaining < 0 {
		remaining = 0
	}
	return &TokenWindowProgress{
		Limit:      *limit,
		Used:       used,
		Remaining:  remaining,
		Percentage: min(100, float64(used)/float64(*limit)*100),
		ResetsAt:   resetsAt,
	}
}
