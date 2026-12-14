package repository

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *scheduledTestPlanRepository) ListCandyPlans(ctx context.Context, search, result string, limit, offset int64) ([]service.CandyPlanSummary, int64, error) {
	const filteredPlans = `
		FROM scheduled_test_plans p
		JOIN accounts a ON a.id = p.account_id AND a.deleted_at IS NULL
		LEFT JOIN LATERAL (
			SELECT status, started_at
			FROM scheduled_test_results
			WHERE plan_id = p.id AND provider = 'manxue'
			ORDER BY created_at DESC, id DESC
			LIMIT 1
		) latest ON true
		WHERE p.manxue_candy
			AND ($1 = '' OR strpos(lower(a.name), lower($1)) > 0 OR strpos(lower(p.model_id), lower($1)) > 0)
			AND ($2 = '' OR $2 = COALESCE(latest.status, 'not_run'))
	`
	var total int64
	if err := r.db.QueryRowContext(ctx, "SELECT count(*) "+filteredPlans, search, result).Scan(&total); err != nil {
		return nil, 0, err
	}
	items := make([]service.CandyPlanSummary, 0)
	if offset >= total {
		return items, total, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.id, p.account_id, p.model_id, p.cron_expression, p.enabled, p.max_results,
			p.auto_recover, p.manxue_candy, p.last_run_at, p.next_run_at, p.created_at, p.updated_at,
			a.name, COALESCE(latest.status, 'not_run'), latest.started_at
	`+filteredPlans+" ORDER BY a.name, p.account_id, p.id LIMIT $3 OFFSET $4", search, result, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item service.CandyPlanSummary
		if err := rows.Scan(&item.ID, &item.AccountID, &item.ModelID, &item.CronExpression, &item.Enabled,
			&item.MaxResults, &item.AutoRecover, &item.ManxueCandy, &item.LastRunAt, &item.NextRunAt,
			&item.CreatedAt, &item.UpdatedAt, &item.AccountName, &item.Result, &item.TestedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *scheduledTestPlanRepository) GetCandyPlans(ctx context.Context, ids []int64) ([]*service.ScheduledTestPlan, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.id, p.account_id, p.model_id, p.cron_expression, p.enabled, p.max_results,
			p.auto_recover, p.prompt, p.expected_answer, p.manxue_candy, p.last_run_at, p.next_run_at, p.created_at, p.updated_at
		FROM scheduled_test_plans p
		JOIN accounts a ON a.id = p.account_id AND a.deleted_at IS NULL
		WHERE p.id = ANY($1) AND p.manxue_candy
		ORDER BY p.id
	`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanPlans(rows)
}

func (r *scheduledTestPlanRepository) CreateCandyPlans(ctx context.Context, plans []*service.ScheduledTestPlan) (int64, error) {
	accounts := make([]int64, 0, len(plans))
	models := make([]string, 0, len(plans))
	for _, plan := range plans {
		accounts = append(accounts, plan.AccountID)
		models = append(models, plan.ModelID)
	}
	settings := plans[0]
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	// Take account locks in order so overlapping batches can safely skip existing plans.
	var locked int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM (
			SELECT id FROM accounts WHERE id = ANY($1) AND deleted_at IS NULL
			ORDER BY id FOR NO KEY UPDATE
		) locked
	`, pq.Array(accounts)).Scan(&locked); err != nil {
		return 0, err
	}
	if locked != len(accounts) {
		return 0, service.ErrCandyPlansChanged
	}

	result, err := tx.ExecContext(ctx, `
		INSERT INTO scheduled_test_plans (account_id, model_id, cron_expression, enabled, max_results, manxue_candy, next_run_at)
		SELECT target.account_id, target.model_id, $3, $4, $5, true, $6
		FROM unnest($1::bigint[], $2::text[]) AS target(account_id, model_id)
		WHERE NOT EXISTS (
			SELECT 1 FROM scheduled_test_plans p
			WHERE p.account_id = target.account_id AND p.model_id = target.model_id AND p.manxue_candy
		)
	`, pq.Array(accounts), pq.Array(models), settings.CronExpression, settings.Enabled, settings.MaxResults, settings.NextRunAt)
	if err != nil {
		return 0, err
	}
	created, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return created, tx.Commit()
}

func (r *scheduledTestPlanRepository) UpdateCandyPlans(ctx context.Context, plans []*service.ScheduledTestPlan) error {
	if len(plans) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, plan := range plans {
		result, err := tx.ExecContext(ctx, `
			UPDATE scheduled_test_plans p
			SET cron_expression = $2, enabled = $3, max_results = $4, next_run_at = $5, updated_at = NOW()
			FROM accounts a
			WHERE p.id = $1 AND p.manxue_candy AND p.updated_at = $6
				AND a.id = p.account_id AND a.deleted_at IS NULL
		`, plan.ID, plan.CronExpression, plan.Enabled, plan.MaxResults, plan.NextRunAt, plan.UpdatedAt)
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if updated != 1 {
			return service.ErrCandyPlansChanged
		}
	}
	return tx.Commit()
}
