package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const MaxSubscriptionImages int64 = 1_000_000_000
const ImageReservationTTL = 15 * time.Minute

var ErrImageQuotaExceeded = infraerrors.TooManyRequests("IMAGE_QUOTA_EXHAUSTED", "生图订阅剩余张数不足或正在生成中，请等待任务完成或购买新的套餐")
var ErrImageSubscriptionOnly = infraerrors.Forbidden("IMAGE_SUBSCRIPTION_ONLY", "此订阅仅支持图片生成，请使用生图接口；WebSocket 和异步任务暂不支持按张订阅")

func validateImageLimit(limit int64) error {
	if limit < 0 || limit > MaxSubscriptionImages {
		return infraerrors.BadRequest("INVALID_IMAGE_LIMIT", "image limit must be an integer between 0 and 1000000000")
	}
	return nil
}

func (s *PaymentConfigService) validateImagePlanGroup(ctx context.Context, groupID, limit int64) error {
	if limit == 0 {
		return nil
	}
	g, err := s.entClient.Group.Get(ctx, groupID)
	if err != nil {
		return ErrGroupNotSubscriptionType
	}
	if g.SubscriptionType != SubscriptionTypeSubscription || !g.AllowImageGeneration {
		return infraerrors.BadRequest("IMAGE_PLAN_GROUP_INVALID", "请选择已开启图片生成的订阅分组")
	}
	return nil
}

// Renewals add images and validity to an active package. Expired packages start
// a fresh term; unused images do not carry across expiration. Lock the same row
// used by image admission and settlement so renewal cannot overwrite usage.
func (s *SubscriptionService) renewImageSubscription(ctx context.Context, previous *UserSubscription, input *AssignSubscriptionInput, deferred bool) (*UserSubscription, bool, error) {
	err := s.withSubscriptionUpdateTx(ctx, func(txCtx context.Context) error {
		sub, err := s.userSubRepo.GetByIDForUpdate(txCtx, previous.ID)
		if err != nil {
			return err
		}
		if (sub.ImageLimit > 0) != (input.ImageLimit > 0) {
			return infraerrors.Conflict("SUBSCRIPTION_QUOTA_TYPE_CONFLICT", "同一分组不能混用按张订阅和金额订阅，请选择独立生图分组")
		}
		if sub.Status == SubscriptionStatusSuspended {
			return ErrSubscriptionSuspended
		}
		days := normalizeAssignValidityDays(input.ValidityDays)
		now := s.now()
		if !sub.ExpiresAt.After(now) {
			sub = renewedSubscriptionTerm(sub, input.Notes, now, now.AddDate(0, 0, days))
			sub.ImageLimit, sub.ImageUsage = input.ImageLimit, 0
		} else {
			sub.ImageLimit += input.ImageLimit
			sub.ExpiresAt = sub.ExpiresAt.AddDate(0, 0, days)
			sub.Status = SubscriptionStatusActive
			sub.Notes = appendSubscriptionNotes(sub.Notes, input.Notes)
		}
		if sub.ImageLimit > MaxSubscriptionImages || sub.ExpiresAt.After(MaxExpiresAt) {
			return infraerrors.BadRequest("IMAGE_SUBSCRIPTION_LIMIT", "subscription exceeds the maximum allowance or validity")
		}
		sub.BaseValidityDays, sub.SourcePlanID = days, input.SourcePlanID
		return s.userSubRepo.Update(txCtx, sub)
	})
	if err != nil {
		return nil, false, err
	}
	s.maybeInvalidateAssignmentCaches(input.UserID, input.GroupID, deferred)
	sub, err := s.userSubRepo.GetByID(ctx, previous.ID)
	return sub, true, err
}

// Optional capability keeps existing subscription repository integrations compatible.
type ImageSubscriptionRepository interface {
	ReserveSubscriptionImages(context.Context, int64, int64) (string, error)
	ReleaseSubscriptionImages(context.Context, string) error
	RenewSubscriptionImages(context.Context, string) (bool, error)
}

func (s *SubscriptionService) ReserveImages(ctx context.Context, subscriptionID, count int64) (*InflightReservation, error) {
	repo, ok := s.userSubRepo.(ImageSubscriptionRepository)
	if !ok {
		return nil, ErrBillingServiceUnavailable
	}
	id, err := repo.ReserveSubscriptionImages(ctx, subscriptionID, count)
	if err != nil {
		return nil, err
	}
	r := &InflightReservation{requestID: id, imageReservationID: id, ttl: ImageReservationTTL}
	r.imageRelease = func(ctx context.Context) error { return repo.ReleaseSubscriptionImages(ctx, id) }
	r.refs.Store(1)
	r.startRenewal(imageReservationRenewer{repo: repo})
	return r, nil
}

type imageReservationRenewer struct{ repo ImageSubscriptionRepository }

func (r imageReservationRenewer) RenewInflightBalance(ctx context.Context, _ int64, id string, _ time.Duration) (bool, error) {
	return r.repo.RenewSubscriptionImages(ctx, id)
}

func ImageReservationIDFromContext(ctx context.Context) string {
	if r := InflightReservationFromContext(ctx); r != nil {
		return r.imageReservationID
	}
	return ""
}
