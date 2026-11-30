package service

import (
	"context"
	"fmt"
)

// The payment sweeper repairs interrupted grants, including payments completed
// after an activity ended. Eligibility always uses the original paid_at date.
func (s *PaymentService) ReconcileRechargeSubscriptionRewards(ctx context.Context) (int, error) {
	if s == nil || s.configService == nil {
		return 0, nil
	}
	cfg, err := s.configService.GetPaymentConfig(ctx)
	if err != nil {
		return 0, err
	}
	if !cfg.RechargeSubscriptionRewardsEnabled {
		return 0, nil
	}
	rows, err := s.entClient.QueryContext(ctx, `SELECT `+rechargeCampaignColumns+` FROM recharge_subscription_campaigns WHERE enabled ORDER BY id`)
	if err != nil {
		return 0, err
	}
	campaigns := []RechargeSubscriptionCampaign{}
	for rows.Next() {
		campaign, scanErr := scanRechargeCampaign(rows)
		if scanErr != nil {
			_ = rows.Close()
			return 0, scanErr
		}
		campaigns = append(campaigns, campaign)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return 0, err
	}
	granted := 0
	var firstErr error
	for _, campaign := range campaigns {
		if !campaign.Enabled {
			continue
		}
		start, end, err := rechargeCampaignBounds(campaign)
		if err != nil {
			return granted, err
		}
		after := int64(0)
		for {
			rows, err := s.entClient.QueryContext(ctx, `SELECT o.user_id FROM payment_orders o JOIN users u ON u.id=o.user_id AND u.status='active' AND u.deleted_at IS NULL
 WHERE o.paid_at>=$2 AND o.paid_at<$3 AND `+qualifyingRechargeFilterSQL+` AND o.user_id>$6
 AND NOT EXISTS(SELECT 1 FROM recharge_subscription_grants g WHERE g.campaign_id=$1 AND g.user_id=o.user_id)
 GROUP BY o.user_id HAVING SUM(`+qualifyingRechargeAmountSQL(campaign.Currency)+`) >= $5::numeric ORDER BY o.user_id LIMIT 200`, campaign.ID, start, end, campaign.Currency, campaign.Threshold, after)
			if err != nil {
				return granted, err
			}
			ids := []int64{}
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					_ = rows.Close()
					return granted, err
				}
				ids = append(ids, id)
			}
			err = rows.Err()
			_ = rows.Close()
			if err != nil {
				return granted, err
			}
			for _, id := range ids {
				after = id
				applied, err := s.AutoGrantRechargeSubscription(ctx, id, campaign.ID)
				if err != nil {
					if firstErr == nil {
						firstErr = fmt.Errorf("campaign %d user %d: %w", campaign.ID, id, err)
					}
				} else if applied {
					granted++
				}
			}
			if len(ids) < 200 {
				break
			}
		}
	}
	return granted, firstErr
}
