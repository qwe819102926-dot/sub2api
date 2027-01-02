package repository

import (
	"context"
	"database/sql"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type groupProbeRepository struct{ db *sql.DB }

func NewGroupProbeRepository(db *sql.DB) service.GroupProbeRepository {
	return &groupProbeRepository{db: db}
}

const groupProbeConfigColumns = `group_id, probe_type, enabled, interval_seconds, model_id, last_run_at, next_run_at, last_status, last_account_id, last_account_name, last_summary, last_error, created_at, updated_at`

func scanGroupProbeConfig(row interface{ Scan(...any) error }) (*service.GroupProbeConfig, error) {
	c := &service.GroupProbeConfig{}
	err := row.Scan(&c.GroupID, &c.ProbeType, &c.Enabled, &c.IntervalSeconds, &c.ModelID, &c.LastRunAt, &c.NextRunAt, &c.LastStatus, &c.LastAccountID, &c.LastAccountName, &c.LastSummary, &c.LastError, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (r *groupProbeRepository) GetConfig(ctx context.Context, groupID int64, probeType string) (*service.GroupProbeConfig, error) {
	return scanGroupProbeConfig(r.db.QueryRowContext(ctx, `SELECT `+groupProbeConfigColumns+` FROM group_probe_configs WHERE group_id=$1 AND probe_type=$2`, groupID, probeType))
}

func (r *groupProbeRepository) ListByGroup(ctx context.Context, groupID int64) ([]*service.GroupProbeConfig, error) {
	return r.list(ctx, `SELECT `+groupProbeConfigColumns+` FROM group_probe_configs WHERE group_id=$1 ORDER BY probe_type`, groupID)
}

func (r *groupProbeRepository) ListConfigs(ctx context.Context) ([]*service.GroupProbeConfig, error) {
	return r.list(ctx, `SELECT `+groupProbeConfigColumns+` FROM group_probe_configs WHERE enabled=true AND next_run_at IS NOT NULL AND next_run_at <= NOW()`, nil)
}

func (r *groupProbeRepository) list(ctx context.Context, query string, arg any) ([]*service.GroupProbeConfig, error) {
	var rows *sql.Rows
	var err error
	if arg == nil {
		rows, err = r.db.QueryContext(ctx, query)
	} else {
		rows, err = r.db.QueryContext(ctx, query, arg)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []*service.GroupProbeConfig
	for rows.Next() {
		c, scanErr := scanGroupProbeConfig(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (r *groupProbeRepository) UpsertConfig(ctx context.Context, c *service.GroupProbeConfig) (*service.GroupProbeConfig, error) {
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO group_probe_configs (`+groupProbeConfigColumns+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NOW(),NOW())
		ON CONFLICT (group_id,probe_type) DO UPDATE SET enabled=EXCLUDED.enabled, interval_seconds=EXCLUDED.interval_seconds, model_id=EXCLUDED.model_id,
			next_run_at=EXCLUDED.next_run_at, last_run_at=EXCLUDED.last_run_at, last_status=EXCLUDED.last_status, last_account_id=EXCLUDED.last_account_id,
			last_account_name=EXCLUDED.last_account_name, last_summary=EXCLUDED.last_summary, last_error=EXCLUDED.last_error, updated_at=NOW()
		RETURNING `+groupProbeConfigColumns,
		c.GroupID, c.ProbeType, c.Enabled, c.IntervalSeconds, c.ModelID, c.LastRunAt, c.NextRunAt, c.LastStatus, c.LastAccountID, c.LastAccountName, c.LastSummary, c.LastError)
	return scanGroupProbeConfig(row)
}

func (r *groupProbeRepository) SaveResult(ctx context.Context, result *service.GroupProbeResult) error {
	row := r.db.QueryRowContext(ctx, `INSERT INTO group_probe_results (group_id,probe_type,account_id,account_name,model_id,status,summary,prediction,probability,response_text,error_message,latency_ms,started_at,finished_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id,created_at`, result.GroupID, result.ProbeType, result.AccountID, result.AccountName, result.ModelID, result.Status, result.Summary, result.Prediction, result.Probability, result.ResponseText, result.ErrorMessage, result.LatencyMs, result.StartedAt, result.FinishedAt)
	return row.Scan(&result.ID, &result.CreatedAt)
}

func (r *groupProbeRepository) ListResults(ctx context.Context, groupID int64, probeType string, limit int) ([]*service.GroupProbeResult, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,group_id,probe_type,account_id,account_name,model_id,status,summary,prediction,probability,response_text,error_message,latency_ms,started_at,finished_at,created_at FROM group_probe_results WHERE group_id=$1 AND probe_type=$2 ORDER BY created_at DESC LIMIT $3`, groupID, probeType, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make([]*service.GroupProbeResult, 0)
	for rows.Next() {
		item := &service.GroupProbeResult{}
		if err := rows.Scan(&item.ID, &item.GroupID, &item.ProbeType, &item.AccountID, &item.AccountName, &item.ModelID, &item.Status, &item.Summary, &item.Prediction, &item.Probability, &item.ResponseText, &item.ErrorMessage, &item.LatencyMs, &item.StartedAt, &item.FinishedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
