package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestImageSubscriptionValidation(t *testing.T) {
	for _, n := range []int64{-1, MaxSubscriptionImages + 1} {
		require.Error(t, validateImageLimit(n))
	}
	for _, n := range []int64{0, 1, 1000, MaxSubscriptionImages} {
		require.NoError(t, validateImageLimit(n))
	}
	svc := &SubscriptionService{now: time.Now}
	limit := 1.0
	group := &Group{DailyLimitUSD: &limit}
	sub := &UserSubscription{ImageLimit: 1000, ImageUsage: 999, DailyUsageUSD: 100, Status: SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour)}
	maintenance, err := svc.ValidateAndCheckLimits(sub, group)
	require.NoError(t, err)
	require.False(t, maintenance, "image allowances do not reset in rolling windows")
	sub.ExpiresAt = time.Now().Add(-time.Second)
	_, err = svc.ValidateAndCheckLimits(sub, group)
	require.ErrorIs(t, err, ErrSubscriptionExpired)
}

type imageRenewRepo struct {
	UserSubscriptionRepository
	sub *UserSubscription
}

func (r *imageRenewRepo) GetByIDForUpdate(context.Context, int64) (*UserSubscription, error) {
	cp := *r.sub
	return &cp, nil
}
func (r *imageRenewRepo) GetByID(context.Context, int64) (*UserSubscription, error) {
	return r.sub, nil
}
func (r *imageRenewRepo) Update(_ context.Context, sub *UserSubscription) error {
	r.sub = sub
	return nil
}

func TestImageSubscriptionRenewal(t *testing.T) {
	now := time.Now()
	for _, expired := range []bool{false, true} {
		t.Run(map[bool]string{false: "active_adds", true: "expired_starts_fresh"}[expired], func(t *testing.T) {
			end := now.Add(time.Hour)
			if expired {
				end = now.Add(-time.Hour)
			}
			repo := &imageRenewRepo{sub: &UserSubscription{ID: 1, ImageLimit: 10, ImageUsage: 9, Status: SubscriptionStatusActive, StartsAt: now.Add(-time.Hour), ExpiresAt: end}}
			svc := &SubscriptionService{userSubRepo: repo, now: func() time.Time { return now }}
			sub, _, err := svc.renewImageSubscription(context.Background(), repo.sub, &AssignSubscriptionInput{ImageLimit: 5, ValidityDays: 30}, true)
			require.NoError(t, err)
			if expired {
				require.Equal(t, int64(5), sub.ImageLimit)
				require.Zero(t, sub.ImageUsage)
				require.Equal(t, now.AddDate(0, 0, 30), sub.ExpiresAt)
			} else {
				require.Equal(t, int64(15), sub.ImageLimit)
				require.Equal(t, int64(9), sub.ImageUsage)
				require.Equal(t, end.AddDate(0, 0, 30), sub.ExpiresAt)
			}
		})
	}
}

func TestImageSubscriptionCannotBecomeMoneySubscription(t *testing.T) {
	repo := &imageRenewRepo{sub: &UserSubscription{ImageLimit: 10, ExpiresAt: time.Now().Add(time.Hour)}}
	svc := &SubscriptionService{userSubRepo: repo, now: time.Now}
	_, _, err := svc.renewImageSubscription(context.Background(), repo.sub, &AssignSubscriptionInput{ValidityDays: 30}, true)
	require.Error(t, err)
	require.Equal(t, int64(10), repo.sub.ImageLimit)
}

type imageCommandCapture struct {
	UsageBillingRepository
	cmd *UsageBillingCommand
	err error
}

func (r *imageCommandCapture) Apply(_ context.Context, cmd *UsageBillingCommand) (*UsageBillingApplyResult, error) {
	r.cmd = cmd
	return nil, r.err
}

func TestImageSubscriptionUsesAdmissionIDForBilling(t *testing.T) {
	stop := errors.New("captured before apply")
	repo := &imageCommandCapture{err: stop}
	for _, id := range []string{"admission-one", "admission-two"} {
		ctx := WithInflightReservation(context.Background(), &InflightReservation{imageReservationID: id})
		usage := &UsageLog{ImageCount: 1, RequestID: "same-client-id"}
		_, err := applyUsageBilling(ctx, "same-client-id", usage, &postUsageBillingParams{Cost: &CostBreakdown{}, User: &User{ID: 1}, APIKey: &APIKey{ID: 1}, Account: &Account{ID: 1}, Subscription: &UserSubscription{ID: 1, ImageLimit: 10}, IsSubscriptionBill: true}, &billingDeps{}, repo)
		require.ErrorIs(t, err, stop)
		require.Equal(t, "image-subscription:"+id, repo.cmd.RequestID)
		require.Equal(t, repo.cmd.RequestID, usage.RequestID)
	}
}
