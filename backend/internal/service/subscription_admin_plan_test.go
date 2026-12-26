package service

import (
	"context"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/stretchr/testify/require"
)

func adminPlanTestService(t *testing.T, rows *sqlmock.Rows) (*SubscriptionService, *subscriptionUserSubRepoStub, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	mock.ExpectQuery(`SELECT .*"subscription_plans"`).WillReturnRows(rows)
	repo := newSubscriptionUserSubRepoStub()
	return &SubscriptionService{entClient: client, userSubRepo: repo, groupRepo: &subscriptionGroupRepoStub{group: &Group{ID: 7, SubscriptionType: SubscriptionTypeSubscription, AllowImageGeneration: true}}, now: time.Now}, repo, mock
}

func adminPlanRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "group_id", "image_limit", "validity_days", "validity_unit"})
}

func TestAdminAssignmentDefaultsToPlanAndReplaysWithoutGrantingAgain(t *testing.T) {
	svc, repo, mock := adminPlanTestService(t, adminPlanRows().AddRow(9, 7, 1, 30, "days"))
	input := &AssignSubscriptionInput{UserID: 11, GroupID: 7, ValidityDays: 999, AssignedBy: 1}
	sub, err := svc.AssignAdminSubscription(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, int64(1), sub.ImageLimit)
	require.Equal(t, 30, sub.BaseValidityDays)
	require.Equal(t, sub.StartsAt.AddDate(0, 0, 30), sub.ExpiresAt)
	require.Equal(t, int64(9), *sub.SourcePlanID)
	mock.ExpectQuery(`SELECT .*"subscription_plans"`).WillReturnRows(adminPlanRows().AddRow(9, 7, 1, 30, "days"))
	again, err := svc.AssignAdminSubscription(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, sub.ExpiresAt, again.ExpiresAt)
	require.Equal(t, int64(1), again.ImageLimit)
	require.Equal(t, 1, repo.createCalls)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAdminBulkAssignmentUsesOnePlanSnapshotForAllUsers(t *testing.T) {
	svc, _, mock := adminPlanTestService(t, adminPlanRows().AddRow(9, 7, 25, 2, "weeks"))
	id := int64(9)
	result, err := svc.BulkAssignSubscription(context.Background(), &BulkAssignSubscriptionInput{UserIDs: []int64{11, 12}, GroupID: 7, SourcePlanID: &id, ValidityDays: 1})
	require.NoError(t, err)
	require.Equal(t, 2, result.CreatedCount)
	for _, sub := range result.Subscriptions {
		require.Equal(t, int64(25), sub.ImageLimit)
		require.Equal(t, 14, sub.BaseValidityDays)
		require.Equal(t, id, *sub.SourcePlanID)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAdminAssignmentRejectsAmbiguousOrMissingPlan(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(map[bool]string{false: "ambiguous", true: "missing_selected"}[explicit], func(t *testing.T) {
			rows := adminPlanRows()
			input := &AssignSubscriptionInput{UserID: 11, GroupID: 7}
			if explicit {
				id := int64(999)
				input.SourcePlanID = &id
			} else {
				rows.AddRow(9, 7, 1, 30, "days").AddRow(10, 7, 100, 1, "months")
			}
			svc, repo, mock := adminPlanTestService(t, rows)
			_, err := svc.AssignAdminSubscription(context.Background(), input)
			require.Error(t, err)
			require.Zero(t, repo.createCalls)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAdminAssignmentWithoutPlanRetainsExplicitDuration(t *testing.T) {
	svc, _, mock := adminPlanTestService(t, adminPlanRows())
	sub, err := svc.AssignAdminSubscription(context.Background(), &AssignSubscriptionInput{UserID: 11, GroupID: 7, ValidityDays: 12})
	require.NoError(t, err)
	require.Equal(t, 12, sub.BaseValidityDays)
	require.Zero(t, sub.ImageLimit)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAdminImageAssignmentRejectsExistingUnlimitedSubscription(t *testing.T) {
	svc, repo, mock := adminPlanTestService(t, adminPlanRows().AddRow(9, 7, 1, 30, "days"))
	repo.seed(&UserSubscription{ID: 1, UserID: 11, GroupID: 7, Status: SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour)})
	_, err := svc.AssignAdminSubscription(context.Background(), &AssignSubscriptionInput{UserID: 11, GroupID: 7})
	require.ErrorIs(t, err, ErrSubscriptionAssignConflict)
	require.Zero(t, repo.byID[1].ImageLimit)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestExpiredImageAssignmentStartsFreshAllowance(t *testing.T) {
	now := time.Now()
	id := int64(9)
	repo := newSubscriptionUserSubRepoStub()
	repo.seed(&UserSubscription{ID: 1, UserID: 11, GroupID: 7, ImageLimit: 1, ImageUsage: 1, Status: SubscriptionStatusExpired, SourcePlanID: &id, ExpiresAt: now.Add(-time.Hour)})
	svc := &SubscriptionService{userSubRepo: repo, groupRepo: &subscriptionGroupRepoStub{group: &Group{ID: 7, SubscriptionType: SubscriptionTypeSubscription}}, now: func() time.Time { return now }}
	sub, err := svc.AssignSubscription(context.Background(), &AssignSubscriptionInput{UserID: 11, GroupID: 7, ImageLimit: 2, ValidityDays: 30, SourcePlanID: &id})
	require.NoError(t, err)
	require.Equal(t, int64(2), sub.ImageLimit)
	require.Zero(t, sub.ImageUsage)
	require.Equal(t, now.AddDate(0, 0, 30), sub.ExpiresAt)
}

func TestImageAssignmentRetryAfterConcurrentRenewalDoesNotAddAgain(t *testing.T) {
	now := time.Now()
	id := int64(9)
	repo := newSubscriptionUserSubRepoStub()
	repo.seed(&UserSubscription{ID: 1, UserID: 11, GroupID: 7, SourcePlanID: &id, ImageLimit: 2, ImageUsage: 1, Status: SubscriptionStatusActive, StartsAt: now, ExpiresAt: now.AddDate(0, 0, 30)})
	svc := &SubscriptionService{userSubRepo: repo, now: func() time.Time { return now }}
	sub, _, err := svc.renewAssignedImageSubscription(context.Background(), 1, &AssignSubscriptionInput{UserID: 11, GroupID: 7, SourcePlanID: &id, ImageLimit: 2, ValidityDays: 30})
	require.NoError(t, err)
	require.Equal(t, int64(2), sub.ImageLimit)
	require.Equal(t, int64(1), sub.ImageUsage)
	require.Equal(t, now.AddDate(0, 0, 30), sub.ExpiresAt)
}
