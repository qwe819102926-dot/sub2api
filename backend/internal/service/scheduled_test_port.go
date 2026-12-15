package service

import (
	"context"
	"time"
)

// ScheduledTestPlan represents a scheduled test plan domain model.
type ScheduledTestPlan struct {
	ID             int64      `json:"id"`
	AccountID      int64      `json:"account_id"`
	ModelID        string     `json:"model_id"`
	CronExpression string     `json:"cron_expression"`
	Enabled        bool       `json:"enabled"`
	MaxResults     int        `json:"max_results"`
	AutoRecover    bool       `json:"auto_recover"`
	Prompt         string     `json:"prompt,omitempty"`
	ExpectedAnswer string     `json:"expected_answer,omitempty"`
	ManxueCandy    bool       `json:"manxue_candy,omitempty"`
	LastRunAt      *time.Time `json:"last_run_at"`
	NextRunAt      *time.Time `json:"next_run_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// ScheduledTestResult represents a single test execution result.
type ScheduledTestResult struct {
	ID             int64     `json:"id"`
	PlanID         int64     `json:"plan_id"`
	Status         string    `json:"status"`
	ResponseText   string    `json:"response_text"`
	ErrorMessage   string    `json:"error_message"`
	ExpectedAnswer string    `json:"expected_answer,omitempty"`
	ParsedAnswer   string    `json:"parsed_answer,omitempty"`
	Provider       string    `json:"provider,omitempty"`
	LatencyMs      int64     `json:"latency_ms"`
	StartedAt      time.Time `json:"started_at"`
	FinishedAt     time.Time `json:"finished_at"`
	CreatedAt      time.Time `json:"created_at"`
}

type ScheduledManxueRun struct {
	ID         int64
	PlanID     int64
	AccountID  int64
	TaskID     string
	MaxResults int
	StartedAt  time.Time
}

// ScheduledTestPlanRepository defines the data access interface for test plans.
type ScheduledTestPlanRepository interface {
	ListCandyPlans(ctx context.Context, search, result string, limit, offset int64) ([]CandyPlanSummary, int64, error)
	GetCandyPlans(ctx context.Context, ids []int64) ([]*ScheduledTestPlan, error)
	CreateCandyPlans(ctx context.Context, plans []*ScheduledTestPlan) (int64, error)
	UpdateCandyPlans(ctx context.Context, plans []*ScheduledTestPlan) error
	Create(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error)
	GetByID(ctx context.Context, id int64) (*ScheduledTestPlan, error)
	ListByAccountID(ctx context.Context, accountID int64) ([]*ScheduledTestPlan, error)
	ListDue(ctx context.Context, now time.Time) ([]*ScheduledTestPlan, error)
	Update(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error)
	Delete(ctx context.Context, id int64) error
	ClaimAnswerRun(ctx context.Context, plan *ScheduledTestPlan, startedAt, nextRunAt time.Time) (bool, error)
	ClaimManxueRun(ctx context.Context, plan *ScheduledTestPlan, startedAt time.Time, nextRunAt *time.Time) (int64, error)
	UpdateAfterRun(ctx context.Context, id int64, lastRunAt time.Time, nextRunAt time.Time) error
}

// ScheduledTestResultRepository defines the data access interface for test results.
type ScheduledTestResultRepository interface {
	Create(ctx context.Context, result *ScheduledTestResult) (*ScheduledTestResult, error)
	ListByPlanID(ctx context.Context, planID int64, limit int) ([]*ScheduledTestResult, error)
	PruneOldResults(ctx context.Context, planID int64, keepCount int) error
	SetManxueTask(ctx context.Context, id int64, taskID string, nextPollAt time.Time) error
	ClaimManxuePolls(ctx context.Context, now, leaseUntil time.Time, limit int) ([]ScheduledManxueRun, error)
	DeferManxuePoll(ctx context.Context, id int64, nextPollAt time.Time) error
	FinishManxueRun(ctx context.Context, result *ScheduledTestResult) (bool, error)
}
