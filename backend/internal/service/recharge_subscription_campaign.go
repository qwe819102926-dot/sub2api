package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const SettingRechargeSubscriptionRewardsEnabled = "RECHARGE_SUBSCRIPTION_REWARDS_ENABLED"
const rechargeCampaignConfigLock int64 = 772038129

type RechargeSubscriptionCampaign struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	Enabled       bool    `json:"enabled"`
	RulesLocked   bool    `json:"rules_locked"`
	StartDate     string  `json:"start_date"`
	EndDate       string  `json:"end_date"`
	Threshold     float64 `json:"threshold"`
	Currency      string  `json:"currency"`
	RewardGroupID int64   `json:"reward_group_id"`
	RewardDays    int     `json:"reward_days"`
}
type RechargeSubscriptionRewardGroup struct {
	Name          string   `json:"name"`
	DailyLimit    *float64 `json:"daily_limit_usd"`
	WeeklyLimit   *float64 `json:"weekly_limit_usd"`
	MonthlyLimit  *float64 `json:"monthly_limit_usd"`
	DailyTokens   *int64   `json:"daily_token_limit"`
	WeeklyTokens  *int64   `json:"weekly_token_limit"`
	MonthlyTokens *int64   `json:"monthly_token_limit"`
}
type RechargeSubscriptionStatus struct {
	Campaign       RechargeSubscriptionCampaign     `json:"campaign"`
	TotalRecharged float64                          `json:"total_recharged"`
	Granted        bool                             `json:"granted"`
	SubscriptionID *int64                           `json:"subscription_id"`
	GrantedAt      *time.Time                       `json:"granted_at"`
	RewardGroup    *RechargeSubscriptionRewardGroup `json:"reward_group,omitempty"`
}

// User-facing dates are inclusive Shanghai calendar dates. SQL uses [start,end).
func rechargeCampaignBounds(cfg RechargeSubscriptionCampaign) (time.Time, time.Time, error) {
	start, err := time.ParseInLocation("2006-01-02", cfg.StartDate, dailyCheckinLocation)
	if err != nil || len(cfg.StartDate) != 10 || start.Year() < 2020 || start.Year() > 2200 {
		return time.Time{}, time.Time{}, infraerrors.BadRequest("INVALID_CAMPAIGN_DATES", "活动日期格式应为 YYYY-MM-DD")
	}
	last, err := time.ParseInLocation("2006-01-02", cfg.EndDate, dailyCheckinLocation)
	if err != nil || len(cfg.EndDate) != 10 || last.Before(start) || last.Year() > 2200 {
		return time.Time{}, time.Time{}, infraerrors.BadRequest("INVALID_CAMPAIGN_DATES", "结束日期不能早于开始日期")
	}
	return start, last.AddDate(0, 0, 1), nil
}
func validateRechargeCampaign(cfg *RechargeSubscriptionCampaign) error {
	cfg.Title = strings.TrimSpace(cfg.Title)
	if cfg.ID < 0 || cfg.Title == "" || len([]rune(cfg.Title)) > 100 {
		return infraerrors.BadRequest("INVALID_CAMPAIGN_CONFIG", "活动名称不能为空且不能超过100字")
	}
	if _, _, err := rechargeCampaignBounds(*cfg); err != nil {
		return err
	}
	currency, err := payment.NormalizePaymentCurrency(cfg.Currency)
	if err != nil {
		return infraerrors.BadRequest("INVALID_CAMPAIGN_CONFIG", "请选择有效的充值币种")
	}
	cfg.Currency = currency
	if cfg.Threshold <= 0 || math.IsNaN(cfg.Threshold) || math.IsInf(cfg.Threshold, 0) || cfg.Threshold > 1e9 || cfg.RewardDays < 1 || cfg.RewardDays > MaxValidityDays {
		return infraerrors.BadRequest("INVALID_CAMPAIGN_CONFIG", "充值门槛或订阅天数无效")
	}
	if !decimal.NewFromFloat(cfg.Threshold).Equal(decimal.NewFromFloat(cfg.Threshold).Round(int32(payment.CurrencyMaxFractionDigits(cfg.Currency)))) {
		return infraerrors.BadRequest("INVALID_CAMPAIGN_CONFIG", "充值门槛小数位数超出币种精度")
	}
	return nil
}

const rechargeCampaignColumns = `id,title,enabled,starts_at,ends_at,threshold,currency,reward_group_id,reward_days,(rules_locked OR (enabled AND starts_at<=NOW())) AS rules_locked`

func scanRechargeCampaign(rows *sql.Rows) (RechargeSubscriptionCampaign, error) {
	var cfg RechargeSubscriptionCampaign
	var start, end time.Time
	err := rows.Scan(&cfg.ID, &cfg.Title, &cfg.Enabled, &start, &end, &cfg.Threshold, &cfg.Currency, &cfg.RewardGroupID, &cfg.RewardDays, &cfg.RulesLocked)
	cfg.StartDate = start.In(dailyCheckinLocation).Format("2006-01-02")
	cfg.EndDate = end.In(dailyCheckinLocation).AddDate(0, 0, -1).Format("2006-01-02")
	return cfg, err
}
func readRechargeCampaign(ctx context.Context, client *dbent.Client, id int64) (*RechargeSubscriptionCampaign, error) {
	rows, err := client.QueryContext(ctx, `SELECT `+rechargeCampaignColumns+` FROM recharge_subscription_campaigns WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return nil, rows.Err()
	}
	cfg, err := scanRechargeCampaign(rows)
	if err != nil {
		return nil, err
	}
	return &cfg, rows.Err()
}
func lockRechargeCampaignConfig(ctx context.Context, client *dbent.Client, shared bool) error {
	query := `SELECT pg_advisory_xact_lock($1)`
	if shared {
		query = `SELECT pg_advisory_xact_lock_shared($1)`
	}
	rows, err := client.QueryContext(ctx, query, rechargeCampaignConfigLock)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
	}
	return rows.Err()
}

func (s *PaymentService) ListRechargeSubscriptionCampaigns(ctx context.Context) ([]RechargeSubscriptionCampaign, error) {
	rows, err := s.entClient.QueryContext(ctx, `SELECT `+rechargeCampaignColumns+` FROM recharge_subscription_campaigns ORDER BY id DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []RechargeSubscriptionCampaign{}
	for rows.Next() {
		cfg, err := scanRechargeCampaign(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, cfg)
	}
	return items, rows.Err()
}

func (s *PaymentService) validateRechargeRewardGroup(ctx context.Context, client *dbent.Client, id int64) error {
	if s.groupRepo == nil {
		return fmt.Errorf("group repository unavailable")
	}
	group, err := s.groupRepo.GetByID(ctx, id)
	if err != nil || group == nil || !group.IsSubscriptionType() || group.Status != StatusActive {
		return infraerrors.BadRequest("INVALID_REWARD_GROUP", "请选择有效的活动专用订阅分组")
	}
	if !group.HasDailyLimit() && !group.HasWeeklyLimit() && !group.HasMonthlyLimit() && !group.HasTokenLimits() {
		return infraerrors.BadRequest("INVALID_REWARD_GROUP", "请先为奖励分组设置额度限制")
	}
	var count float64
	if err := querySingleFloat(ctx, client, `SELECT COUNT(*) FROM subscription_plans WHERE group_id=$1`, &count, id); err != nil {
		return err
	}
	if count > 0 {
		return infraerrors.BadRequest("INVALID_REWARD_GROUP", "请使用未绑定付费套餐的活动专用订阅分组")
	}
	return nil
}

func (s *PaymentService) SaveRechargeSubscriptionCampaign(ctx context.Context, cfg RechargeSubscriptionCampaign) (*RechargeSubscriptionCampaign, error) {
	if err := validateRechargeCampaign(&cfg); err != nil {
		return nil, err
	}
	start, end, _ := rechargeCampaignBounds(cfg)
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	if err := lockRechargeCampaignConfig(ctx, client, false); err != nil {
		return nil, err
	}
	var existing *RechargeSubscriptionCampaign
	if cfg.ID > 0 {
		existing, err = readRechargeCampaign(ctx, client, cfg.ID)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, infraerrors.NotFound("CAMPAIGN_NOT_FOUND", "活动不存在")
		}
	}
	changed := true
	cfg.RulesLocked = false
	if existing != nil {
		cfg.RulesLocked = existing.RulesLocked
		originalEnabled := existing.Enabled
		existing.Enabled = cfg.Enabled
		changed = *existing != cfg
		existing.Enabled = originalEnabled
		if existing.RulesLocked && changed {
			return nil, infraerrors.Conflict("CAMPAIGN_RULES_FROZEN", "已开始活动的日期、门槛和奖励已固定，可暂停或新建活动")
		}
	}
	cfg.RulesLocked = cfg.RulesLocked || (cfg.Enabled && !start.After(time.Now()))
	if (existing == nil || changed) && !end.After(time.Now()) {
		return nil, infraerrors.BadRequest("INVALID_CAMPAIGN_DATES", "新建或修改活动的结束日期不能已过期")
	}
	if cfg.Enabled || changed && cfg.RewardGroupID > 0 {
		if err := s.validateRechargeRewardGroup(dbent.NewTxContext(ctx, tx), client, cfg.RewardGroupID); err != nil {
			return nil, err
		}
	}
	if cfg.Enabled {
		var count float64
		if err := querySingleFloat(ctx, client, `SELECT COUNT(*) FROM recharge_subscription_campaigns WHERE id<>$1 AND enabled AND currency=$2 AND starts_at<$4 AND ends_at>$3`, &count, cfg.ID, cfg.Currency, start, end); err != nil {
			return nil, err
		}
		if count > 0 {
			return nil, infraerrors.Conflict("CAMPAIGN_OVERLAP", "同币种启用活动的日期不能重叠，请先调整或暂停已有活动")
		}
	}
	args := []any{cfg.Title, cfg.Enabled, start, end, cfg.Threshold, cfg.Currency, cfg.RewardGroupID, cfg.RewardDays}
	if existing == nil {
		args = append(args, cfg.RulesLocked)
		rows, err := client.QueryContext(ctx, `INSERT INTO recharge_subscription_campaigns(title,enabled,starts_at,ends_at,threshold,currency,reward_group_id,reward_days,rules_locked) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, args...)
		if err != nil {
			return nil, err
		}
		if !rows.Next() {
			_ = rows.Close()
			return nil, fmt.Errorf("missing campaign id")
		}
		err = rows.Scan(&cfg.ID)
		_ = rows.Close()
		if err != nil {
			return nil, err
		}
	} else {
		args = append(args, cfg.ID, cfg.RulesLocked)
		if _, err := client.ExecContext(ctx, `UPDATE recharge_subscription_campaigns SET title=$1,enabled=$2,starts_at=$3,ends_at=$4,threshold=$5,currency=$6,reward_group_id=$7,reward_days=$8,rules_locked=$10,updated_at=NOW() WHERE id=$9`, args...); err != nil {
			return nil, err
		}
	}
	if _, err := client.ExecContext(ctx, `INSERT INTO settings(key,value,updated_at) VALUES($1,CASE WHEN EXISTS(SELECT 1 FROM recharge_subscription_campaigns WHERE enabled) THEN 'true' ELSE 'false' END,NOW()) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value,updated_at=NOW()`, SettingRechargeSubscriptionRewardsEnabled); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func qualifyingRechargeAmountSQL(currency string) string {
	return fmt.Sprintf(`CASE WHEN o.status='REFUNDED' OR o.amount<=0 THEN 0
 ELSE o.pay_amount-ROUND(o.pay_amount*LEAST(1,GREATEST(0,o.refund_amount/o.amount)),%d) END`, payment.CurrencyMaxFractionDigits(currency))
}

const qualifyingRechargeFilterSQL = `o.order_type='balance' AND o.completed_at IS NOT NULL AND o.paid_at IS NOT NULL AND o.pay_amount>0 AND o.paid_at<=NOW()
 AND o.status IN ('COMPLETED','PARTIALLY_REFUNDED','REFUNDED','REFUND_REQUESTED','REFUNDING','REFUND_PENDING','REFUND_FAILED')
 AND COALESCE(NULLIF(o.provider_snapshot->>'currency',''),'CNY')=$4`

func rechargeCampaignTotal(ctx context.Context, client *dbent.Client, userID int64, cfg RechargeSubscriptionCampaign) (decimal.Decimal, error) {
	start, end, err := rechargeCampaignBounds(cfg)
	if err != nil {
		return decimal.Zero, err
	}
	rows, err := client.QueryContext(ctx, `SELECT COALESCE(SUM(`+qualifyingRechargeAmountSQL(cfg.Currency)+`),0)::text FROM payment_orders o WHERE o.user_id=$1 AND o.paid_at>=$2 AND o.paid_at<$3 AND `+qualifyingRechargeFilterSQL, userID, start, end, cfg.Currency)
	if err != nil {
		return decimal.Zero, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return decimal.Zero, fmt.Errorf("missing recharge total")
	}
	var raw string
	if err := rows.Scan(&raw); err != nil {
		return decimal.Zero, err
	}
	value, err := decimal.NewFromString(raw)
	if err != nil {
		return decimal.Zero, err
	}
	return value, rows.Err()
}

// Payment completion, recovery and progress reads share this transactional grant.
// Both the subscription mutation and unique campaign/user record commit together.
func (s *PaymentService) AutoGrantRechargeSubscription(ctx context.Context, userID, campaignID int64) (bool, error) {
	if s.subscriptionSvc == nil {
		return false, fmt.Errorf("subscription service unavailable")
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	txCtx := dbent.NewTxContext(ctx, tx)
	if err := lockRechargeCampaignConfig(ctx, client, true); err != nil {
		return false, err
	}
	cfg, err := readRechargeCampaign(ctx, client, campaignID)
	if err != nil {
		return false, err
	}
	if cfg == nil || !cfg.Enabled {
		return false, nil
	}
	start, _, _ := rechargeCampaignBounds(*cfg)
	if start.After(time.Now()) {
		return false, nil
	}
	rows, err := client.QueryContext(ctx, `SELECT id FROM users WHERE id=$1 AND status='active' AND deleted_at IS NULL FOR UPDATE`, userID)
	if err != nil {
		return false, err
	}
	exists := rows.Next()
	rowErr := rows.Err()
	_ = rows.Close()
	if rowErr != nil {
		return false, rowErr
	}
	if !exists {
		return false, nil
	}
	var count float64
	if err := querySingleFloat(ctx, client, `SELECT COUNT(*) FROM recharge_subscription_grants WHERE campaign_id=$1 AND user_id=$2`, &count, cfg.ID, userID); err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	total, err := rechargeCampaignTotal(ctx, client, userID, *cfg)
	if err != nil {
		return false, err
	}
	if total.LessThan(decimal.NewFromFloat(cfg.Threshold)) {
		return false, nil
	}
	if err := s.validateRechargeRewardGroup(txCtx, client, cfg.RewardGroupID); err != nil {
		return false, err
	}
	existing, err := s.subscriptionSvc.userSubRepo.GetByUserIDAndGroupID(txCtx, userID, cfg.RewardGroupID)
	if err != nil && !errors.Is(err, ErrSubscriptionNotFound) {
		return false, err
	}
	if existing != nil && (existing.SourcePlanID != nil || existing.Status == SubscriptionStatusSuspended) {
		return false, infraerrors.Conflict("REWARD_SUBSCRIPTION_CONFLICT", "奖励分组存在付费或暂停订阅，请联系管理员")
	}
	sub, _, err := s.subscriptionSvc.assignOrExtendSubscription(txCtx, &AssignSubscriptionInput{UserID: userID, GroupID: cfg.RewardGroupID, ValidityDays: cfg.RewardDays, Notes: fmt.Sprintf("recharge campaign %d", cfg.ID)}, true)
	if err != nil {
		return false, err
	}
	if _, err := client.ExecContext(ctx, `INSERT INTO recharge_subscription_grants(campaign_id,user_id,subscription_id,group_id,validity_days,currency,qualifying_amount) VALUES($1,$2,$3,$4,$5,$6,$7)`, cfg.ID, userID, sub.ID, cfg.RewardGroupID, cfg.RewardDays, cfg.Currency, total.String()); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if err := s.subscriptionSvc.invalidateSubscriptionCaches(userID, cfg.RewardGroupID); err != nil {
		slog.Warn("recharge subscription reward cache invalidation failed", "user_id", userID, "campaign_id", cfg.ID, "error", err)
	}
	return true, nil
}

func (s *PaymentService) completeRechargeSubscriptionReward(ctx context.Context, order *dbent.PaymentOrder) {
	if s == nil || s.configService == nil || order == nil || order.OrderType != payment.OrderTypeBalance || order.PaidAt == nil {
		return
	}
	cfg, err := s.configService.GetPaymentConfig(ctx)
	if err != nil {
		slog.Error("load recharge reward switch failed", "error", err)
		return
	}
	if !cfg.RechargeSubscriptionRewardsEnabled {
		return
	}
	rows, err := s.entClient.QueryContext(ctx, `SELECT id FROM recharge_subscription_campaigns WHERE enabled AND starts_at<=$1 AND ends_at>$1 AND currency=$2`, *order.PaidAt, PaymentOrderCurrency(order))
	if err != nil {
		slog.Error("load recharge campaigns failed", "order_id", order.ID, "error", err)
		return
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	if err == nil {
		err = rows.Err()
	}
	_ = rows.Close()
	if err != nil {
		slog.Error("load recharge campaigns failed", "order_id", order.ID, "error", err)
		return
	}
	for _, id := range ids {
		if _, err := s.AutoGrantRechargeSubscription(ctx, order.UserID, id); err != nil {
			slog.Error("recharge subscription reward pending automatic recovery", "order_id", order.ID, "campaign_id", id, "error", err)
		}
	}
}

func (s *PaymentService) GetRechargeSubscriptionStatuses(ctx context.Context, userID int64) ([]RechargeSubscriptionStatus, error) {
	rows, err := s.entClient.QueryContext(ctx, `SELECT `+rechargeCampaignColumns+` FROM recharge_subscription_campaigns c WHERE (c.enabled AND c.ends_at>NOW()) OR EXISTS(SELECT 1 FROM recharge_subscription_grants g WHERE g.campaign_id=c.id AND g.user_id=$1)
 ORDER BY CASE WHEN enabled AND starts_at<=NOW() AND ends_at>NOW() THEN 0 WHEN enabled AND starts_at>NOW() THEN 1 ELSE 2 END,id DESC LIMIT 20`, userID)
	if err != nil {
		return nil, err
	}
	campaigns := []RechargeSubscriptionCampaign{}
	for rows.Next() {
		cfg, err := scanRechargeCampaign(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		campaigns = append(campaigns, cfg)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	result := []RechargeSubscriptionStatus{}
	for _, cfg := range campaigns {
		if cfg.Enabled {
			if _, err := s.AutoGrantRechargeSubscription(ctx, userID, cfg.ID); err != nil {
				slog.Warn("recharge subscription reward deferred", "user_id", userID, "campaign_id", cfg.ID, "error", err)
			}
		}
		status := RechargeSubscriptionStatus{Campaign: cfg}
		total, err := rechargeCampaignTotal(ctx, s.entClient, userID, cfg)
		if err != nil {
			return nil, err
		}
		status.TotalRecharged, _ = total.Float64()
		rows, err := s.entClient.QueryContext(ctx, `SELECT subscription_id,created_at FROM recharge_subscription_grants WHERE campaign_id=$1 AND user_id=$2`, cfg.ID, userID)
		if err != nil {
			return nil, err
		}
		if rows.Next() {
			var id int64
			var at time.Time
			if err := rows.Scan(&id, &at); err != nil {
				_ = rows.Close()
				return nil, err
			}
			status.Granted = true
			status.SubscriptionID = &id
			status.GrantedAt = &at
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, err
		}
		if s.groupRepo != nil {
			if g, err := s.groupRepo.GetByID(ctx, cfg.RewardGroupID); err == nil && g != nil {
				status.RewardGroup = &RechargeSubscriptionRewardGroup{Name: g.Name, DailyLimit: g.DailyLimitUSD, WeeklyLimit: g.WeeklyLimitUSD, MonthlyLimit: g.MonthlyLimitUSD, DailyTokens: g.DailyTokenLimit, WeeklyTokens: g.WeeklyTokenLimit, MonthlyTokens: g.MonthlyTokenLimit}
			}
		}
		result = append(result, status)
	}
	return result, nil
}
