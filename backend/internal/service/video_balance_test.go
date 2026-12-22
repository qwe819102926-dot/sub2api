//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type videoBalanceCacheStub struct {
	balanceEligibilityCacheStub
}

func (s *videoBalanceCacheStub) GetSubscriptionCache(context.Context, int64, int64) (*SubscriptionCacheData, error) {
	return &SubscriptionCacheData{Status: SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func TestVideoBillingEligibilityExcludesBonus(t *testing.T) {
	for _, balance := range []float64{0, 0.005, 0.01, 1} {
		cache := &videoBalanceCacheStub{balanceEligibilityCacheStub: balanceEligibilityCacheStub{balance: balance}}
		repo := &bonusBalanceUserRepoStub{userRepoStub: &userRepoStub{user: &User{ID: 1}}, current: 100}
		cfg := &config.Config{}
		cfg.Billing.MinimumBalanceReserve = 0.01
		svc := NewBillingCacheService(cache, repo, nil, nil, nil, nil, cfg, nil)
		err := svc.CheckVideoBillingEligibility(context.Background(), &User{ID: 1}, nil, nil, nil, "")
		if balance < 0.01 {
			require.ErrorIs(t, err, ErrInsufficientBalance)
		} else {
			require.NoError(t, err)
		}
		require.NoError(t, svc.CheckBillingEligibility(context.Background(), &User{ID: 1}, nil, nil, nil, ""))
		// Active subscriptions keep working even without principal.
		require.NoError(t, svc.CheckVideoBillingEligibility(context.Background(), &User{ID: 1}, nil, &Group{ID: 2, SubscriptionType: SubscriptionTypeSubscription}, &UserSubscription{ID: 3}, ""))
		svc.Stop()
	}
}

func TestVideoCommandPreservesBillingFingerprint(t *testing.T) {
	p := &postUsageBillingParams{User: &User{ID: 1}, APIKey: &APIKey{ID: 2}, Account: &Account{ID: 3}, Cost: &CostBreakdown{ActualCost: 0.12}}
	usage := &UsageLog{Model: MuseVideoModel, BillingType: BillingTypeBalance}
	before := buildUsageBillingCommand("video-task", usage, p)
	usage.VideoCount = 1
	after := buildUsageBillingCommand("video-task", usage, p)
	require.Equal(t, 1, after.VideoCount)
	require.Equal(t, before.RequestFingerprint, after.RequestFingerprint)
	require.Equal(t, 0.12, after.BalanceCost)
}
