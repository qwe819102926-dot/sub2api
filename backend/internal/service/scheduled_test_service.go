package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/robfig/cron/v3"
)

var scheduledTestCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// ScheduledTestService provides CRUD operations for scheduled test plans and results.
type ScheduledTestService struct {
	planRepo    ScheduledTestPlanRepository
	resultRepo  ScheduledTestResultRepository
	accountRepo AccountRepository
}

// NewScheduledTestService creates a new ScheduledTestService.
func NewScheduledTestService(
	planRepo ScheduledTestPlanRepository,
	resultRepo ScheduledTestResultRepository,
	accountRepo AccountRepository,
) *ScheduledTestService {
	return &ScheduledTestService{
		planRepo:    planRepo,
		resultRepo:  resultRepo,
		accountRepo: accountRepo,
	}
}

// CreatePlan validates the cron expression, computes next_run_at, and persists the plan.
func (s *ScheduledTestService) CreatePlan(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	if err := validateScheduledAnswerPlan(plan); err != nil {
		return nil, err
	}
	if plan.ManxueCandy && plan.Enabled {
		if _, err := s.manxueRequestForPlan(ctx, plan); err != nil {
			return nil, err
		}
	}
	nextRun, err := computeNextRun(plan.CronExpression, time.Now())
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	plan.NextRunAt = &nextRun

	if plan.MaxResults <= 0 {
		plan.MaxResults = 50
	}

	return s.planRepo.Create(ctx, plan)
}

// GetPlan retrieves a plan by ID.
func (s *ScheduledTestService) GetPlan(ctx context.Context, id int64) (*ScheduledTestPlan, error) {
	return s.planRepo.GetByID(ctx, id)
}

// ListPlansByAccount returns all plans for a given account.
func (s *ScheduledTestService) ListPlansByAccount(ctx context.Context, accountID int64) ([]*ScheduledTestPlan, error) {
	return s.planRepo.ListByAccountID(ctx, accountID)
}

// UpdatePlan validates cron and updates the plan.
func (s *ScheduledTestService) UpdatePlan(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	if err := validateScheduledAnswerPlan(plan); err != nil {
		return nil, err
	}
	if plan.ManxueCandy && plan.Enabled {
		if _, err := s.manxueRequestForPlan(ctx, plan); err != nil {
			return nil, err
		}
	}
	nextRun, err := computeNextRun(plan.CronExpression, time.Now())
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	plan.NextRunAt = &nextRun

	return s.planRepo.Update(ctx, plan)
}

func (s *ScheduledTestService) manxueRequestForPlan(ctx context.Context, plan *ScheduledTestPlan) (manxueCandyRequest, error) {
	account, err := s.accountRepo.GetByID(ctx, plan.AccountID)
	if err != nil {
		return manxueCandyRequest{}, fmt.Errorf("could not load the upstream account for Manxue")
	}
	return buildManxueCandyRequest(account, plan.ModelID)
}

func validateScheduledAnswerPlan(plan *ScheduledTestPlan) error {
	if plan.ManxueCandy {
		plan.ModelID = strings.TrimSpace(plan.ModelID)
		if plan.ModelID == "" {
			return fmt.Errorf("a model is required for Manxue candy checks")
		}
		plan.Prompt = ""
		plan.ExpectedAnswer = ""
		plan.AutoRecover = false
		return nil
	}
	plan.Prompt = strings.TrimSpace(plan.Prompt)
	plan.ExpectedAnswer = strings.TrimSpace(plan.ExpectedAnswer)
	if plan.Prompt == "" && plan.ExpectedAnswer == "" {
		return nil
	}
	if plan.Prompt == "" || strings.TrimSpace(plan.ModelID) == "" {
		return fmt.Errorf("answer checks require a question and a model")
	}
	if utf8.RuneCountInString(plan.Prompt) > 8000 {
		return fmt.Errorf("the question must be at most 8000 characters")
	}
	plan.ExpectedAnswer = normalizeScheduledAnswerNumber(plan.ExpectedAnswer)
	if plan.ExpectedAnswer == "" {
		return fmt.Errorf("the expected answer must be a non-negative integer")
	}
	plan.AutoRecover = false
	return nil
}

// DeletePlan removes a plan and its results (via CASCADE).
func (s *ScheduledTestService) DeletePlan(ctx context.Context, id int64) error {
	return s.planRepo.Delete(ctx, id)
}

// ListResults returns the most recent results for a plan.
func (s *ScheduledTestService) ListResults(ctx context.Context, planID int64, limit int) ([]*ScheduledTestResult, error) {
	if limit <= 0 {
		limit = 50
	}
	return s.resultRepo.ListByPlanID(ctx, planID, limit)
}

// SaveResult inserts a result and prunes old entries beyond maxResults.
func (s *ScheduledTestService) SaveResult(ctx context.Context, planID int64, maxResults int, result *ScheduledTestResult) error {
	result.PlanID = planID
	if _, err := s.resultRepo.Create(ctx, result); err != nil {
		return err
	}
	return s.resultRepo.PruneOldResults(ctx, planID, maxResults)
}

func computeNextRun(cronExpr string, from time.Time) (time.Time, error) {
	sched, err := scheduledTestCronParser.Parse(cronExpr)
	if err != nil {
		return time.Time{}, err
	}
	next := sched.Next(from)
	if next.IsZero() {
		return time.Time{}, fmt.Errorf("cron expression has no future occurrence")
	}
	return next, nil
}
