package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestOpenAISchedulerOutputTPSChangesTopCandidate(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 1
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights = config.GatewayOpenAIWSSchedulerScoreWeights{TTFT: 1, OutputTPS: 2}
	stats := newOpenAIAccountRuntimeStats()
	now := time.Now()
	stats.now = func() time.Time { return now }
	scheduler := &defaultOpenAIAccountScheduler{service: &OpenAIGatewayService{cfg: cfg}, stats: stats}
	accounts := []*Account{{ID: 1}, {ID: 2}}
	for i, firstToken := range []int{1000, 3000} {
		stats.report(accounts[i].ID, true, &firstToken)
	}
	stats.reportOutputTPS(openAIAccountModelKey{AccountID: 1, Model: "flash"}, 45)
	stats.reportOutputTPS(openAIAccountModelKey{AccountID: 2, Model: "flash"}, 180)
	stats.reportOutputTPS(openAIAccountModelKey{AccountID: 2, Model: "other"}, 20)

	req := OpenAIAccountScheduleRequest{RequestedModel: "Flash"}
	diagnostic := &SchedulerDiagnostic{}
	ctx := WithOpenAIOutputTPS(context.WithValue(context.Background(), schedulerDiagnosticKey{}, diagnostic))
	plan := scheduler.buildOpenAIAccountLoadPlan(ctx, req, accounts, nil)
	require.Equal(t, int64(2), plan.selectionOrder[0].account.ID)
	require.Len(t, diagnostic.Accounts, 2)
	require.Equal(t, 180.0, diagnostic.Accounts[1].OutputTPS)
	require.Positive(t, diagnostic.Accounts[1].Parts["output_tps"])

	plan = scheduler.buildOpenAIAccountLoadPlan(context.Background(), req, accounts, nil)
	require.Equal(t, int64(1), plan.selectionOrder[0].account.ID)

	cfg.Gateway.OpenAIWS.SchedulerScoreWeights.OutputTPS = 0
	plan = scheduler.buildOpenAIAccountLoadPlan(ctx, req, accounts, nil)
	require.Equal(t, int64(1), plan.selectionOrder[0].account.ID)

	now = now.Add(openAIOutputTPSMaxAge)
	require.Zero(t, stats.outputTPS(2, "flash", now).rate)
}

func TestOpenAISchedulerOutputTPSObservesCompletedText(t *testing.T) {
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	svc := &OpenAIGatewayService{rateLimitService: newOpenAIAdvancedSchedulerRateLimitService("true")}
	ctx := WithOpenAIOutputTPS(context.Background())
	firstToken := 2000
	result := &OpenAIForwardResult{Stream: true, FirstTokenMs: &firstToken, Duration: 6 * time.Second, Usage: OpenAIUsage{OutputTokens: 720}}
	svc.ObserveOpenAISchedulerOutputTPS(ctx, 1, "Flash", result, nil)
	require.NotNil(t, svc.openaiAccountStats)
	require.Equal(t, 180.0, svc.openaiAccountStats.outputTPS(1, "flash", time.Now()).rate)

	result.Usage.OutputTokens = 400
	svc.ObserveOpenAISchedulerOutputTPS(ctx, 1, "flash", result, errors.New("partial stream"))
	result.ClientDisconnect = true
	svc.ObserveOpenAISchedulerOutputTPS(ctx, 1, "flash", result, nil)
	result.ClientDisconnect = false
	result.Duration = 2500 * time.Millisecond
	svc.ObserveOpenAISchedulerOutputTPS(ctx, 1, "flash", result, nil)
	require.Equal(t, 180.0, svc.openaiAccountStats.outputTPS(1, "flash", time.Now()).rate)

	result.Duration = 6 * time.Second
	svc.ObserveOpenAISchedulerOutputTPS(ctx, 1, "flash", result, nil)
	require.InDelta(t, 164.0, svc.openaiAccountStats.outputTPS(1, "flash", time.Now()).rate, 1e-9)
}
