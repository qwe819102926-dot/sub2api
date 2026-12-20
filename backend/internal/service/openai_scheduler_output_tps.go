package service

import (
	"context"
	"time"
)

const (
	openAIOutputTPSMinTokens = 200
	openAIOutputTPSMinMillis = 1000
	openAIOutputTPSReference = 100.0
	openAIOutputTPSMaxModels = 64
	openAIOutputTPSMaxAge    = 30 * time.Minute
)

type openAIOutputTPSKey struct{}

// WithOpenAIOutputTPS enables output-speed scoring for a streaming text request.
func WithOpenAIOutputTPS(ctx context.Context) context.Context {
	return context.WithValue(ctx, openAIOutputTPSKey{}, true)
}

type openAIOutputTPSSample struct {
	rate float64
	at   time.Time
}

func (s openAIOutputTPSSample) factor(now time.Time) float64 {
	if s.rate <= 0 {
		return 0
	}
	// Center the bounded score at 100 tok/s. Missing and stale data are neutral.
	return openAISchedulerFreshness(s.at.UnixNano(), now) * (s.rate/(s.rate+openAIOutputTPSReference) - 0.5)
}

// ObserveOpenAISchedulerOutputTPS records a completed stream using the same model
// name passed to the scheduler, before any account-specific mapping.
func (s *OpenAIGatewayService) ObserveOpenAISchedulerOutputTPS(ctx context.Context, accountID int64, model string, result *OpenAIForwardResult, forwardErr error) {
	if ctx.Value(openAIOutputTPSKey{}) != true || ctx.Err() != nil || forwardErr != nil ||
		result == nil || !result.Stream || result.ClientDisconnect || !result.SucceededForScheduling() ||
		result.FirstTokenMs == nil || *result.FirstTokenMs <= 0 || result.Usage.OutputTokens < openAIOutputTPSMinTokens ||
		result.ImageCount > 0 || result.Usage.ImageOutputTokens > 0 || result.VideoCount > 0 || result.AudioUsage != nil {
		return
	}
	generationMs := result.Duration.Milliseconds() - int64(*result.FirstTokenMs)
	if generationMs < openAIOutputTPSMinMillis || s.getOpenAIAccountScheduler(ctx) == nil {
		return
	}
	key, ok := openAIAccountModelTransientKey(accountID, model)
	if !ok {
		return
	}
	rate := float64(result.Usage.OutputTokens) * 1000 / float64(generationMs)
	s.openaiAccountStats.reportOutputTPS(key, rate)
}

func (s *openAIAccountRuntimeStats) reportOutputTPS(key openAIAccountModelKey, rate float64) {
	stat := s.loadOrCreate(key.AccountID)
	stat.outputTPSMu.Lock()
	defer stat.outputTPSMu.Unlock()
	now := s.currentTime()
	if stat.outputTPSByModel == nil {
		stat.outputTPSByModel = make(map[string]openAIOutputTPSSample)
	}
	if previous, ok := stat.outputTPSByModel[key.Model]; ok {
		if now.Sub(previous.at) < openAIOutputTPSMaxAge {
			const alpha = 0.2
			rate = alpha*rate + (1-alpha)*previous.rate
		}
	} else if len(stat.outputTPSByModel) >= openAIOutputTPSMaxModels {
		var oldestModel string
		var oldest time.Time
		for model, sample := range stat.outputTPSByModel {
			if oldestModel == "" || sample.at.Before(oldest) {
				oldestModel, oldest = model, sample.at
			}
		}
		delete(stat.outputTPSByModel, oldestModel)
	}
	stat.outputTPSByModel[key.Model] = openAIOutputTPSSample{rate: rate, at: now}
}

func (s *openAIAccountRuntimeStats) outputTPS(accountID int64, model string, now time.Time) openAIOutputTPSSample {
	if s == nil {
		return openAIOutputTPSSample{}
	}
	value, _ := s.accounts.Load(accountID)
	stat, ok := value.(*openAIAccountRuntimeStat)
	if !ok || stat == nil {
		return openAIOutputTPSSample{}
	}
	stat.outputTPSMu.Lock()
	sample := stat.outputTPSByModel[model]
	stat.outputTPSMu.Unlock()
	if now.Sub(sample.at) >= openAIOutputTPSMaxAge {
		return openAIOutputTPSSample{}
	}
	return sample
}
