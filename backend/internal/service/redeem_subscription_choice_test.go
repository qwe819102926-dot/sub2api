package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/redeemcode"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestRedeemSubscriptionChoiceUsesLockedCurrentTerm(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	for _, action := range []string{"", "extend", "reset", "wrong target", "suspended", "expired", "read failure", "lock failure"} {
		t.Run(action, func(t *testing.T) {
			planID := int64(8)
			sub := UserSubscription{ID: 7, UserID: 11, GroupID: 13, Status: SubscriptionStatusActive,
				StartsAt: now.AddDate(0, 0, -5), ExpiresAt: now.AddDate(0, 0, 60),
				BaseValidityDays: 60, SourcePlanID: &planID, Notes: "original",
				DailyUsageUSD: 2, WeeklyUsageUSD: 4, MonthlyUsageUSD: 9,
				DailyTokenUsage: 10, WeeklyTokenUsage: 20, MonthlyTokenUsage: 30}
			if action == "suspended" {
				sub.Status = SubscriptionStatusSuspended
			}
			if action == "expired" {
				sub.ExpiresAt = now.Add(-time.Hour)
			}
			stale := sub
			stale.ExpiresAt = now.Add(-time.Hour)
			repo := &lockingRenewalRepo{stale: stale, current: sub}
			var userRepo UserSubscriptionRepository = repo
			if action == "read failure" {
				userRepo = &redeemChoiceReadFailureRepo{UserSubscriptionRepository: repo}
			}
			if action == "lock failure" {
				userRepo = &failingReductionLockRepo{lockingRenewalRepo: repo, err: errors.New("lock failed")}
			}
			subs := NewSubscriptionService(&subscriptionGroupRepoStub{group: &Group{ID: 13, Name: "DeepSeek invitation", SubscriptionType: SubscriptionTypeSubscription}}, userRepo, nil, nil, nil)
			subs.now = func() time.Time { return now }
			t.Cleanup(subs.Stop)
			svc := &RedeemService{subscriptionService: subs}
			choice := &redeemSubscriptionChoice{action: action, subscriptionID: 7}
			if action == "" || action == "expired" {
				choice = &redeemSubscriptionChoice{}
			}
			if action == "wrong target" {
				choice = &redeemSubscriptionChoice{action: "reset", subscriptionID: 99}
			}
			groupID := int64(13)
			code := &RedeemCode{Code: "CODE", GroupID: &groupID}
			handled, err := svc.applyRedeemSubscriptionChoice(context.Background(), 11, code, 30, choice)
			switch action {
			case "":
				require.Equal(t, "REDEEM_SUBSCRIPTION_CHOICE_REQUIRED", infraerrors.Reason(err))
				require.Equal(t, sub.ExpiresAt.Format(time.RFC3339), infraerrors.FromError(err).Metadata["expires_at"])
				require.Equal(t, "30", infraerrors.FromError(err).Metadata["validity_days"])
			case "reset":
				require.NoError(t, err)
				require.True(t, handled)
				require.Equal(t, now, repo.current.StartsAt)
				require.Equal(t, now.AddDate(0, 0, 30), repo.current.ExpiresAt)
				require.Equal(t, 30, repo.current.BaseValidityDays)
				require.Nil(t, repo.current.SourcePlanID)
				require.Zero(t, repo.current.DailyUsageUSD+repo.current.WeeklyUsageUSD+repo.current.MonthlyUsageUSD)
				require.Zero(t, repo.current.DailyTokenUsage+repo.current.WeeklyTokenUsage+repo.current.MonthlyTokenUsage)
				require.Equal(t, now, *repo.current.WeeklyWindowStart)
				require.Equal(t, now, *repo.current.MonthlyWindowStart)
				require.Contains(t, repo.current.Notes, "original")
				require.Contains(t, repo.current.Notes, "CODE")
			case "extend", "expired":
				require.NoError(t, err)
				require.False(t, handled)
				_, _, err = subs.assignOrExtendSubscription(context.Background(), &AssignSubscriptionInput{UserID: 11, GroupID: 13, ValidityDays: 30}, true)
				require.NoError(t, err)
				if action == "extend" {
					require.Equal(t, sub.ExpiresAt.AddDate(0, 0, 30), repo.current.ExpiresAt)
					require.Equal(t, sub.MonthlyUsageUSD, repo.current.MonthlyUsageUSD)
					require.Equal(t, sub.MonthlyTokenUsage, repo.current.MonthlyTokenUsage)
				} else {
					require.Equal(t, now.AddDate(0, 0, 30), repo.current.ExpiresAt)
					require.Zero(t, repo.current.MonthlyUsageUSD)
				}
			default:
				require.Error(t, err)
			}
			if action != "reset" && action != "extend" && action != "expired" {
				require.Equal(t, sub, repo.current)
			}
		})
	}
}

type redeemChoiceReadFailureRepo struct{ UserSubscriptionRepository }

func (*redeemChoiceReadFailureRepo) GetByUserIDAndGroupID(context.Context, int64, int64) (*UserSubscription, error) {
	return nil, errors.New("database unavailable")
}

type choiceUserRepo struct{ UserRepository }

func (choiceUserRepo) GetByID(context.Context, int64) (*User, error) { return &User{ID: 11}, nil }

// Simulate the conditional SQL update used by the real redeem repository.
type transactionalChoiceCodeRepo struct{ *redeemRejectRepo }

func (r transactionalChoiceCodeRepo) Use(ctx context.Context, id, userID int64) error {
	tx := dbent.TxFromContext(ctx)
	_, err := tx.Client().RedeemCode.Update().Where(redeemcode.IDEQ(id), redeemcode.StatusEQ(StatusUnused)).SetStatus(StatusUsed).SetUsedBy(userID).Save(ctx)
	return err
}

func TestRedeemSubscriptionPromptRollsBackCodeConsumption(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Cleanup(func() { _ = client.Close() })
	groupID := int64(13)
	repo := transactionalChoiceCodeRepo{&redeemRejectRepo{code: RedeemCode{ID: 1, Code: "CODE", Type: RedeemTypeSubscription, Status: StatusUnused, GroupID: &groupID, ValidityDays: 30}}}
	sub := UserSubscription{ID: 7, UserID: 11, GroupID: 13, Status: SubscriptionStatusActive, ExpiresAt: time.Now().AddDate(0, 0, 10)}
	subs := NewSubscriptionService(paidResetGroupRepo{}, &lockingRenewalRepo{stale: sub, current: sub}, nil, nil, nil)
	t.Cleanup(subs.Stop)
	svc := NewRedeemService(repo, choiceUserRepo{}, subs, nil, nil, client, nil, nil)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "redeem_codes"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectRollback()
	_, err = svc.RedeemWithSubscriptionAction(context.Background(), 11, "CODE", "", 0)
	require.Equal(t, "REDEEM_SUBSCRIPTION_CHOICE_REQUIRED", infraerrors.Reason(err), "%v", err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRedeemSubscriptionRejectsInvalidChoiceBeforeUse(t *testing.T) {
	svc := &RedeemService{}
	for _, choice := range []redeemSubscriptionChoice{{"reset", 0}, {"extend", -1}, {"unknown", 7}, {"", 7}} {
		_, err := svc.RedeemWithSubscriptionAction(context.Background(), 11, "CODE", choice.action, choice.subscriptionID)
		require.Equal(t, "REDEEM_SUBSCRIPTION_ACTION_INVALID", infraerrors.Reason(err))
	}
}
