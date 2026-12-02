package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

func quotaReminderFixture(now time.Time) *UserSubscription {
	start := timezone.StartOfDay(now)
	limit := 100.0
	return &UserSubscription{
		ID: 123, UserID: 42, Status: SubscriptionStatusActive,
		StartsAt: start, ExpiresAt: start.AddDate(0, 0, 60),
		DailyWindowStart: &start, WeeklyWindowStart: &start, MonthlyWindowStart: &start,
		DailyUsageUSD: 90,
		User:          &User{ID: 42, Email: "user@example.com", Username: "User", Status: StatusActive},
		Group:         &Group{Name: "Codex", Status: StatusActive, DailyLimitUSD: &limit},
	}
}

func TestSubscriptionQuotaReminderThresholds(t *testing.T) {
	now := timezone.StartOfDay(time.Now()).Add(12 * time.Hour)
	for _, tc := range []struct {
		name string
		edit func(*UserSubscription)
		want int
	}{
		{"above ten percent", func(s *UserSubscription) { s.DailyUsageUSD = 89.999 }, 0},
		{"exactly ten percent", func(s *UserSubscription) {}, 1},
		{"fractional USD boundary", func(s *UserSubscription) { limit := 0.1; s.Group.DailyLimitUSD = &limit; s.DailyUsageUSD = 0.09 }, 1},
		{"exhausted", func(s *UserSubscription) { s.DailyUsageUSD = 105 }, 1},
		{"unlimited", func(s *UserSubscription) { s.Group.DailyLimitUSD = nil }, 0},
		{"invalid usage", func(s *UserSubscription) { s.DailyUsageUSD = math.Inf(1) }, 0},
		{"expired", func(s *UserSubscription) { s.ExpiresAt = now }, 0},
		{"future", func(s *UserSubscription) { s.StartsAt = now.Add(time.Hour) }, 0},
		{"inactive", func(s *UserSubscription) { s.Status = "expired" }, 0},
		{"deleted", func(s *UserSubscription) { s.DeletedAt = &now }, 0},
		{"disabled user", func(s *UserSubscription) { s.User.Status = "disabled" }, 0},
		{"missing email", func(s *UserSubscription) { s.User.Email = "" }, 0},
		{"missing group", func(s *UserSubscription) { s.Group = nil }, 0},
		{"unactivated", func(s *UserSubscription) { s.DailyWindowStart = nil }, 0},
		{"elapsed daily window", func(s *UserSubscription) { start := now.Add(-48 * time.Hour); s.DailyWindowStart = &start }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sub := quotaReminderFixture(now)
			tc.edit(sub)
			inputs := subscriptionQuotaReminderInputs(sub, now, "zh")
			require.Len(t, inputs, tc.want)
			if tc.want > 0 {
				require.Equal(t, NotificationEmailEventSubscriptionQuotaLow, inputs[0].Event)
				require.Equal(t, "日额度", inputs[0].Variables["quota_period"])
				if tc.name == "exhausted" {
					require.Equal(t, "$0.0000", inputs[0].Variables["quota_remaining"])
					require.Equal(t, "0.0%", inputs[0].Variables["remaining_percent"])
				}
			}
		})
	}
}

func TestSubscriptionQuotaReminderAllWindowsAndUnits(t *testing.T) {
	now := timezone.StartOfDay(time.Now()).Add(12 * time.Hour)
	sub := quotaReminderFixture(now)
	limit := int64(1000)
	sub.Group.WeeklyLimitUSD, sub.Group.MonthlyLimitUSD = sub.Group.DailyLimitUSD, sub.Group.DailyLimitUSD
	sub.Group.DailyTokenLimit, sub.Group.WeeklyTokenLimit, sub.Group.MonthlyTokenLimit = &limit, &limit, &limit
	sub.WeeklyUsageUSD, sub.MonthlyUsageUSD = 95, 100
	sub.DailyTokenUsage, sub.WeeklyTokenUsage, sub.MonthlyTokenUsage = 900, 950, 1100
	inputs := subscriptionQuotaReminderInputs(sub, now, "en")
	require.Len(t, inputs, 6)
	keys := map[string]bool{}
	for _, input := range inputs {
		require.False(t, keys[input.ReminderKey])
		keys[input.ReminderKey] = true
	}
	require.Equal(t, "100 tokens", inputs[1].Variables["quota_remaining"])
	require.Equal(t, "10.0%", inputs[1].Variables["remaining_percent"])
	require.Equal(t, "Monthly quota", inputs[5].Variables["quota_period"])
	require.Equal(t, "0 tokens", inputs[5].Variables["quota_remaining"])
	// Integer boundary: 1 of 11 tokens is <=10%; 2 of 11 is >10%.
	sub.Group.DailyLimitUSD = nil
	limit = 11
	sub.DailyTokenUsage = 9
	require.Len(t, subscriptionQuotaReminderInputs(sub, now, "en"), 4)
	sub.DailyTokenUsage = 10
	require.Len(t, subscriptionQuotaReminderInputs(sub, now, "en"), 5)
}

func TestSubscriptionQuotaReminderWindowResetsAndExpiry(t *testing.T) {
	now := timezone.StartOfDay(time.Now()).Add(12 * time.Hour)
	sub := quotaReminderFixture(now)
	sub.Group.DailyLimitUSD = nil
	limit := 100.0
	sub.Group.WeeklyLimitUSD, sub.Group.MonthlyLimitUSD = &limit, &limit
	sub.WeeklyUsageUSD, sub.MonthlyUsageUSD = 90, 90
	old := now.Add(-31 * 24 * time.Hour)
	sub.WeeklyWindowStart, sub.MonthlyWindowStart = &old, &old
	require.Empty(t, subscriptionQuotaReminderInputs(sub, now, "en"), "elapsed windows must not notify before the next request resets them")
	// Final partial window never resets before expiry; its usage remains valid.
	sub.ExpiresAt = now.Add(time.Hour)
	// Anchors whose next reset is after expiry are not eligible for renewal.
	weekly := now.Add(-6 * 24 * time.Hour)
	monthly := now.Add(-29 * 24 * time.Hour)
	sub.WeeklyWindowStart, sub.MonthlyWindowStart = &weekly, &monthly
	inputs := subscriptionQuotaReminderInputs(sub, now, "en")
	require.Len(t, inputs, 2)
	require.Equal(t, sub.ExpiresAt.In(timezone.Location()).Format("2006-01-02 15:04 MST"), inputs[0].Variables["reset_time"])
	// One-day packages keep a single quota across midnight.
	sub = quotaReminderFixture(now)
	start := now.Add(-18 * time.Hour)
	sub.StartsAt, sub.ExpiresAt, sub.DailyWindowStart = start, start.Add(24*time.Hour), &start
	require.Len(t, subscriptionQuotaReminderInputs(sub, now, "en"), 1)
}

type subscriptionQuotaScanRepo struct {
	subscriptionExpiryRepoStub
	subs []UserSubscription
}

func (r *subscriptionQuotaScanRepo) List(_ context.Context, params pagination.PaginationParams, _, _ *int64, _, _, _, _ string) ([]UserSubscription, *pagination.PaginationResult, error) {
	r.listCalls++
	return r.subs, &pagination.PaginationResult{Page: params.Page, Pages: 1}, nil
}

func TestSubscriptionQuotaReminderScanDeliveryDedupResetAndUnsubscribe(t *testing.T) {
	ctx := context.Background()
	settings := newNotificationEmailMemorySettingRepo()
	smtp := startNotificationEmailTestSMTPServer(t)
	require.NoError(t, settings.SetMultiple(ctx, smtp.settings()))
	require.NoError(t, settings.Set(ctx, SettingKeySubscriptionExpiryNotifyEnabled, "false"))
	now := time.Now()
	sub := quotaReminderFixture(now)
	repo := &subscriptionQuotaScanRepo{subs: []UserSubscription{*sub}}
	svc := NewSubscriptionExpiryService(repo, time.Minute)
	svc.SetSettingRepository(settings)
	mailSvc := NewNotificationEmailService(settings, NewEmailService(settings, nil))
	mailSvc.RememberRecipientLocale(ctx, sub.UserID, sub.User.Email, "zh")
	svc.SetNotificationEmailService(mailSvc)
	svc.SetLeaderLock(&fakeLeaderLockCache{}, nil)
	svc.runOnce()
	require.Equal(t, int64(1), smtp.messageCount())
	body := smtp.lastMessageBody(t)
	require.Contains(t, body, "订阅额度不足提醒")
	require.Contains(t, body, "10.0%")
	require.Contains(t, body, "$10.0000")
	require.Contains(t, body, "退订")
	svc.runOnce()
	require.Equal(t, int64(1), smtp.messageCount(), "repeated scans must not resend")
	// Recreating the service must retain the persisted delivery identity.
	restarted := NewSubscriptionExpiryService(repo, time.Minute)
	restarted.SetSettingRepository(settings)
	restarted.SetNotificationEmailService(mailSvc)
	restarted.runOnce()
	require.Equal(t, int64(1), smtp.messageCount())
	reset := now.Add(-time.Second)
	repo.subs[0].DailyWindowStart = &reset
	svc.runOnce()
	require.Equal(t, int64(2), smtp.messageCount(), "manual reset creates a new quota window")
	token, err := mailSvc.createUnsubscribeToken(ctx, sub.User.Email, NotificationEmailEventSubscriptionQuotaLow)
	require.NoError(t, err)
	_, err = mailSvc.Unsubscribe(ctx, token)
	require.NoError(t, err)
	reset = reset.Add(-time.Second)
	repo.subs[0].DailyWindowStart = &reset
	svc.runOnce()
	require.Equal(t, int64(2), smtp.messageCount(), "unsubscribe suppresses later windows")
	require.NoError(t, settings.Set(ctx, SettingKeySubscriptionQuotaNotifyEnabled, "false"))
	calls := repo.listCalls
	svc.runOnce()
	require.Equal(t, calls, repo.listCalls, "both switches disabled must skip scanning")
}

func TestSubscriptionQuotaReminderOfficialTemplatesPreview(t *testing.T) {
	svc := NewNotificationEmailService(newNotificationEmailMemorySettingRepo(), nil)
	for _, locale := range []string{"en", "zh"} {
		preview, err := svc.PreviewTemplate(context.Background(), NotificationEmailPreviewInput{Event: NotificationEmailEventSubscriptionQuotaLow, Locale: locale})
		require.NoError(t, err)
		require.Contains(t, preview.Subject, "10.0%")
		require.Contains(t, preview.HTML, "$10.0000")
		require.NotContains(t, preview.HTML, "{{")
	}
}
