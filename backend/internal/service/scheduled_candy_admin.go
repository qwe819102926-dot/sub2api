package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const maxCandyBatchSize = 100

var ErrCandyPlansChanged = infraerrors.Conflict("CANDY_PLANS_CHANGED", "some plans or accounts changed; refresh and try again")

type CandyPlanSummary struct {
	ScheduledTestPlan
	AccountName string     `json:"account_name"`
	Result      string     `json:"result"`
	TestedAt    *time.Time `json:"tested_at,omitempty"`
}

type CandyPlanTarget struct {
	AccountID int64  `json:"account_id" binding:"required,gt=0"`
	ModelID   string `json:"model_id" binding:"required"`
}

type CandyPlanSettings struct {
	CronExpression string `json:"cron_expression"`
	MaxResults     int    `json:"max_results"`
	Enabled        *bool  `json:"enabled"`
}

func (s *ScheduledTestService) ListCandyPlans(ctx context.Context, search, result string, limit, offset int64) ([]CandyPlanSummary, int64, error) {
	switch result {
	case "", "correct", "incorrect", "failed", "running", "not_run":
	default:
		return nil, 0, candyPlanInputError("invalid result filter")
	}
	return s.planRepo.ListCandyPlans(ctx, strings.TrimSpace(search), result, limit, offset)
}

func (s *ScheduledTestService) CreateCandyPlans(ctx context.Context, targets []CandyPlanTarget, settings CandyPlanSettings) (int64, error) {
	if len(targets) == 0 || len(targets) > maxCandyBatchSize {
		return 0, candyPlanInputError("select between 1 and 100 accounts")
	}
	settings.CronExpression = strings.TrimSpace(settings.CronExpression)
	if settings.MaxResults < 1 || settings.MaxResults > 1000 || settings.Enabled == nil {
		return 0, candyPlanInputError("set the plan status and a history limit between 1 and 1000")
	}
	nextRun, err := candyPlanNextRun(settings.CronExpression, time.Now())
	if err != nil {
		return 0, err
	}
	ids := make([]int64, 0, len(targets))
	seen := make(map[int64]bool, len(targets))
	plans := make([]*ScheduledTestPlan, 0, len(targets))
	for _, target := range targets {
		if target.AccountID <= 0 || seen[target.AccountID] {
			return 0, candyPlanInputError("select distinct accounts")
		}
		seen[target.AccountID] = true
		ids = append(ids, target.AccountID)
		model := strings.TrimSpace(target.ModelID)
		if model == "" || utf8.RuneCountInString(model) > 100 {
			return 0, candyPlanInputError(fmt.Sprintf("account #%d requires a model of at most 100 characters", target.AccountID))
		}
		plans = append(plans, &ScheduledTestPlan{
			AccountID: target.AccountID, ModelID: model, ManxueCandy: true,
			CronExpression: settings.CronExpression, MaxResults: settings.MaxResults,
			Enabled: *settings.Enabled, NextRunAt: &nextRun,
		})
	}
	if err := s.validateCandyAccounts(ctx, ids, plans); err != nil {
		return 0, err
	}
	return s.planRepo.CreateCandyPlans(ctx, plans)
}

func (s *ScheduledTestService) UpdateCandyPlans(ctx context.Context, ids []int64, settings CandyPlanSettings) error {
	if len(ids) == 0 || len(ids) > maxCandyBatchSize {
		return candyPlanInputError("select between 1 and 100 plans")
	}
	settings.CronExpression = strings.TrimSpace(settings.CronExpression)
	if settings.MaxResults < 0 || settings.MaxResults > 1000 {
		return candyPlanInputError("history limit must be between 1 and 1000")
	}
	if settings.CronExpression == "" && settings.MaxResults == 0 && settings.Enabled == nil {
		return candyPlanInputError("provide at least one setting to update")
	}
	plans, err := s.planRepo.GetCandyPlans(ctx, ids)
	if err != nil {
		return err
	}
	if len(plans) != len(ids) {
		return ErrCandyPlansChanged
	}

	now := time.Now()
	accountIDs := make([]int64, 0, len(plans))
	enabling := make([]*ScheduledTestPlan, 0, len(plans))
	changed := make([]*ScheduledTestPlan, 0, len(plans))
	for _, plan := range plans {
		cronChanged := settings.CronExpression != "" && settings.CronExpression != plan.CronExpression
		enabledChanged := settings.Enabled != nil && *settings.Enabled != plan.Enabled
		limitChanged := settings.MaxResults > 0 && settings.MaxResults != plan.MaxResults
		if !cronChanged && !enabledChanged && !limitChanged {
			continue
		}
		if cronChanged {
			plan.CronExpression = settings.CronExpression
		}
		if enabledChanged {
			plan.Enabled = *settings.Enabled
			if plan.Enabled {
				accountIDs = append(accountIDs, plan.AccountID)
				enabling = append(enabling, plan)
			}
		}
		if cronChanged || (enabledChanged && plan.Enabled) {
			nextRun, err := candyPlanNextRun(plan.CronExpression, now)
			if err != nil {
				return err
			}
			plan.NextRunAt = &nextRun
		}
		if limitChanged {
			plan.MaxResults = settings.MaxResults
		}
		changed = append(changed, plan)
	}
	if len(enabling) > 0 {
		if err := s.validateCandyAccounts(ctx, accountIDs, enabling); err != nil {
			return err
		}
	}
	return s.planRepo.UpdateCandyPlans(ctx, changed)
}

func (s *ScheduledTestService) validateCandyAccounts(ctx context.Context, accountIDs []int64, plans []*ScheduledTestPlan) error {
	accounts, err := s.accountRepo.GetByIDs(ctx, accountIDs)
	if err != nil {
		return err
	}
	byID := make(map[int64]*Account, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}
	for _, plan := range plans {
		account := byID[plan.AccountID]
		if account == nil {
			return ErrCandyPlansChanged
		}
		if _, err := buildManxueCandyRequest(account, plan.ModelID); err != nil {
			return candyPlanInputError(fmt.Sprintf("account #%d: %s", account.ID, err))
		}
	}
	return nil
}

func candyPlanNextRun(expression string, from time.Time) (time.Time, error) {
	if utf8.RuneCountInString(expression) > 100 {
		return time.Time{}, candyPlanInputError("cron expression must be at most 100 characters")
	}
	next, err := computeNextRun(expression, from)
	if err != nil {
		return time.Time{}, candyPlanInputError(fmt.Sprintf("invalid cron expression: %s", err))
	}
	return next, nil
}

func candyPlanInputError(message string) error {
	return infraerrors.BadRequest("INVALID_CANDY_PLAN", message)
}
