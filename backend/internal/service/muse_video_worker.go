package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

func ProvideMuseVideoService(gateway *OpenAIGatewayService, keys *APIKeyService, store MuseVideoRepository) *MuseVideoService {
	ctx, cancel := context.WithCancel(context.Background())
	s := &MuseVideoService{gateway: gateway, keys: keys, store: store, cancel: cancel, done: make(chan struct{})}
	gateway.museVideo = s
	go s.run(ctx)
	return s
}

func (s *MuseVideoService) Stop() {
	if s != nil && s.cancel != nil {
		s.cancel()
		<-s.done
	}
}

func (s *OpenAIGatewayService) StopMuseVideo() {
	s.museVideo.Stop()
}

func (s *MuseVideoService) run(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.pollDue(ctx)
		case <-cleanup.C:
			workCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := s.store.Cleanup(workCtx); err != nil && ctx.Err() == nil {
				slog.Warn("Muse video cleanup failed", "error", err)
			}
			cancel()
		}
	}
}

func (s *MuseVideoService) pollDue(ctx context.Context) {
	claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	tasks, err := s.store.ClaimDue(claimCtx, 12)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("Muse video poll claim failed", "error", err)
		}
		return
	}
	var workers sync.WaitGroup
	for i := range tasks {
		task := &tasks[i]
		workers.Go(func() {
			pollCtx, cancel := context.WithTimeout(ctx, 22*time.Second)
			defer cancel()
			if err := s.poll(pollCtx, task); err != nil && ctx.Err() == nil {
				slog.Warn("Muse video poll could not update task", "task_id", task.ID, "error", err)
			}
		})
	}
	workers.Wait()
}

func (s *MuseVideoService) poll(ctx context.Context, task *MuseVideoTask) error {
	if task.Status == "submitting" {
		return s.markFailed(ctx, task, "submission_unknown")
	}
	if !time.Now().Before(task.ExpiresAt) {
		return s.markFailed(ctx, task, "upstream_timeout")
	}
	upstreamCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	upstream, err := s.fetchStatus(upstreamCtx, task)
	cancel()
	if err != nil {
		var upstreamErr *museUpstreamError
		if errors.As(err, &upstreamErr) && upstreamErr.Status == http.StatusNotFound && time.Since(task.CreatedAt) > time.Minute {
			return s.markFailed(ctx, task, "not_found")
		}
		// Preserve the last known status during network/credential failures. No POST retries.
		delay := time.Duration(min(task.PollAttempts, 30)) * 10 * time.Second
		return s.store.UpdateStatus(ctx, task, time.Now().Add(delay))
	}
	switch upstream.Status {
	case "queued", "processing":
		task.Status = upstream.Status
		task.Response = musePublicStatus(task, upstream)
		delay := 4 * time.Second
		if time.Since(task.CreatedAt) > 5*time.Minute {
			delay = 30 * time.Second
		}
		return s.store.UpdateStatus(ctx, task, time.Now().Add(delay))
	case "failed":
		return s.markFailed(ctx, task, upstream.ErrorCode)
	case "completed":
		return s.complete(ctx, task, upstream)
	default:
		return s.store.UpdateStatus(ctx, task, time.Now().Add(15*time.Second))
	}
}

func (s *MuseVideoService) fetchStatus(ctx context.Context, task *MuseVideoTask) (museUpstreamStatus, error) {
	var status museUpstreamStatus
	account, base, err := s.boundAccount(ctx, task)
	if err != nil {
		return status, err
	}
	resp, err := requestMuse(ctx, s.gateway.httpUpstream, account, base, http.MethodGet, museVideoEndpoint+"/"+task.UpstreamID, nil, "")
	if err != nil {
		return status, err
	}
	if resp.StatusCode != http.StatusOK {
		return status, museResponseError(resp)
	}
	data, err := readMuseJSON(resp)
	if err != nil {
		return status, err
	}
	if err := json.Unmarshal(data, &status); err != nil {
		return status, err
	}
	if id := firstNonEmpty(status.TaskID, status.ID); id != "" && id != task.UpstreamID {
		return museUpstreamStatus{}, errors.New("muse returned a different task ID")
	}
	return status, nil
}

func (s *MuseVideoService) markFailed(ctx context.Context, task *MuseVideoTask, code string) error {
	task.Status = "failed"
	task.Response = musePublicStatus(task, museUpstreamStatus{ErrorCode: code})
	return s.store.UpdateStatus(ctx, task, time.Now())
}

func (s *MuseVideoService) complete(ctx context.Context, task *MuseVideoTask, upstream museUpstreamStatus) error {
	// Stored prices and ownership survive group edits or API key removal while a video runs.
	key, err := s.keys.GetByID(ctx, task.APIKeyID)
	if err != nil && !errors.Is(err, ErrAPIKeyNotFound) {
		return err
	}
	if key == nil {
		key = &APIKey{ID: task.APIKeyID}
	}
	key.GroupID = &task.GroupID
	user := &User{ID: task.UserID}
	account, err := s.gateway.accountRepo.GetByID(ctx, task.AccountID)
	if err != nil && !errors.Is(err, ErrAccountNotFound) {
		return err
	}
	if account == nil {
		account = &Account{ID: task.AccountID, Type: AccountTypeAPIKey}
	}
	var sub *UserSubscription
	if task.SubscriptionID != nil {
		sub, err = s.gateway.userSubRepo.GetByID(ctx, *task.SubscriptionID)
		if err != nil && !errors.Is(err, ErrSubscriptionNotFound) {
			return err
		}
	}

	seconds := museBillableSeconds(upstream, task.RequestedSeconds)
	basePrice := task.PricePerSecond * float64(seconds)
	actual := QuantizeUsageBillingAmount(basePrice * task.RateMultiplier)
	accountRate := account.BillingRateMultiplier()
	billingMode, endpoint := string(BillingModeVideo), museVideoEndpoint
	duration := int(time.Since(task.CreatedAt).Milliseconds())
	usage := &UsageLog{
		UserID: task.UserID, APIKeyID: task.APIKeyID, GroupID: &task.GroupID, AccountID: task.AccountID,
		RequestID: "muse-video:" + task.ID, UpstreamRequestID: &task.UpstreamID,
		Model: MuseVideoModel, RequestedModel: MuseVideoModel, BillingMode: &billingMode,
		InboundEndpoint: &endpoint, UpstreamEndpoint: &endpoint, RequestType: RequestTypeSync,
		VideoCount: 1, VideoResolution: &task.Resolution, VideoDurationSeconds: &seconds,
		TotalCost: basePrice, ActualCost: actual, RateMultiplier: task.RateMultiplier, AccountRateMultiplier: &accountRate,
		DurationMs: &duration, CreatedAt: time.Now(), BillingType: BillingTypeBalance,
	}
	if sub != nil {
		usage.BillingType = BillingTypeSubscription
		usage.SubscriptionID = &sub.ID
	}
	var cmd *UsageBillingCommand
	if s.gateway.cfg.RunMode != config.RunModeSimple {
		cmd = buildUsageBillingCommand(usage.RequestID, usage, &postUsageBillingParams{
			Cost: &CostBreakdown{TotalCost: basePrice, ActualCost: actual}, User: user, APIKey: key,
			Account: account, Subscription: sub, IsSubscriptionBill: sub != nil,
			AccountRateMultiplier: accountRate, APIKeyService: s.keys,
		})
	} else {
		usage.ActualCost = 0
	}
	task.Status = "completed"
	task.Response = musePublicStatus(task, upstream)
	settled, err := s.store.Complete(ctx, task, usage, cmd)
	if err != nil || !settled {
		return err
	}
	if cmd != nil {
		cache := s.gateway.billingCacheService
		if err := cache.InvalidateUserBalance(ctx, task.UserID); err != nil {
			slog.Warn("Muse balance cache invalidation failed", "user_id", task.UserID)
		}
		if sub != nil {
			_ = cache.InvalidateSubscription(ctx, task.UserID, task.GroupID)
		}
		if err := cache.InvalidateAPIKeyRateLimit(ctx, task.APIKeyID); err != nil {
			slog.Warn("Muse rate limit cache invalidation failed", "api_key_id", task.APIKeyID)
		}
		if key.Key != "" {
			s.keys.InvalidateAuthCacheByKey(ctx, key.Key)
		}
	}
	s.gateway.deferredService.ScheduleLastUsedUpdate(task.AccountID)
	return nil
}
