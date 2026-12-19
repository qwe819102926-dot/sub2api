package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestOpenAISchedulerQualityAgesOut(t *testing.T) {
	s := newOpenAIAccountRuntimeStats()
	slow := 20000
	s.report(1, false, &slow)
	now := time.Now()
	fresh := s.latencyFactor(1, float64(slow), now)
	require.Less(t, fresh, 0.5)
	s.loadOrCreate(1).lastResultAt.Store(now.Add(-time.Hour).UnixNano())
	s.loadOrCreate(1).lastTTFTAt.Store(now.Add(-time.Hour).UnixNano())
	require.Greater(t, s.latencyFactor(1, float64(slow), now), fresh)
	rate, _, _ := s.snapshot(1)
	require.Less(t, rate, 0.01)
	require.InDelta(t, 0.5, s.latencyFactor(1, float64(slow), now), 0.01)
}

func TestOpenAISchedulerStickyDoesNotOverrideScoreOrder(t *testing.T) {
	scheduler := &defaultOpenAIAccountScheduler{}
	req := OpenAIAccountScheduleRequest{StickyWeighted: true, StickyAccountID: 1}
	plan := openAIAccountLoadPlan{topK: 2, candidates: []openAIAccountCandidateScore{
		{account: &Account{ID: 1}, score: 0}, {account: &Account{ID: 2}, score: 1000},
	}}
	wins := 0
	for i := 0; i < 100; i++ {
		req.SessionHash = string(rune(i + 100))
		order := scheduler.buildOpenAISelectionOrder(req, plan)
		if order[0].account.ID == 2 {
			wins++
		}
	}
	require.Greater(t, wins, 90)
}

func TestOpenAISchedulerQualityCombinedRanking(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer resetOpenAIAdvancedSchedulerSettingCacheForTest()
	now := time.Now()
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 1
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights.UpstreamCost = 12
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights.TTFT = 3
	stats := newOpenAIAccountRuntimeStats()
	scheduler := &defaultOpenAIAccountScheduler{service: &OpenAIGatewayService{cfg: cfg}, stats: stats}
	accounts := []*Account{
		upstreamCostTestAccount(1, UpstreamBillingProbeStatusOK, 0.02, now.Add(-time.Minute), 30*time.Minute),
		upstreamCostTestAccount(2, UpstreamBillingProbeStatusOK, 0.035, now.Add(-time.Minute), 30*time.Minute),
	}
	fast, slow := 1000, 20000
	stats.report(1, true, &fast)
	stats.report(2, true, &slow)
	req := OpenAIAccountScheduleRequest{UseUpstreamTokenCost: true}
	plan := scheduler.buildOpenAIAccountLoadPlan(context.Background(), req, accounts, nil)
	require.Greater(t, plan.candidates[0].score, plan.candidates[1].score)
	require.Equal(t, int64(1), plan.selectionOrder[0].account.ID)
	// With identical prices, faster accounts still rank higher.
	accounts[1] = upstreamCostTestAccount(2, UpstreamBillingProbeStatusOK, 0.02, now.Add(-time.Minute), 30*time.Minute)
	plan = scheduler.buildOpenAIAccountLoadPlan(context.Background(), OpenAIAccountScheduleRequest{}, accounts, nil)
	require.Greater(t, plan.candidates[0].score, plan.candidates[1].score)
}

func TestOpenAISchedulerSevereLatencyOutweighsCostAndSticky(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	now := time.Now()
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 1
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights = config.GatewayOpenAIWSSchedulerScoreWeights{
		Priority: 1, Load: 1, Queue: 1, ErrorRate: 2, TTFT: 4, UpstreamCost: 8, SessionSticky: 1.5,
	}
	accounts := []*Account{
		upstreamCostTestAccount(1, UpstreamBillingProbeStatusOK, 0.04, now.Add(-time.Minute), 30*time.Minute),
		upstreamCostTestAccount(2, UpstreamBillingProbeStatusOK, 0.08, now.Add(-time.Minute), 30*time.Minute),
	}
	req := OpenAIAccountScheduleRequest{UseUpstreamTokenCost: true, StickyWeighted: true, StickyAccountID: 1}
	for _, tc := range []struct {
		name                 string
		cheapMs, expensiveMs int
		want                 int64
	}{
		{name: "similar latency favors lower cost", cheapMs: 9000, expensiveMs: 8000, want: 1},
		{name: "sustained slow upstream loses", cheapMs: 33000, expensiveMs: 8000, want: 2},
		{name: "extreme slow upstream loses", cheapMs: 99000, expensiveMs: 9000, want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stats := newOpenAIAccountRuntimeStats()
			stats.report(1, true, &tc.cheapMs)
			stats.report(2, true, &tc.expensiveMs)
			scheduler := &defaultOpenAIAccountScheduler{service: &OpenAIGatewayService{cfg: cfg}, stats: stats}
			plan := scheduler.buildOpenAIAccountLoadPlan(context.Background(), req, accounts, nil)
			require.Len(t, plan.selectionOrder, 2)
			require.Equal(t, tc.want, plan.selectionOrder[0].account.ID)
			require.NotEqual(t, tc.want, plan.selectionOrder[1].account.ID, "retain the other account as fallback")
		})
	}
}

func TestOpenAISchedulerExtremeLatencyRecovers(t *testing.T) {
	now := time.Now()
	s := newOpenAIAccountRuntimeStats()
	s.now = func() time.Time { return now }
	fast, extreme := 8000, 90000
	s.report(1, true, &fast)
	before := s.latencyFactor(1, float64(fast), now)
	s.report(1, false, &extreme)
	// Even many immediately completed fast concurrent requests cannot hide a
	// recent extreme wait. The short additional penalty then decays on its own.
	for i := 0; i < 30; i++ {
		s.report(1, true, &fast)
	}
	_, ttft, _ := s.snapshot(1)
	require.InDelta(t, float64(fast), ttft, 100)
	require.Less(t, s.latencyFactor(1, ttft, now), before-0.7)
	now = now.Add(10 * time.Minute)
	s.report(1, true, &fast)
	_, ttft, _ = s.snapshot(1)
	require.InDelta(t, before, s.latencyFactor(1, ttft, now), 0.015)
}

func TestOpenAIScheduleFailureLatencyMs(t *testing.T) {
	for _, tc := range []struct {
		name      string
		err       *UpstreamFailoverError
		elapsedMs int64
		want      bool
	}{
		{name: "slow upstream 502", err: &UpstreamFailoverError{StatusCode: 502}, elapsedMs: 92000, want: true},
		{name: "first output timeout", err: &UpstreamFailoverError{StatusCode: 504}, elapsedMs: 60000, want: true},
		{name: "fast upstream error", err: &UpstreamFailoverError{StatusCode: 502}, elapsedMs: 100},
		{name: "client error", err: &UpstreamFailoverError{StatusCode: 400}, elapsedMs: 90000},
		{name: "request scoped", err: &UpstreamFailoverError{StatusCode: 502, Scope: GatewayFailureScopeRequest}, elapsedMs: 90000},
		{name: "request scoped transient", err: &UpstreamFailoverError{StatusCode: 502, RequestScopedTransient: true}, elapsedMs: 90000},
		{name: "credential failure", err: &UpstreamFailoverError{StatusCode: 502, Stage: GatewayFailureStageAccountAuth, Scope: GatewayFailureScopeAccount}, elapsedMs: 90000},
		{name: "nil failure", elapsedMs: 90000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observed := tc.err.ScheduleFailureLatencyMs(tc.elapsedMs)
			if tc.want {
				require.NotNil(t, observed)
				require.Equal(t, int(tc.elapsedMs), *observed)
			} else {
				require.Nil(t, observed)
			}
		})
	}
}
