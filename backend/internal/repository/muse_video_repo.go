package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type museVideoRepository struct {
	db      *sql.DB
	billing usageBillingRepository
	logs    usageLogRepository
}

func NewMuseVideoRepository(db *sql.DB, settings service.SettingRepository) service.MuseVideoRepository {
	return &museVideoRepository{db: db, billing: usageBillingRepository{db: db, settingRepo: settings}}
}

const museColumns = `id, user_id, api_key_id, group_id, account_id, subscription_id,
	upstream_id, upstream_base_url, status, response, requested_seconds, resolution,
	price_per_second, rate_multiplier, reserved_cost, created_at, expires_at, poll_attempts`

func scanMuseVideoTask(row interface{ Scan(...any) error }) (*service.MuseVideoTask, error) {
	var task service.MuseVideoTask
	var body []byte
	err := row.Scan(&task.ID, &task.UserID, &task.APIKeyID, &task.GroupID, &task.AccountID, &task.SubscriptionID,
		&task.UpstreamID, &task.UpstreamBaseURL, &task.Status, &body, &task.RequestedSeconds, &task.Resolution,
		&task.PricePerSecond, &task.RateMultiplier, &task.ReservedCost, &task.CreatedAt, &task.ExpiresAt, &task.PollAttempts)
	task.Response = body
	return &task, err
}

func (r *museVideoRepository) Reserve(ctx context.Context, task *service.MuseVideoTask, simpleMode bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.checkReservation(ctx, tx, task, simpleMode); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO muse_video_tasks
		(id, user_id, api_key_id, group_id, account_id, subscription_id, upstream_base_url, status, response,
		 requested_seconds, resolution, price_per_second, rate_multiplier, reserved_cost, created_at, next_poll_at, project_id, shot_id, request_snapshot)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'submitting',$14::jsonb,$8,$9,$10,$11,$12,$13,NOW()+INTERVAL '2 minutes',$15,$16,$17::jsonb)`,
		task.ID, task.UserID, task.APIKeyID, task.GroupID, task.AccountID, task.SubscriptionID,
		task.UpstreamBaseURL, task.RequestedSeconds, task.Resolution, task.PricePerSecond, task.RateMultiplier, task.ReservedCost, task.CreatedAt, string(task.Response), task.ProjectID, task.ShotID, museSnapshot(task.RequestSnapshot))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *museVideoRepository) checkReservation(ctx context.Context, tx *sql.Tx, task *service.MuseVideoTask, simpleMode bool) error {
	// Serializes admission across all Muse keys for this owner, including other gateway instances.
	var balance, bonus float64
	err := tx.QueryRowContext(ctx, `SELECT balance, spendable_bonus_balance(id)
		FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, task.UserID).Scan(&balance, &bonus)
	if err != nil {
		return err
	}
	var walletPending, keyPending, subPending float64
	if task.ShotID != nil {
		var pending bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM muse_video_tasks WHERE user_id=$1 AND shot_id=$2 AND status IN ('submitting','queued','processing'))`, task.UserID, task.ShotID).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return service.ErrMuseVideoQueueFull
		}
	}
	var ownerPending, accountPending int
	err = tx.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(reserved_cost) FILTER (WHERE subscription_id IS NULL),0),
		COALESCE(SUM(reserved_cost) FILTER (WHERE api_key_id=$2),0),
		COALESCE(SUM(reserved_cost) FILTER (WHERE subscription_id=$3),0),
		COUNT(*)
		FROM muse_video_tasks WHERE user_id=$1 AND status IN ('submitting','queued','processing')`,
		task.UserID, task.APIKeyID, task.SubscriptionID).Scan(&walletPending, &keyPending, &subPending, &ownerPending)
	if err != nil {
		return err
	}
	var accountLimit int
	if err := tx.QueryRowContext(ctx, `SELECT concurrency FROM accounts WHERE id=$1 AND status='active' FOR UPDATE`, task.AccountID).Scan(&accountLimit); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM muse_video_tasks WHERE account_id=$1 AND status IN ('submitting','queued','processing')`, task.AccountID).Scan(&accountPending); err != nil {
		return err
	}
	if ownerPending >= 20 || accountPending >= max(accountLimit, 1) {
		return service.ErrMuseVideoQueueFull
	}
	if simpleMode {
		return nil
	}
	if task.SubscriptionID == nil {
		credit := balance + bonus/r.billing.bonusBalanceConsumptionRate(ctx)
		if service.QuantizeUsageBillingAmount(credit) < service.QuantizeUsageBillingAmount(walletPending+task.ReservedCost) {
			return service.ErrInsufficientBalance
		}
	} else if err := checkMuseSubscriptionReservation(ctx, tx, *task.SubscriptionID, subPending+task.ReservedCost); err != nil {
		return err
	}
	return checkMuseKeyReservation(ctx, tx, task, keyPending+task.ReservedCost)
}

func checkMuseSubscriptionReservation(ctx context.Context, tx *sql.Tx, id int64, pending float64) error {
	var daily, weekly, monthly bool
	err := tx.QueryRowContext(ctx, `SELECT
		COALESCE(us.daily_usage_usd + $2 > g.daily_limit_usd, FALSE),
		COALESCE(us.weekly_usage_usd + $2 > g.weekly_limit_usd, FALSE),
		COALESCE(us.monthly_usage_usd + $2 > g.monthly_limit_usd, FALSE)
		FROM user_subscriptions us JOIN groups g ON g.id=us.group_id
		WHERE us.id=$1 AND us.deleted_at IS NULL AND g.deleted_at IS NULL`, id, service.QuantizeUsageBillingAmount(pending)).Scan(&daily, &weekly, &monthly)
	if err != nil {
		return err
	}
	switch {
	case daily:
		return service.ErrDailyLimitExceeded
	case weekly:
		return service.ErrWeeklyLimitExceeded
	case monthly:
		return service.ErrMonthlyLimitExceeded
	}
	return nil
}

func checkMuseKeyReservation(ctx context.Context, tx *sql.Tx, task *service.MuseVideoTask, pending float64) error {
	var quota, hours, day, week bool
	err := tx.QueryRowContext(ctx, `SELECT
		quota>0 AND quota_used+$4>quota,
		rate_limit_5h>0 AND (CASE WHEN window_5h_start>NOW()-INTERVAL '5 hours' THEN usage_5h ELSE 0 END)+$4>rate_limit_5h,
		rate_limit_1d>0 AND (CASE WHEN window_1d_start>NOW()-INTERVAL '1 day' THEN usage_1d ELSE 0 END)+$4>rate_limit_1d,
		rate_limit_7d>0 AND (CASE WHEN window_7d_start>NOW()-INTERVAL '7 days' THEN usage_7d ELSE 0 END)+$4>rate_limit_7d
		FROM api_keys WHERE id=$1 AND user_id=$2 AND group_id=$3 AND deleted_at IS NULL AND status='active'`,
		task.APIKeyID, task.UserID, task.GroupID, service.QuantizeUsageBillingAmount(pending)).Scan(&quota, &hours, &day, &week)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrAPIKeyNotFound
	}
	if err != nil {
		return err
	}
	switch {
	case quota:
		return service.ErrAPIKeyQuotaExhausted
	case hours:
		return service.ErrAPIKeyRateLimit5hExceeded
	case day:
		return service.ErrAPIKeyRateLimit1dExceeded
	case week:
		return service.ErrAPIKeyRateLimit7dExceeded
	}
	return nil
}

func (r *museVideoRepository) Accept(ctx context.Context, task *service.MuseVideoTask) error {
	result, err := r.db.ExecContext(ctx, `UPDATE muse_video_tasks
		SET upstream_id=$2,status=$3,response=$4::jsonb,next_poll_at=NOW()
		WHERE id=$1 AND status='submitting'`, task.ID, task.UpstreamID, task.Status, string(task.Response))
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err == nil && changed != 1 {
		return service.ErrMuseVideoNotFound
	}
	return err
}

func (r *museVideoRepository) Get(ctx context.Context, id string, userID, keyID, groupID int64) (*service.MuseVideoTask, error) {
	task, err := scanMuseVideoTask(r.db.QueryRowContext(ctx, `SELECT `+museColumns+` FROM muse_video_tasks
		WHERE id=$1 AND user_id=$2 AND api_key_id=$3 AND group_id=$4 AND expires_at>NOW()`, id, userID, keyID, groupID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrMuseVideoNotFound
	}
	return task, err
}

func (r *museVideoRepository) ClaimDue(ctx context.Context, limit int) ([]service.MuseVideoTask, error) {
	rows, err := r.db.QueryContext(ctx, `UPDATE muse_video_tasks SET next_poll_at=NOW()+INTERVAL '1 minute', poll_attempts=poll_attempts+1
		WHERE id IN (SELECT id FROM muse_video_tasks WHERE status IN ('submitting','queued','processing')
			AND next_poll_at<=NOW() ORDER BY next_poll_at LIMIT $1 FOR UPDATE SKIP LOCKED)
		RETURNING `+museColumns, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var tasks []service.MuseVideoTask
	for rows.Next() {
		task, err := scanMuseVideoTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, *task)
	}
	return tasks, rows.Err()
}

func (r *museVideoRepository) UpdateStatus(ctx context.Context, task *service.MuseVideoTask, nextPoll time.Time) error {
	_, err := r.db.ExecContext(ctx, `UPDATE muse_video_tasks SET status=$2,response=$3::jsonb,next_poll_at=$4
		WHERE id=$1 AND poll_attempts=$5 AND status IN ('submitting','queued','processing')`,
		task.ID, task.Status, string(task.Response), nextPoll, task.PollAttempts)
	return err
}

func (r *museVideoRepository) Complete(ctx context.Context, task *service.MuseVideoTask, usage *service.UsageLog, cmd *service.UsageBillingCommand) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var owner int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, task.UserID).Scan(&owner); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE muse_video_tasks SET status='completed',response=$2::jsonb,billed_cost=$4
		WHERE id=$1 AND status IN ('queued','processing') AND poll_attempts=$3`, task.ID, string(task.Response), task.PollAttempts, usage.ActualCost)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return false, err
	}
	if cmd != nil {
		cmd.Normalize()
		applied, err := r.billing.claimUsageBillingKey(ctx, tx, cmd)
		if err != nil {
			return false, err
		}
		if applied {
			billing := &service.UsageBillingApplyResult{Applied: true}
			if err := r.billing.applyUsageBillingEffects(ctx, tx, cmd, billing); err != nil {
				return false, err
			}
			wallet, bonus := billing.PrincipalDeducted, billing.BonusDeducted
			if cmd.SubscriptionID != nil {
				wallet = usage.ActualCost
			}
			usage.WalletCost, usage.BonusCost = &wallet, &bonus
		}
	}
	var canLog bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM api_keys WHERE id=$1)
		AND EXISTS(SELECT 1 FROM accounts WHERE id=$2)`, task.APIKeyID, task.AccountID).Scan(&canLog)
	if err != nil {
		return false, err
	}
	if canLog {
		if _, err := r.logs.createSingle(ctx, tx, usage); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *museVideoRepository) Cleanup(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM muse_video_tasks WHERE id IN (
		SELECT id FROM muse_video_tasks WHERE expires_at<=NOW() AND status IN ('completed','failed')
		ORDER BY expires_at LIMIT 500 FOR UPDATE SKIP LOCKED)`)
	return err
}
