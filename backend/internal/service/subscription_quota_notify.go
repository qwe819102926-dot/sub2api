package service

import (
	"context"
	"fmt"
	"log"
	"math"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

func (s *SubscriptionExpiryService) sendQuotaReminderIfDue(ctx context.Context, sub *UserSubscription) {
	if s.notificationEmailService == nil {
		return
	}
	now := time.Now()
	inputs := subscriptionQuotaReminderInputs(sub, now, notificationEmailDefaultLocale)
	if len(inputs) == 0 {
		return
	}
	// Avoid looking up recipient settings for every healthy subscription each minute.
	locale := s.notificationEmailService.ResolveRecipientLocale(ctx, sub.UserID, sub.User.Email)
	if locale != notificationEmailDefaultLocale {
		inputs = subscriptionQuotaReminderInputs(sub, now, locale)
	}
	for _, input := range inputs {
		if ctx.Err() != nil {
			return
		}
		if err := s.notificationEmailService.Send(ctx, input); err != nil {
			log.Printf("[SubscriptionQuota] Send reminder failed: subscription=%d user=%d err=%v", sub.ID, sub.UserID, err)
		}
	}
}

// Use the persisted window identity for delivery deduplication. Reading quota
// here never activates or resets a window, and elapsed windows are ignored using
// the same reset rules as billing (including the final non-renewing window).
func subscriptionQuotaReminderInputs(sub *UserSubscription, now time.Time, locale string) []NotificationEmailSendInput {
	if sub == nil || sub.User == nil || sub.Group == nil || sub.User.Email == "" ||
		!sub.User.IsActive() || !sub.Group.IsActive() || sub.DeletedAt != nil ||
		sub.Status != SubscriptionStatusActive || now.Before(sub.StartsAt) || !now.Before(sub.ExpiresAt) {
		return nil
	}
	group := sub.Group
	windows := []struct {
		period, labelEN, labelZH string
		start, reset             *time.Time
		stale                    bool
		usdLimit                 *float64
		usdUsed                  float64
		tokenLimit               *int64
		tokenUsed                int64
	}{
		{"daily", "Daily quota", "日额度", sub.DailyWindowStart, sub.DailyResetTime(), sub.canAutomaticallyResetDailyAt(now), group.DailyLimitUSD, sub.DailyUsageUSD, group.DailyTokenLimit, sub.DailyTokenUsage},
		{"weekly", "Weekly quota", "周额度", sub.WeeklyWindowStart, sub.WeeklyResetTime(), sub.canAutomaticallyResetWeeklyAt(now), group.WeeklyLimitUSD, sub.WeeklyUsageUSD, group.WeeklyTokenLimit, sub.WeeklyTokenUsage},
		{"monthly", "Monthly quota", "月额度", sub.MonthlyWindowStart, sub.MonthlyResetTime(), sub.canAutomaticallyResetMonthlyAt(now), group.MonthlyLimitUSD, sub.MonthlyUsageUSD, group.MonthlyTokenLimit, sub.MonthlyTokenUsage},
	}
	var inputs []NotificationEmailSendInput
	for _, window := range windows {
		if window.start == nil || window.stale || now.Before(*window.start) {
			continue
		}
		end := sub.ExpiresAt
		if window.reset != nil && window.reset.After(now) && window.reset.Before(end) {
			end = *window.reset
		}
		label := window.labelEN
		if locale == notificationEmailLocaleChinese {
			label = window.labelZH
		}
		add := func(unit, used, limit, remaining string, percent float64) {
			inputs = append(inputs, NotificationEmailSendInput{
				Event:          NotificationEmailEventSubscriptionQuotaLow,
				Locale:         locale,
				RecipientEmail: sub.User.Email,
				RecipientName:  firstNonEmpty(sub.User.Username, sub.User.Email),
				UserID:         sub.UserID,
				SourceType:     "user_subscription",
				SourceID:       strconv.FormatInt(sub.ID, 10),
				ReminderKey:    window.period + ":" + unit + ":" + window.start.UTC().Format(time.RFC3339Nano),
				Variables: map[string]string{
					"subscription_group": group.Name,
					"quota_period":       label,
					"quota_used":         used,
					"quota_limit":        limit,
					"quota_remaining":    remaining,
					"remaining_percent":  fmt.Sprintf("%.1f%%", percent),
					"reset_time":         end.In(timezone.Location()).Format("2006-01-02 15:04 MST"),
				},
			})
		}
		if limit := window.usdLimit; limit != nil && *limit > 0 && !math.IsInf(*limit, 0) &&
			!math.IsNaN(window.usdUsed) && !math.IsInf(window.usdUsed, 0) && window.usdUsed >= *limit*(0.9-1e-12) {
			remaining := math.Max(0, *limit-window.usdUsed)
			add("usd", fmt.Sprintf("$%.4f", window.usdUsed), fmt.Sprintf("$%.4f", *limit), fmt.Sprintf("$%.4f", remaining), remaining / *limit * 100)
		}
		if limit := normalizeTokenLimit(window.tokenLimit); limit != nil && window.tokenUsed >= *limit-*limit/10 {
			remaining := *limit - window.tokenUsed
			if remaining < 0 {
				remaining = 0
			}
			add("tokens", fmt.Sprintf("%d tokens", window.tokenUsed), fmt.Sprintf("%d tokens", *limit), fmt.Sprintf("%d tokens", remaining), float64(remaining)/float64(*limit)*100)
		}
	}
	return inputs
}
