package service

import (
	"context"
	"fmt"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type RechargeSubscriptionParticipant struct {
	UserID         int64      `json:"user_id"`
	Email          string     `json:"email"`
	TotalRecharged float64    `json:"total_recharged"`
	GrantedAt      *time.Time `json:"granted_at"`
	SubscriptionID *int64     `json:"subscription_id"`
}

func (s *PaymentService) GetRechargeSubscriptionReport(ctx context.Context, campaignID int64, page, size int) (map[string]any, error) {
	cfg, err := readRechargeCampaign(ctx, s.entClient, campaignID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, infraerrors.NotFound("CAMPAIGN_NOT_FOUND", "活动不存在")
	}
	start, end, _ := rechargeCampaignBounds(*cfg)
	page = max(1, page)
	size = min(max(1, size), 100)
	cte := `WITH totals AS (SELECT o.user_id,SUM(` + qualifyingRechargeAmountSQL(cfg.Currency) + `) AS total FROM payment_orders o
 WHERE o.paid_at>=$2 AND o.paid_at<$3 AND ` + qualifyingRechargeFilterSQL + ` GROUP BY o.user_id), participants AS (
 SELECT COALESCE(t.user_id,g.user_id) AS user_id,COALESCE(t.total,0) AS total,g.created_at AS granted_at,g.subscription_id
 FROM totals t FULL OUTER JOIN (SELECT * FROM recharge_subscription_grants WHERE campaign_id=$1) g ON t.user_id=g.user_id) `
	rows, err := s.entClient.QueryContext(ctx, cte+`SELECT COUNT(*),COUNT(*) FILTER(WHERE total >= $5::numeric),COUNT(*) FILTER(WHERE granted_at IS NOT NULL) FROM participants`, cfg.ID, start, end, cfg.Currency, cfg.Threshold)
	if err != nil {
		return nil, err
	}
	var total, eligible, granted int64
	if !rows.Next() {
		err = rows.Err()
		_ = rows.Close()
		if err == nil {
			err = fmt.Errorf("missing recharge report totals")
		}
		return nil, err
	}
	err = rows.Scan(&total, &eligible, &granted)
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = s.entClient.QueryContext(ctx, cte+`SELECT p.user_id,COALESCE(u.email,''),p.total,p.granted_at,p.subscription_id FROM participants p LEFT JOIN users u ON u.id=p.user_id
 ORDER BY p.granted_at DESC NULLS LAST,p.total DESC,p.user_id LIMIT $5 OFFSET $6`, cfg.ID, start, end, cfg.Currency, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []RechargeSubscriptionParticipant{}
	for rows.Next() {
		var p RechargeSubscriptionParticipant
		if err := rows.Scan(&p.UserID, &p.Email, &p.TotalRecharged, &p.GrantedAt, &p.SubscriptionID); err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return map[string]any{"campaign": cfg, "total": total, "eligible_users": eligible, "granted_users": granted, "items": items, "page": page, "page_size": size}, rows.Err()
}
