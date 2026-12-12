package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type redeemSubscriptionChoice struct {
	action         string
	subscriptionID int64
}

// Public redemption requires an explicit choice before changing an active term.
// Trusted payment/admin fulfillment retains its existing assignment semantics.
func (s *RedeemService) RedeemWithSubscriptionAction(ctx context.Context, userID int64, code, action string, subscriptionID int64) (*RedeemCode, error) {
	if action != "" && action != "extend" && action != "reset" || subscriptionID < 0 || action != "" && subscriptionID == 0 || action == "" && subscriptionID != 0 {
		return nil, infraerrors.BadRequest("REDEEM_SUBSCRIPTION_ACTION_INVALID", "请选择订阅操作后重试。")
	}
	return s.redeem(ctx, userID, code, enforceRedeemRateLimit, &redeemSubscriptionChoice{action, subscriptionID})
}

// Called in the same transaction as code consumption. The locked current row
// serializes different codes and concurrent renewals; a prompt rolls back use.
func (s *RedeemService) applyRedeemSubscriptionChoice(ctx context.Context, userID int64, code *RedeemCode, days int, choice *redeemSubscriptionChoice) (bool, error) {
	if s.subscriptionService == nil {
		return false, infraerrors.ServiceUnavailable("SUBSCRIPTION_UNAVAILABLE", "subscription service unavailable")
	}
	svc := s.subscriptionService
	sub, err := svc.userSubRepo.GetByUserIDAndGroupID(ctx, userID, *code.GroupID)
	if err != nil && !errors.Is(err, ErrSubscriptionNotFound) {
		return false, err
	}
	if sub == nil || errors.Is(err, ErrSubscriptionNotFound) {
		if choice.action != "" {
			return false, infraerrors.Conflict("REDEEM_SUBSCRIPTION_CHANGED", "订阅状态已变化，请重新兑换。")
		}
		return false, nil
	}
	sub, err = svc.userSubRepo.GetByIDForUpdate(ctx, sub.ID)
	if err != nil {
		return false, err
	}
	if sub.UserID != userID || sub.GroupID != *code.GroupID || sub.DeletedAt != nil {
		return false, ErrSubscriptionNotFound
	}
	if sub.Status != SubscriptionStatusActive && sub.Status != SubscriptionStatusExpired {
		return false, infraerrors.Conflict("SUBSCRIPTION_RESET_UNAVAILABLE", "订阅已暂停或撤销，请联系管理员。")
	}
	now := time.Now()
	if svc.now != nil {
		now = svc.now()
	}
	if choice.action == "" {
		if sub.ExpiresAt.After(now) {
			group, err := svc.groupRepo.GetByID(ctx, sub.GroupID)
			if err != nil {
				return false, err
			}
			return false, infraerrors.Conflict("REDEEM_SUBSCRIPTION_CHOICE_REQUIRED", "请选择重置订阅或增加订阅时长。").WithMetadata(map[string]string{
				"subscription_id": strconv.FormatInt(sub.ID, 10),
				"group_name":      group.Name,
				"validity_days":   strconv.Itoa(days),
				"expires_at":      sub.ExpiresAt.Format(time.RFC3339),
			})
		}
		return false, nil
	}
	if sub.ID != choice.subscriptionID {
		return false, infraerrors.Conflict("REDEEM_SUBSCRIPTION_CHANGED", "订阅状态已变化，请重新兑换。")
	}
	if choice.action == "extend" {
		return false, nil
	}
	group, err := svc.groupRepo.GetByID(ctx, sub.GroupID)
	if err != nil {
		return false, err
	}
	if !group.IsSubscriptionType() {
		return false, ErrGroupNotSubscriptionType
	}
	if err := resetSubscriptionTerm(sub, userID, *code.GroupID, days, now); err != nil {
		return false, err
	}
	sub.BaseValidityDays = days
	sub.SourcePlanID = nil
	sub.Notes = appendSubscriptionNotes(sub.Notes, fmt.Sprintf("通过兑换码 %s 重置订阅（%d天）", code.Code, days))
	if err := svc.userSubRepo.Update(ctx, sub); err != nil {
		return false, err
	}
	return true, nil
}
