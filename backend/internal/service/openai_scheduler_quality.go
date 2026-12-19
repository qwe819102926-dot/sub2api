package service

import (
	"math"
	"time"
)

const (
	openAISchedulerLatencyScaleMs   = 10000
	openAISchedulerSlowStartMs      = 20000
	openAISchedulerSlowFullMs       = 40000
	openAISchedulerExtremeLatencyMs = 60000
	openAISchedulerExtremeHalfLife  = 90 * time.Second
)

// Old observations lose half their influence every ten minutes. An account
// that stopped receiving traffic must not remain penalized indefinitely.
func openAISchedulerFreshness(observed int64, now time.Time) float64 {
	if observed <= 0 {
		return 0
	}
	age := now.Sub(time.Unix(0, observed))
	if age <= 0 {
		return 1
	}
	return math.Exp2(-float64(age) / float64(10*time.Minute))
}

func (s *openAIAccountRuntimeStats) latencyFactor(id int64, ms float64, now time.Time) float64 {
	if s == nil {
		return 0.5
	}
	v, ok := s.accounts.Load(id)
	if !ok {
		return 0.5
	}
	stat, ok := v.(*openAIAccountRuntimeStat)
	if !ok || stat == nil {
		return 0.5
	}
	// Use a fixed scale with room to distinguish ordinary text-model latency.
	// A sustained 20–40s delay progressively loses an additional latency-weight
	// worth of score. Keep it soft so a slow account can still serve as fallback.
	freshness := openAISchedulerFreshness(stat.lastTTFTAt.Load(), now)
	base := openAISchedulerLatencyScaleMs / (openAISchedulerLatencyScaleMs + math.Max(0, ms))
	slowPenalty := freshness * clamp01((ms-openAISchedulerSlowStartMs)/(openAISchedulerSlowFullMs-openAISchedulerSlowStartMs))
	// An extreme observation should matter immediately even in a busy pool where
	// subsequent fast requests quickly dilute the average. Its influence fades
	// much faster than the sustained-latency score.
	if observed := stat.lastExtremeTTFTAt.Load(); observed > 0 {
		age := math.Max(0, float64(now.Sub(time.Unix(0, observed))))
		recentPenalty := 0.75 * math.Exp2(-age/float64(openAISchedulerExtremeHalfLife))
		slowPenalty = math.Max(slowPenalty, recentPenalty)
	}
	return 0.5 + freshness*(base-0.5) - slowPenalty
}

// ScheduleFailureLatencyMs records a lower bound on first-output wait when an
// upstream fails before semantic output. Call only on an eligible failover
// path after checking client cancellation and whether output was committed.
func (e *UpstreamFailoverError) ScheduleFailureLatencyMs(elapsedMs int64) *int {
	if elapsedMs < openAISchedulerSlowStartMs || !e.ShouldReportAccountScheduleFailure() ||
		e.StatusCode < 500 || e.StatusCode >= 600 || e.IsCredentialFailure() ||
		e.RequestScopedTransient || e.Scope == GatewayFailureScopeRequest {
		return nil
	}
	ms := int(elapsedMs)
	return &ms
}

func (s *openAIAccountRuntimeStats) currentTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}
