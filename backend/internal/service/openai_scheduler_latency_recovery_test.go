package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestOpenAISchedulerLatencyRecoveryBypassesTopKOnce(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	now := time.Now()
	stats := newOpenAIAccountRuntimeStats()
	stats.now = func() time.Time { return now }
	cheap := upstreamCostTestAccount(1, UpstreamBillingProbeStatusOK, 0.04, now.Add(-time.Minute), time.Hour)
	fast := upstreamCostTestAccount(2, UpstreamBillingProbeStatusOK, 0.08, now.Add(-time.Minute), time.Hour)
	for _, account := range []*Account{cheap, fast} {
		account.Platform = PlatformDeepseek
		account.Status = StatusActive
		account.Schedulable = true
		account.Concurrency = 10
	}
	cache := &upstreamCostTrackingConcurrencyCache{loadMap: map[int64]*AccountLoadInfo{1: {AccountID: 1}, 2: {AccountID: 2}}}
	sticky := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:session": 2}}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 1
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights = config.GatewayOpenAIWSSchedulerScoreWeights{TTFT: 4, UpstreamCost: 8, SessionSticky: 1.5}
	svc := &OpenAIGatewayService{
		cfg: cfg, cache: sticky, concurrencyService: NewConcurrencyService(cache),
		accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{*cheap, *fast}},
	}
	scheduler := newDefaultOpenAIAccountScheduler(svc, stats)
	groupID := int64(1)
	req := OpenAIAccountScheduleRequest{Platform: PlatformDeepseek, GroupID: &groupID, SessionHash: "session", StickyWeighted: true, StickyAccountID: 2, UseUpstreamTokenCost: true}
	slowMs, fastMs, recoveredMs := 90000, 8000, 6000
	stats.report(1, true, &slowMs)
	stats.report(2, true, &fastMs)
	ctx := WithOpenAILatencyRecovery(context.Background())

	selectAccount := func(ctx context.Context, req OpenAIAccountScheduleRequest, want int64, recovery bool) *AccountSelectionResult {
		t.Helper()
		selection, _, err := scheduler.Select(ctx, req)
		require.NoError(t, err)
		require.NotNil(t, selection)
		require.Equal(t, want, selection.Account.ID)
		require.Equal(t, recovery, selection.IsLatencyRecoveryProbe())
		return selection
	}
	selectAccount(ctx, req, 2, false).ReleaseFunc()
	now = now.Add(openAILatencyRecoveryInterval)
	selectAccount(context.Background(), req, 2, false).ReleaseFunc()
	cheap.Schedulable = false
	svc.accountRepo = schedulerTestOpenAIAccountRepo{accounts: []Account{*cheap, *fast}}
	selectAccount(ctx, req, 2, false).ReleaseFunc()
	cheap.Schedulable = true
	svc.accountRepo = schedulerTestOpenAIAccountRepo{accounts: []Account{*cheap, *fast}}
	withoutCheap := req
	withoutCheap.ExcludedIDs = map[int64]struct{}{1: {}}
	selectAccount(ctx, withoutCheap, 2, false).ReleaseFunc()

	trial := selectAccount(ctx, req, 1, true)
	require.Equal(t, int64(2), sticky.sessionBindings["openai:session"])
	selectAccount(ctx, req, 2, false).ReleaseFunc()
	trial.FinishLatencyRecoveryProbe(ctx, &OpenAIForwardResult{FirstTokenMs: &recoveredMs}, nil)
	trial.ReleaseFunc()
	_, latency, _ := stats.snapshot(1)
	require.Equal(t, float64(recoveredMs), latency)
	require.Zero(t, stats.loadOrCreate(1).lastExtremeTTFTAt.Load())
	selectAccount(ctx, req, 1, false).ReleaseFunc()
}

func TestOpenAISchedulerLatencyRecoveryBackoffAndConcurrentClaim(t *testing.T) {
	now := time.Now()
	stats := newOpenAIAccountRuntimeStats()
	stats.now = func() time.Time { return now }
	slow, fast := 90000, 6000
	stats.report(1, false, &slow)
	ctx := context.Background()
	require.Nil(t, stats.claimLatencyRecovery(ctx, 1))
	now = now.Add(openAILatencyRecoveryInterval)

	claims := make(chan *openAILatencyRecoveryProbe, 20)
	var workers sync.WaitGroup
	for range 20 {
		workers.Go(func() {
			if probe := stats.claimLatencyRecovery(ctx, 1); probe != nil {
				claims <- probe
			}
		})
	}
	workers.Wait()
	require.Len(t, claims, 1)
	stat := stats.loadOrCreate(1)
	require.True(t, stat.recoveryInFlight)
	probe := <-claims
	probe.finish(nil, false, false)
	require.Equal(t, now.Add(4*time.Minute), stat.recoveryDue)
	require.Nil(t, stats.claimLatencyRecovery(ctx, 1))
	now = stat.recoveryDue
	probe = stats.claimLatencyRecovery(ctx, 1)
	require.NotNil(t, probe)
	now = now.Add(time.Second)
	stats.report(1, true, &slow)
	probe.finish(&fast, true, false)
	require.Equal(t, now.Add(4*time.Minute), stat.recoveryDue)
	_, latency, _ := stats.snapshot(1)
	require.Equal(t, float64(slow), latency)
}
