package service

import (
	"context"
	"fmt"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/subscriptionplan"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// AssignAdminSubscription snapshots the plan like a purchase without charging.
// System grants retain their existing explicit allowance and duration.
func (s *SubscriptionService) AssignAdminSubscription(ctx context.Context, input *AssignSubscriptionInput) (*UserSubscription, error) {
	resolved, err := s.resolveAdminAssignmentPlan(ctx, input)
	if err != nil {
		return nil, err
	}
	return s.AssignSubscription(ctx, resolved)
}

// Recheck expiration under the quota row lock: an admin retry must never add
// another allowance after a concurrent request has already renewed the term.
func (s *SubscriptionService) renewAssignedImageSubscription(ctx context.Context, id int64, input *AssignSubscriptionInput) (*UserSubscription, bool, error) {
	err := s.withSubscriptionUpdateTx(ctx, func(txCtx context.Context) error {
		sub, err := s.userSubRepo.GetByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if sub.ImageLimit <= 0 {
			return ErrSubscriptionAssignConflict
		}
		if sub.Status == SubscriptionStatusSuspended {
			return ErrSubscriptionSuspended
		}
		now := time.Now()
		if s.now != nil {
			now = s.now()
		}
		if sub.Status != SubscriptionStatusExpired && sub.ExpiresAt.After(now) {
			if _, conflict := detectAssignSemanticConflict(sub, input); conflict {
				return ErrSubscriptionAssignConflict
			}
			return nil
		}
		days := normalizeAssignValidityDays(input.ValidityDays)
		expiry := now.AddDate(0, 0, days)
		if expiry.After(MaxExpiresAt) {
			expiry = MaxExpiresAt
		}
		renewed := renewedSubscriptionTerm(sub, input.Notes, now, expiry)
		renewed.ImageLimit, renewed.ImageUsage = input.ImageLimit, 0
		renewed.SourcePlanID, renewed.BaseValidityDays = input.SourcePlanID, days
		return s.userSubRepo.Update(txCtx, renewed)
	})
	if err != nil {
		return nil, false, err
	}
	s.maybeInvalidateAssignmentCaches(input.UserID, input.GroupID, false)
	sub, err := s.userSubRepo.GetByID(ctx, id)
	return sub, true, err
}

func (s *SubscriptionService) resolveAdminAssignmentPlan(ctx context.Context, input *AssignSubscriptionInput) (*AssignSubscriptionInput, error) {
	if input == nil {
		return nil, ErrSubscriptionNilInput
	}
	resolved := *input
	if s.entClient == nil {
		if input.SourcePlanID != nil {
			return nil, fmt.Errorf("subscription plan storage unavailable")
		}
		return &resolved, nil
	}
	query := s.entClient.SubscriptionPlan.Query().Where(subscriptionplan.GroupID(input.GroupID))
	if input.SourcePlanID != nil {
		query = query.Where(subscriptionplan.ID(*input.SourcePlanID))
	}
	plans, err := query.Limit(2).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("load assignment plan: %w", err)
	}
	if len(plans) == 0 {
		if input.SourcePlanID != nil {
			return nil, infraerrors.BadRequest("SUBSCRIPTION_PLAN_INVALID", "所选套餐不存在或不属于当前分组，请刷新后重选")
		}
		return &resolved, nil
	}
	if len(plans) > 1 {
		return nil, infraerrors.BadRequest("SUBSCRIPTION_PLAN_REQUIRED", "此分组有多个套餐，请选择要分配的套餐")
	}
	return s.applyAdminAssignmentPlan(ctx, &resolved, plans[0])
}

func (s *SubscriptionService) applyAdminAssignmentPlan(ctx context.Context, input *AssignSubscriptionInput, plan *dbent.SubscriptionPlan) (*AssignSubscriptionInput, error) {
	if err := validateImageLimit(plan.ImageLimit); err != nil {
		return nil, err
	}
	days := psComputeValidityDays(plan.ValidityDays, plan.ValidityUnit)
	if days < 1 || days > MaxValidityDays {
		return nil, infraerrors.BadRequest("SUBSCRIPTION_PLAN_INVALID", "套餐有效期无效，请先修改套餐")
	}
	group, err := s.groupRepo.GetByID(ctx, input.GroupID)
	if err != nil {
		return nil, err
	}
	if !group.IsSubscriptionType() {
		return nil, ErrGroupNotSubscriptionType
	}
	if plan.ImageLimit > 0 && !group.AllowImageGeneration {
		return nil, infraerrors.BadRequest("IMAGE_PLAN_GROUP_INVALID", "请选择已开启图片生成的订阅分组")
	}
	resolved := *input
	resolved.SourcePlanID = &plan.ID
	resolved.ValidityDays = days
	resolved.ImageLimit = plan.ImageLimit
	return &resolved, nil
}
