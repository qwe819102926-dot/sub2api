package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"golang.org/x/sync/errgroup"
)

const manxueRunDeadline = 12 * time.Minute

// RunCandyPlan starts a one-off test and leaves the plan's next scheduled time in place.
func (s *ScheduledTestRunnerService) RunCandyPlan(ctx context.Context, planID int64) (int64, error) {
	plans, err := s.planRepo.GetCandyPlans(ctx, []int64{planID})
	if err != nil {
		return 0, err
	}
	if len(plans) == 0 {
		return 0, infraerrors.NotFound("CANDY_PLAN_NOT_FOUND", "candy test plan not found")
	}
	plan := plans[0]
	now := time.Now()
	id, err := s.planRepo.ClaimManxueRun(ctx, plan, now, nil)
	if err != nil {
		return 0, err
	}
	if id == 0 {
		return 0, infraerrors.Conflict("CANDY_RUN_CONFLICT", "a test is already running or the plan has changed")
	}
	submitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	s.submitManxueRun(submitCtx, plan, id, now)
	return id, nil
}

func (s *ScheduledTestRunnerService) startManxueRun(ctx context.Context, plan *ScheduledTestPlan) {
	now := time.Now()
	nextRun, err := computeNextRun(plan.CronExpression, now)
	if err != nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d invalid Manxue schedule", plan.ID)
		return
	}
	id, err := s.planRepo.ClaimManxueRun(ctx, plan, now, &nextRun)
	if err != nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d Manxue run claim failed: %v", plan.ID, err)
		return
	}
	if id == 0 {
		return
	}
	s.submitManxueRun(ctx, plan, id, now)
}

func (s *ScheduledTestRunnerService) submitManxueRun(ctx context.Context, plan *ScheduledTestPlan, id int64, now time.Time) {
	run := ScheduledManxueRun{ID: id, PlanID: plan.ID, MaxResults: plan.MaxResults, StartedAt: now}
	payload, err := s.scheduledSvc.manxueRequestForPlan(ctx, plan)
	if err != nil {
		s.finishManxueRun(ctx, run, "failed", "", err.Error(), 0)
		return
	}
	taskID, err := s.manxue.submit(ctx, payload)
	if err != nil {
		s.finishManxueRun(ctx, run, "failed", "", err.Error(), 0)
		return
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.scheduledSvc.resultRepo.SetManxueTask(saveCtx, id, taskID, time.Now().Add(3*time.Second)); err != nil {
		// The reserved row will report an interrupted submission if its task ID
		// cannot be saved. Never resubmit a job that may have already been billed.
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d could not save Manxue task", plan.ID)
	}
}

func (s *ScheduledTestRunnerService) pollManxueRuns(ctx context.Context) {
	now := time.Now()
	runs, err := s.scheduledSvc.resultRepo.ClaimManxuePolls(ctx, now, now.Add(time.Minute), 100)
	if err != nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] Manxue polling claim failed: %v", err)
		return
	}
	var workers errgroup.Group
	workers.SetLimit(scheduledTestDefaultMaxWorkers)
	for _, run := range runs {
		workers.Go(func() error {
			s.pollManxueRun(ctx, run)
			return nil
		})
	}
	_ = workers.Wait()
}

func (s *ScheduledTestRunnerService) pollManxueRun(ctx context.Context, run ScheduledManxueRun) {
	if ctx.Err() != nil {
		return
	}
	if run.TaskID == "" {
		s.finishManxueRun(ctx, run, "failed", "", "Manxue submission was interrupted before the task ID was saved", 0)
		return
	}
	deadline := run.StartedAt.Add(manxueRunDeadline)
	if !time.Now().Before(deadline) {
		s.finishManxueRun(ctx, run, "failed", "", "Manxue test timed out", 0)
		return
	}
	task, err := s.manxue.poll(ctx, run.TaskID)
	if err != nil {
		var transport manxueTransportError
		if errors.As(err, &transport) {
			return
		}
		var upstream *manxueHTTPError
		if errors.As(err, &upstream) && (upstream.status == http.StatusTooManyRequests || upstream.status >= 500) {
			if retryAt := upstream.retryAfter; retryAt.After(time.Now()) {
				if retryAt.After(deadline) {
					retryAt = deadline
				}
				if err := s.scheduledSvc.resultRepo.DeferManxuePoll(ctx, run.ID, retryAt); err != nil {
					logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d could not defer Manxue poll", run.PlanID)
				}
			}
			return
		}
		s.finishManxueRun(ctx, run, "failed", "", err.Error(), 0)
		return
	}
	switch task.Status {
	case "queued", "pending", "running":
		return
	case "succeeded", "failed":
		if task.Candy == nil {
			s.finishManxueRun(ctx, run, "failed", "", "Manxue did not return a candy verdict", 0)
			return
		}
		answer := task.Candy.Answer
		if answer != "" {
			if account, err := s.scheduledSvc.accountRepo.GetByID(ctx, run.AccountID); err == nil && account != nil {
				if key := strings.TrimSpace(account.GetCredential("api_key")); key != "" {
					answer = strings.ReplaceAll(answer, key, "[redacted]")
				}
			}
		}
		switch task.Candy.Status {
		case "passed":
			s.finishManxueRun(ctx, run, "correct", answer, "", task.Candy.DurationMS)
		case "incorrect":
			s.finishManxueRun(ctx, run, "incorrect", answer, "", task.Candy.DurationMS)
		default:
			s.finishManxueRun(ctx, run, "failed", answer, "Manxue could not score the upstream response", task.Candy.DurationMS)
		}
	default:
		s.finishManxueRun(ctx, run, "failed", "", "Manxue cancelled the task or returned an unknown status", 0)
	}
}

func (s *ScheduledTestRunnerService) finishManxueRun(ctx context.Context, run ScheduledManxueRun, status, answer, message string, latency int64) {
	now := time.Now()
	if latency <= 0 {
		latency = now.Sub(run.StartedAt).Milliseconds()
	}
	result := &ScheduledTestResult{
		ID: run.ID, PlanID: run.PlanID, Status: status, ResponseText: answer, ErrorMessage: message,
		LatencyMs: latency, FinishedAt: now,
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	repo := s.scheduledSvc.resultRepo
	finished, err := repo.FinishManxueRun(saveCtx, result)
	if err != nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d could not save Manxue outcome", run.PlanID)
		return
	}
	if finished {
		if err := repo.PruneOldResults(saveCtx, run.PlanID, run.MaxResults); err != nil {
			logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d could not prune scheduled results", run.PlanID)
		}
	}
}
