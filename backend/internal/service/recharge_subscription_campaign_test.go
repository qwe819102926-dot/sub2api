package service

import (
	"github.com/stretchr/testify/require"
	"math"
	"testing"
	"time"
)

func TestRechargeSubscriptionCampaignDatesAndValidation(t *testing.T) {
	cfg := RechargeSubscriptionCampaign{Title: "Activity", StartDate: "2026-12-01", EndDate: "2026-12-31", Threshold: 10, Currency: " cny ", RewardDays: 30}
	require.NoError(t, validateRechargeCampaign(&cfg))
	require.Equal(t, "CNY", cfg.Currency)
	start, end, err := rechargeCampaignBounds(cfg)
	require.NoError(t, err)
	require.Equal(t, "2026-11-30T16:00:00Z", start.UTC().Format(time.RFC3339))
	require.Equal(t, "2026-12-31T16:00:00Z", end.UTC().Format(time.RFC3339))
	cfg.StartDate = "2026-11-20"
	cfg.EndDate = "2027-01-10"
	require.NoError(t, validateRechargeCampaign(&cfg))
	cfg.Threshold = math.NaN()
	require.Error(t, validateRechargeCampaign(&cfg))
	cfg.Threshold = 10.001
	require.Error(t, validateRechargeCampaign(&cfg))
	cfg.Currency = "KWD"
	require.NoError(t, validateRechargeCampaign(&cfg))
	cfg.Currency = "JPY"
	require.Error(t, validateRechargeCampaign(&cfg))
	cfg.Threshold = 10
	cfg.EndDate = "2026-11-19"
	require.Error(t, validateRechargeCampaign(&cfg))
}
