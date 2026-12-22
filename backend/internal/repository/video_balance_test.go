//go:build unit

package repository

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestVideoSettlementUsesOnlyPrincipal(t *testing.T) {
	for _, overdraft := range []bool{false, true} {
		t.Run(map[bool]string{false: "funded", true: "concurrent spending"}[overdraft], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			mock.ExpectBegin()
			tx, err := db.BeginTx(context.Background(), nil)
			require.NoError(t, err)
			query := mock.ExpectQuery(conditionalBalanceDeductSQL).WithArgs(0.12, int64(42))
			if overdraft {
				query.WillReturnError(sql.ErrNoRows)
				mock.ExpectQuery(overdraftBalanceDeductSQL).WithArgs(0.12, int64(42)).
					WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(-0.02))
			} else {
				query.WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(1.88))
			}
			mock.ExpectQuery(apiKeyQuotaIncrementSQL).WithArgs(0.12, int64(7), service.StatusAPIKeyActive, service.StatusAPIKeyQuotaExhausted).
				WillReturnRows(sqlmock.NewRows([]string{"exhausted"}).AddRow(false))
			mock.ExpectRollback()
			result := &service.UsageBillingApplyResult{}
			err = (&usageBillingRepository{settingRepo: usageBillingBonusRateSetting{}}).applyUsageBillingEffects(context.Background(), tx, &service.UsageBillingCommand{
				UserID: 42, APIKeyID: 7, VideoCount: 1, BalanceCost: 0.12, APIKeyQuotaCost: 0.12,
			}, result)
			require.NoError(t, err)
			require.Equal(t, 0.0, result.BonusDeducted)
			require.Equal(t, 0.12, result.PrincipalDeducted)
			require.Equal(t, 0.12, result.BalanceDeducted)
			require.Equal(t, overdraft, result.BalanceOverdrafted)
			require.NoError(t, tx.Rollback())
			// No promotional-wallet query or update is permitted by this expectation set.
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestMuseReservationRequiresPrincipalForAllPendingVideos(t *testing.T) {
	for _, balance := range []float64{0, 0.15, 0.2} {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		mock.ExpectBegin()
		tx, err := db.BeginTx(context.Background(), nil)
		require.NoError(t, err)
		mock.ExpectQuery(`(?s)SELECT balance[[:space:]]+FROM users.*FOR UPDATE`).WithArgs(int64(42)).
			WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(balance))
		mock.ExpectQuery(`(?s)SELECT.*SUM\(reserved_cost\).*FROM muse_video_tasks`).WithArgs(int64(42), int64(7), nil).
			WillReturnRows(sqlmock.NewRows([]string{"wallet", "key", "subscription", "count"}).AddRow(0.08, 0.08, 0, 1))
		mock.ExpectQuery(`SELECT concurrency FROM accounts`).WithArgs(int64(3)).
			WillReturnRows(sqlmock.NewRows([]string{"concurrency"}).AddRow(5))
		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM muse_video_tasks WHERE account_id`).WithArgs(int64(3)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		if balance == 0.2 {
			mock.ExpectQuery(`(?s)SELECT.*quota>0.*FROM api_keys`).WithArgs(int64(7), int64(42), int64(2), 0.2).
				WillReturnRows(sqlmock.NewRows([]string{"quota", "hours", "day", "week"}).AddRow(false, false, false, false))
		}
		mock.ExpectRollback()
		mock.ExpectClose()
		err = (&museVideoRepository{}).checkReservation(context.Background(), tx, &service.MuseVideoTask{UserID: 42, APIKeyID: 7, GroupID: 2, AccountID: 3, ReservedCost: 0.12}, false)
		if balance == 0.2 {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, service.ErrInsufficientBalance)
		}
		require.NoError(t, tx.Rollback())
		require.NoError(t, db.Close())
		require.NoError(t, mock.ExpectationsWereMet())
	}
}
