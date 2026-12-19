package service

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"
)

const (
	openAILatencyRecoveryInterval   = 2 * time.Minute
	openAILatencyRecoveryMaxBackoff = 15 * time.Minute
)

type openAILatencyRecoveryKey struct{}

// WithOpenAILatencyRecovery opts a streaming text request into recovery trials.
func WithOpenAILatencyRecovery(ctx context.Context) context.Context {
	return context.WithValue(ctx, openAILatencyRecoveryKey{}, true)
}

// observeLatencyRecovery is called with recoveryMu held.
func (stat *openAIAccountRuntimeStat) observeLatencyRecovery(now time.Time, success bool, sample int, average float64) {
	if sample >= openAISchedulerExtremeLatencyMs || (sample >= openAISchedulerSlowStartMs && average > openAISchedulerSlowStartMs) {
		stat.lastSlowAt = now
		if stat.recoveryDue.IsZero() {
			stat.recoveryDue = now.Add(openAILatencyRecoveryInterval)
			stat.recoveryBackoff = openAILatencyRecoveryInterval
		}
		return
	}
	if success && sample < openAISchedulerSlowStartMs && average <= openAISchedulerSlowStartMs &&
		!stat.recoveryInFlight && now.Sub(stat.lastSlowAt) >= openAILatencyRecoveryInterval {
		stat.recoveryDue = time.Time{}
		stat.recoveryBackoff = 0
	}
}

func (s *defaultOpenAIAccountScheduler) latencyRecoveryCandidate(ctx context.Context, req OpenAIAccountScheduleRequest, plan openAIAccountLoadPlan) (openAIAccountCandidateScore, bool) {
	var best openAIAccountCandidateScore
	var bestDue time.Time
	if ctx.Value(openAILatencyRecoveryKey{}) != true || s.stats == nil || len(plan.candidates) < 2 ||
		len(req.ExcludedIDs) > 0 || req.RequireCompact || req.PreviousResponseID != "" || req.PreserveStickyBinding || req.GuardianParentAccountID > 0 ||
		len(plan.selectionOrder) == 0 || s.service.openAIWSSchedulerWeightsForRequest(ctx).TTFT <= 0 {
		return best, false
	}
	now := s.stats.currentTime()
	for _, candidate := range plan.candidates {
		// Regular traffic already refreshes the primary candidate's score.
		if candidate.account.ID == plan.selectionOrder[0].account.ID || !candidate.account.IsSchedulable() ||
			!candidate.loadKnown || candidate.loadInfo.WaitingCount > 0 || candidate.loadInfo.LoadRate >= 80 {
			continue
		}
		value, _ := s.stats.accounts.Load(candidate.account.ID)
		stat, ok := value.(*openAIAccountRuntimeStat)
		if !ok || stat == nil {
			continue
		}
		stat.recoveryMu.Lock()
		due := stat.recoveryDue
		ready := !stat.recoveryInFlight && !due.IsZero() && !now.Before(due)
		stat.recoveryMu.Unlock()
		if ready && (bestDue.IsZero() || due.Before(bestDue)) {
			best, bestDue = candidate, due
		}
	}
	best.recoveryProbe = !bestDue.IsZero()
	return best, best.recoveryProbe
}

type openAILatencyRecoveryProbe struct {
	stats     *openAIAccountRuntimeStats
	accountID int64
	stat      *openAIAccountRuntimeStat
	startedAt time.Time
	once      sync.Once
}

func (s *openAIAccountRuntimeStats) claimLatencyRecovery(ctx context.Context, accountID int64) *openAILatencyRecoveryProbe {
	if ctx.Err() != nil {
		return nil
	}
	value, _ := s.accounts.Load(accountID)
	stat, ok := value.(*openAIAccountRuntimeStat)
	if !ok || stat == nil {
		return nil
	}
	stat.recoveryMu.Lock()
	defer stat.recoveryMu.Unlock()
	now := s.currentTime()
	if stat.recoveryInFlight || stat.recoveryDue.IsZero() || now.Before(stat.recoveryDue) {
		return nil
	}
	stat.recoveryInFlight = true
	return &openAILatencyRecoveryProbe{stats: s, accountID: accountID, stat: stat, startedAt: now}
}

// IsLatencyRecoveryProbe reports whether the request is an account recovery trial.
func (r *AccountSelectionResult) IsLatencyRecoveryProbe() bool {
	return r != nil && r.latencyRecovery != nil
}

// FinishLatencyRecoveryProbe records the forwarding result before the slot is released.
func (r *AccountSelectionResult) FinishLatencyRecoveryProbe(ctx context.Context, result *OpenAIForwardResult, err error) {
	if !r.IsLatencyRecoveryProbe() {
		return
	}
	var firstTokenMs *int
	if result != nil {
		firstTokenMs = result.FirstTokenMs
	}
	r.latencyRecovery.finish(firstTokenMs, err == nil && result != nil && result.SucceededForScheduling(), ctx.Err() != nil || (result != nil && result.ClientDisconnect))
}

func (p *openAILatencyRecoveryProbe) finish(firstTokenMs *int, success, canceled bool) {
	p.once.Do(func() {
		stat := p.stat
		stat.recoveryMu.Lock()
		now := p.stats.currentTime()
		stat.recoveryInFlight = false
		outcome := "inconclusive"
		if success && firstTokenMs != nil && *firstTokenMs >= 0 && *firstTokenMs < openAISchedulerSlowStartMs &&
			!canceled && !stat.lastSlowAt.After(p.startedAt) {
			stat.ttftEWMABits.Store(math.Float64bits(float64(*firstTokenMs)))
			stat.lastTTFTAt.Store(now.UnixNano())
			stat.lastExtremeTTFTAt.Store(0)
			// Keep recent error history in the score. A fast success updates latency,
			// while repeated successful traffic reduces the error EWMA normally.
			stat.recoveryDue = time.Time{}
			stat.recoveryBackoff = 0
			outcome = "recovered"
		} else {
			if !canceled && (!success || (firstTokenMs != nil && *firstTokenMs >= openAISchedulerSlowStartMs)) {
				stat.recoveryBackoff = min(2*stat.recoveryBackoff, openAILatencyRecoveryMaxBackoff)
				outcome = "failed"
			}
			stat.recoveryDue = now.Add(stat.recoveryBackoff)
		}
		retryAt := stat.recoveryDue
		stat.recoveryMu.Unlock()
		var observed any
		if firstTokenMs != nil {
			observed = *firstTokenMs
		}
		slog.Info("scheduler_latency_recovery_probe", "account_id", p.accountID, "outcome", outcome, "first_token_ms", observed, "next_probe_at", retryAt)
	})
}
