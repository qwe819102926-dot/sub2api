package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// --- Plan Repository ---

type scheduledTestPlanRepository struct {
	db *sql.DB
}

func NewScheduledTestPlanRepository(db *sql.DB) service.ScheduledTestPlanRepository {
	return &scheduledTestPlanRepository{db: db}
}

func (r *scheduledTestPlanRepository) Create(ctx context.Context, plan *service.ScheduledTestPlan) (*service.ScheduledTestPlan, error) {
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO scheduled_test_plans (account_id, model_id, cron_expression, enabled, max_results, auto_recover, prompt, expected_answer, manxue_candy, next_run_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW(), NOW())
		RETURNING id, account_id, model_id, cron_expression, enabled, max_results, auto_recover, prompt, expected_answer, manxue_candy, last_run_at, next_run_at, created_at, updated_at
	`, plan.AccountID, plan.ModelID, plan.CronExpression, plan.Enabled, plan.MaxResults, plan.AutoRecover, plan.Prompt, plan.ExpectedAnswer, plan.ManxueCandy, plan.NextRunAt)
	return scanPlan(row)
}

func (r *scheduledTestPlanRepository) GetByID(ctx context.Context, id int64) (*service.ScheduledTestPlan, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, account_id, model_id, cron_expression, enabled, max_results, auto_recover, prompt, expected_answer, manxue_candy, last_run_at, next_run_at, created_at, updated_at
		FROM scheduled_test_plans WHERE id = $1
	`, id)
	return scanPlan(row)
}

func (r *scheduledTestPlanRepository) ListByAccountID(ctx context.Context, accountID int64) ([]*service.ScheduledTestPlan, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, account_id, model_id, cron_expression, enabled, max_results, auto_recover, prompt, expected_answer, manxue_candy, last_run_at, next_run_at, created_at, updated_at
		FROM scheduled_test_plans WHERE account_id = $1
		ORDER BY created_at DESC
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanPlans(rows)
}

func (r *scheduledTestPlanRepository) ListDue(ctx context.Context, now time.Time) ([]*service.ScheduledTestPlan, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, account_id, model_id, cron_expression, enabled, max_results, auto_recover, prompt, expected_answer, manxue_candy, last_run_at, next_run_at, created_at, updated_at
		FROM scheduled_test_plans
		WHERE enabled = true AND next_run_at <= $1
		ORDER BY next_run_at ASC
	`, now)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanPlans(rows)
}

func (r *scheduledTestPlanRepository) Update(ctx context.Context, plan *service.ScheduledTestPlan) (*service.ScheduledTestPlan, error) {
	row := r.db.QueryRowContext(ctx, `
		UPDATE scheduled_test_plans
		SET model_id = $2, cron_expression = $3, enabled = $4, max_results = $5, auto_recover = $6, prompt = $7, expected_answer = $8, manxue_candy = $9, next_run_at = $10, updated_at = NOW()
		WHERE id = $1
		RETURNING id, account_id, model_id, cron_expression, enabled, max_results, auto_recover, prompt, expected_answer, manxue_candy, last_run_at, next_run_at, created_at, updated_at
	`, plan.ID, plan.ModelID, plan.CronExpression, plan.Enabled, plan.MaxResults, plan.AutoRecover, plan.Prompt, plan.ExpectedAnswer, plan.ManxueCandy, plan.NextRunAt)
	return scanPlan(row)
}

func (r *scheduledTestPlanRepository) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM scheduled_test_plans WHERE id = $1`, id)
	return err
}

// ClaimAnswerRun advances the due occurrence before the upstream call, so only
// one runner sends the request even while two application instances overlap.
func (r *scheduledTestPlanRepository) ClaimAnswerRun(ctx context.Context, plan *service.ScheduledTestPlan, startedAt, nextRunAt time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE scheduled_test_plans
		SET last_run_at = $2, next_run_at = $3, updated_at = NOW()
		WHERE id = $1 AND enabled AND next_run_at = $4 AND updated_at = $5
	`, plan.ID, startedAt, nextRunAt, plan.NextRunAt, plan.UpdatedAt)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// ClaimManxueRun reserves a history row and advances the schedule only for a due run.
// A nil nextRunAt requests a manual run, including when the plan is paused.
func (r *scheduledTestPlanRepository) ClaimManxueRun(ctx context.Context, plan *service.ScheduledTestPlan, startedAt time.Time, nextRunAt *time.Time) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
		WITH claimed AS (
			UPDATE scheduled_test_plans
			SET last_run_at = $2, next_run_at = COALESCE($3::timestamptz, next_run_at), updated_at = NOW()
			WHERE id = $1 AND manxue_candy AND updated_at = $5
				AND ($3::timestamptz IS NULL OR (enabled AND next_run_at = $4))
				AND NOT EXISTS (
					SELECT 1 FROM scheduled_test_results
					WHERE plan_id = $1 AND provider = 'manxue' AND status = 'running'
				)
			RETURNING id
		)
		INSERT INTO scheduled_test_results
			(plan_id, status, provider, manxue_next_poll_at, started_at, finished_at, created_at)
		SELECT id, 'running', 'manxue', $2::timestamptz + INTERVAL '1 minute', $2, $2, NOW()
		FROM claimed
		RETURNING id
	`, plan.ID, startedAt, nextRunAt, plan.NextRunAt, plan.UpdatedAt).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (r *scheduledTestPlanRepository) UpdateAfterRun(ctx context.Context, id int64, lastRunAt time.Time, nextRunAt time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE scheduled_test_plans SET last_run_at = $2, next_run_at = $3, updated_at = NOW() WHERE id = $1
	`, id, lastRunAt, nextRunAt)
	return err
}

// --- Result Repository ---

type scheduledTestResultRepository struct {
	db *sql.DB
}

func NewScheduledTestResultRepository(db *sql.DB) service.ScheduledTestResultRepository {
	return &scheduledTestResultRepository{db: db}
}

func (r *scheduledTestResultRepository) Create(ctx context.Context, result *service.ScheduledTestResult) (*service.ScheduledTestResult, error) {
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO scheduled_test_results (plan_id, status, response_text, error_message, expected_answer, parsed_answer, provider, latency_ms, started_at, finished_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW())
		RETURNING id, plan_id, status, response_text, error_message, expected_answer, parsed_answer, provider, latency_ms, started_at, finished_at, created_at
	`, result.PlanID, result.Status, result.ResponseText, result.ErrorMessage, result.ExpectedAnswer, result.ParsedAnswer, result.Provider, result.LatencyMs, result.StartedAt, result.FinishedAt)

	out := &service.ScheduledTestResult{}
	if err := row.Scan(
		&out.ID, &out.PlanID, &out.Status, &out.ResponseText, &out.ErrorMessage, &out.ExpectedAnswer, &out.ParsedAnswer, &out.Provider,
		&out.LatencyMs, &out.StartedAt, &out.FinishedAt, &out.CreatedAt,
	); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *scheduledTestResultRepository) ListByPlanID(ctx context.Context, planID int64, limit int) ([]*service.ScheduledTestResult, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, plan_id, status, response_text, error_message, expected_answer, parsed_answer, provider, latency_ms, started_at, finished_at, created_at
		FROM scheduled_test_results
		WHERE plan_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, planID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var results []*service.ScheduledTestResult
	for rows.Next() {
		r := &service.ScheduledTestResult{}
		if err := rows.Scan(
			&r.ID, &r.PlanID, &r.Status, &r.ResponseText, &r.ErrorMessage, &r.ExpectedAnswer, &r.ParsedAnswer, &r.Provider,
			&r.LatencyMs, &r.StartedAt, &r.FinishedAt, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

func (r *scheduledTestResultRepository) PruneOldResults(ctx context.Context, planID int64, keepCount int) error {
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM scheduled_test_results
		WHERE id IN (
			SELECT id FROM (
				SELECT id, ROW_NUMBER() OVER (PARTITION BY plan_id ORDER BY created_at DESC) AS rn
				FROM scheduled_test_results
				WHERE plan_id = $1 AND status <> 'running'
			) ranked
			WHERE rn > $2
		)
	`, planID, keepCount)
	return err
}

func (r *scheduledTestResultRepository) SetManxueTask(ctx context.Context, id int64, taskID string, nextPollAt time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE scheduled_test_results
		SET manxue_task_id = $2, manxue_next_poll_at = $3
		WHERE id = $1 AND provider = 'manxue' AND status = 'running'
	`, id, taskID, nextPollAt)
	return err
}

func (r *scheduledTestResultRepository) ClaimManxuePolls(ctx context.Context, now, leaseUntil time.Time, limit int) ([]service.ScheduledManxueRun, error) {
	rows, err := r.db.QueryContext(ctx, `
		WITH due AS (
			SELECT r.id, p.account_id, p.max_results
			FROM scheduled_test_results r JOIN scheduled_test_plans p ON p.id = r.plan_id
			WHERE r.provider = 'manxue' AND r.status = 'running' AND r.manxue_next_poll_at <= $1
			ORDER BY r.manxue_next_poll_at, r.id
			LIMIT $3 FOR UPDATE OF r SKIP LOCKED
		)
		UPDATE scheduled_test_results r SET manxue_next_poll_at = $2
		FROM due WHERE r.id = due.id
		RETURNING r.id, r.plan_id, due.account_id, r.manxue_task_id, due.max_results, r.started_at
	`, now, leaseUntil, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var runs []service.ScheduledManxueRun
	for rows.Next() {
		var run service.ScheduledManxueRun
		if err := rows.Scan(&run.ID, &run.PlanID, &run.AccountID, &run.TaskID, &run.MaxResults, &run.StartedAt); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (r *scheduledTestResultRepository) DeferManxuePoll(ctx context.Context, id int64, nextPollAt time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE scheduled_test_results SET manxue_next_poll_at = GREATEST(manxue_next_poll_at, $2)
		WHERE id = $1 AND provider = 'manxue' AND status = 'running'
	`, id, nextPollAt)
	return err
}

func (r *scheduledTestResultRepository) FinishManxueRun(ctx context.Context, result *service.ScheduledTestResult) (bool, error) {
	update, err := r.db.ExecContext(ctx, `
		UPDATE scheduled_test_results
		SET status = $2, response_text = $3, error_message = $4, latency_ms = $5,
			finished_at = $6, manxue_task_id = '', manxue_next_poll_at = NULL
		WHERE id = $1 AND provider = 'manxue' AND status = 'running'
	`, result.ID, result.Status, result.ResponseText, result.ErrorMessage, result.LatencyMs, result.FinishedAt)
	if err != nil {
		return false, err
	}
	count, err := update.RowsAffected()
	return count == 1, err
}

// --- scan helpers ---

type scannable interface {
	Scan(dest ...any) error
}

func scanPlan(row scannable) (*service.ScheduledTestPlan, error) {
	p := &service.ScheduledTestPlan{}
	if err := row.Scan(
		&p.ID, &p.AccountID, &p.ModelID, &p.CronExpression, &p.Enabled, &p.MaxResults, &p.AutoRecover, &p.Prompt, &p.ExpectedAnswer, &p.ManxueCandy,
		&p.LastRunAt, &p.NextRunAt, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return p, nil
}

func scanPlans(rows *sql.Rows) ([]*service.ScheduledTestPlan, error) {
	var plans []*service.ScheduledTestPlan
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		plans = append(plans, p)
	}
	return plans, rows.Err()
}
