package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type tokenQuotaSubscriptionRepo struct {
	UserSubscriptionRepository
	sub    *UserSubscription
	err    error
	tokens int64
}

func (r *tokenQuotaSubscriptionRepo) GetActiveByUserIDAndGroupID(context.Context, int64, int64) (*UserSubscription, error) {
	return r.sub, r.err
}

func (r *tokenQuotaSubscriptionRepo) IncrementUsage(_ context.Context, _ int64, _ float64, tokens ...int64) error {
	if len(tokens) > 0 {
		r.tokens += tokens[0]
	}
	return nil
}

func TestSubscriptionTokenLimits_BoundaryAndIndependentWindows(t *testing.T) {
	limit := int64(100)
	for _, test := range []struct {
		name     string
		group    Group
		setUsage func(*UserSubscription, int64)
		want     error
	}{
		{"daily", Group{DailyTokenLimit: &limit}, func(sub *UserSubscription, used int64) { sub.DailyTokenUsage = used }, ErrDailyLimitExceeded},
		{"weekly", Group{WeeklyTokenLimit: &limit}, func(sub *UserSubscription, used int64) { sub.WeeklyTokenUsage = used }, ErrWeeklyLimitExceeded},
		{"monthly", Group{MonthlyTokenLimit: &limit}, func(sub *UserSubscription, used int64) { sub.MonthlyTokenUsage = used }, ErrMonthlyLimitExceeded},
	} {
		t.Run(test.name, func(t *testing.T) {
			sub := &UserSubscription{}
			require.True(t, test.group.HasTokenLimits())
			test.setUsage(sub, 99)
			require.NoError(t, sub.CheckTokenLimits(&test.group))
			test.setUsage(sub, 100)
			require.ErrorIs(t, sub.CheckTokenLimits(&test.group), test.want)
			test.setUsage(sub, 120)
			require.ErrorIs(t, sub.CheckTokenLimits(&test.group), test.want)
		})
	}
	zero := int64(0)
	require.False(t, (&Group{DailyTokenLimit: &zero}).HasTokenLimits())
	require.NoError(t, (&UserSubscription{DailyTokenUsage: 1000}).CheckTokenLimits(&Group{}))
}

func TestSubscriptionTokenLimits_CombineWithMoneyAndReset(t *testing.T) {
	now := time.Now()
	previous := now.Add(-48 * time.Hour)
	limit := int64(100)
	moneyLimit := 10.0
	group := &Group{DailyTokenLimit: &limit, WeeklyTokenLimit: &limit, DailyLimitUSD: &moneyLimit}
	svc := &SubscriptionService{now: func() time.Time { return now }}
	sub := &UserSubscription{Status: SubscriptionStatusActive, StartsAt: previous, ExpiresAt: now.Add(30 * 24 * time.Hour), DailyWindowStart: &previous, WeeklyWindowStart: &now, DailyTokenUsage: 120, WeeklyTokenUsage: 99}
	needsMaintenance, err := svc.ValidateAndCheckLimits(sub, group)
	require.NoError(t, err)
	require.True(t, needsMaintenance)
	require.Zero(t, sub.DailyTokenUsage)
	require.Equal(t, int64(99), sub.WeeklyTokenUsage)
	sub.DailyUsageUSD = 11
	require.ErrorIs(t, svc.CheckUsageLimits(context.Background(), sub, group, 0), ErrDailyLimitExceeded)
	sub.DailyUsageUSD = 0
	sub.WeeklyTokenUsage = 100
	require.ErrorIs(t, svc.CheckUsageLimits(context.Background(), sub, group, 0), ErrWeeklyLimitExceeded)
	renewed := renewedSubscriptionTerm(sub, "", now, now.Add(30*24*time.Hour))
	require.Zero(t, renewed.DailyTokenUsage)
	require.Zero(t, renewed.WeeklyTokenUsage)
	require.Zero(t, renewed.MonthlyTokenUsage)
}

func TestSubscriptionTokenLimits_EligibilityReadsCommittedUsage(t *testing.T) {
	limit := int64(100)
	group := &Group{ID: 2, DailyTokenLimit: &limit}
	repo := &tokenQuotaSubscriptionRepo{sub: &UserSubscription{DailyTokenUsage: 100}}
	svc := &BillingCacheService{subRepo: repo}
	require.ErrorIs(t, svc.checkSubscriptionEligibility(context.Background(), 1, group, &UserSubscription{}), ErrDailyLimitExceeded)
	repo.err = errors.New("database offline")
	require.ErrorIs(t, svc.checkSubscriptionEligibility(context.Background(), 1, group, &UserSubscription{}), ErrBillingServiceUnavailable)
}

func TestSubscriptionTokenLimits_FreeBillingAndCacheTokens(t *testing.T) {
	usage := &UsageLog{InputTokens: 10, OutputTokens: 20, CacheCreationTokens: 30, CacheReadTokens: 40}
	params := &postUsageBillingParams{Cost: &CostBreakdown{}, User: &User{ID: 1}, APIKey: &APIKey{ID: 2}, Account: &Account{ID: 3}, Subscription: &UserSubscription{ID: 4}, IsSubscriptionBill: true}
	cmd := buildUsageBillingCommand("free-token-request", usage, params)
	require.NotNil(t, cmd.SubscriptionID)
	require.Equal(t, int64(100), cmd.TotalTokens())
	require.Zero(t, cmd.SubscriptionCost)
	repo := &tokenQuotaSubscriptionRepo{}
	applied, err := applyUsageBilling(context.Background(), "free-token-request", usage, params, &billingDeps{userSubRepo: repo}, nil)
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, int64(100), repo.tokens)
	params.IsSubscriptionBill = false
	usage.SubscriptionID = &params.Subscription.ID
	require.Nil(t, buildUsageBillingCommand("standard", usage, params).SubscriptionID)
}

func TestSubscriptionTokenProgress_ReportsTokenOnlyAndOverage(t *testing.T) {
	limit := int64(100)
	progress := (&SubscriptionService{}).calculateProgress(&UserSubscription{DailyTokenUsage: 120}, &Group{DailyTokenLimit: &limit})
	require.Nil(t, progress.Daily)
	require.NotNil(t, progress.DailyTokens)
	require.Equal(t, int64(120), progress.DailyTokens.Used)
	require.Zero(t, progress.DailyTokens.Remaining)
	require.Equal(t, 100.0, progress.DailyTokens.Percentage)
}

func TestSubscriptionTokenLimits_AuthSnapshotRoundtrip(t *testing.T) {
	daily, weekly, monthly := int64(100), int64(1000), int64(10000)
	key := &APIKey{ID: 2, UserID: 1, Key: "token-test", User: &User{ID: 1, Status: StatusActive}, Group: &Group{ID: 3, DailyTokenLimit: &daily, WeeklyTokenLimit: &weekly, MonthlyTokenLimit: &monthly}}
	svc := &APIKeyService{}
	entry := &APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), key)}
	payload, err := json.Marshal(entry)
	require.NoError(t, err)
	var cached APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &cached))
	restored, used, err := svc.applyAuthCacheEntry(key.Key, &cached)
	require.NoError(t, err)
	require.True(t, used)
	require.Equal(t, &daily, restored.Group.DailyTokenLimit)
	require.Equal(t, &weekly, restored.Group.WeeklyTokenLimit)
	require.Equal(t, &monthly, restored.Group.MonthlyTokenLimit)
}
