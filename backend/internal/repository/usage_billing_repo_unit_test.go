//go:build unit

package repository

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const (
	conditionalBalanceDeductSQL = `(?s)UPDATE users\s+SET balance = balance - \$1,\s+updated_at = NOW\(\)\s+WHERE id = \$2 AND deleted_at IS NULL AND balance >= \$1\s+RETURNING balance`
	overdraftBalanceDeductSQL   = `(?s)UPDATE users\s+SET balance = balance - \$1,\s+updated_at = NOW\(\)\s+WHERE id = \$2 AND deleted_at IS NULL\s+RETURNING balance`
	bonusBalanceSelectSQL       = `SELECT expire_user_bonus_balance\(\$1\)`
	bonusBalanceDeductSQL       = `UPDATE users SET bonus_balance = bonus_balance - \$1, updated_at = NOW\(\) WHERE id = \$2`
	currentBalanceSelectSQL     = `SELECT balance FROM users WHERE id = \$1 AND deleted_at IS NULL`
	reserveBatchImageHoldSQL    = `(?s)UPDATE users\s+SET balance = balance - \$1,\s+frozen_balance = COALESCE\(frozen_balance, 0\) \+ \$1,\s+updated_at = NOW\(\)\s+WHERE id = \$2 AND deleted_at IS NULL AND balance >= \$1\s+RETURNING balance, frozen_balance`
	captureBatchImageHoldSQL    = `(?s)UPDATE users\s+SET balance = balance\s+\+ CASE WHEN \$1 > \$2 THEN \$1 - \$2 ELSE 0 END\s+- CASE WHEN \$2 > \$1 THEN \$2 - \$1 ELSE 0 END,\s+frozen_balance = COALESCE\(frozen_balance, 0\) - \$1,\s+updated_at = NOW\(\)\s+WHERE id = \$3 AND deleted_at IS NULL AND COALESCE\(frozen_balance, 0\) >= \$1\s+RETURNING balance, frozen_balance`
	releaseBatchImageHoldSQL    = `(?s)UPDATE users\s+SET balance = balance \+ \$1,\s+frozen_balance = COALESCE\(frozen_balance, 0\) - \$1,\s+updated_at = NOW\(\)\s+WHERE id = \$2 AND deleted_at IS NULL AND COALESCE\(frozen_balance, 0\) >= \$1\s+RETURNING balance, frozen_balance`
	userExistsForBillingSQL     = `(?s)SELECT 1\s+FROM users\s+WHERE id = \$1 AND deleted_at IS NULL`
	apiKeyQuotaIncrementSQL     = `(?s)UPDATE api_keys\s+SET quota_used = quota_used \+ \$1,.*WHERE id = \$2 AND deleted_at IS NULL\s+RETURNING`
	apiKeyRateLimitIncrementSQL = `(?s)UPDATE api_keys SET\s+usage_5h = .*WHERE id = \$2 AND deleted_at IS NULL`
)

func TestDeductUsageBillingBalance_UsesSufficientBalanceGuard(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(bonusBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(0))
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(2.5, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(7.5))
	mock.ExpectCommit()

	newBalance, sufficient, _, _, err := deductUsageBillingBalanceDetailed(ctx, tx, 42, 2.5)
	require.NoError(t, err)
	require.True(t, sufficient)
	require.InDelta(t, 7.5, newBalance, 0.000001)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeductUsageBillingBalance_RecordsOverdraftWhenGuardMisses(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(bonusBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(0))
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(10.0, int64(42)).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(overdraftBalanceDeductSQL).
		WithArgs(10.0, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(-5.0))
	mock.ExpectCommit()

	newBalance, sufficient, _, _, err := deductUsageBillingBalanceDetailed(ctx, tx, 42, 10)
	require.NoError(t, err)
	require.False(t, sufficient)
	require.InDelta(t, -5.0, newBalance, 0.000001)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestApplyUsageBillingEffects_FlagsBalanceOverdraft(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(bonusBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(0))
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(10.0, int64(42)).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(overdraftBalanceDeductSQL).
		WithArgs(10.0, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(-5.0))
	mock.ExpectCommit()

	result := &service.UsageBillingApplyResult{Applied: true}
	err = (&usageBillingRepository{}).applyUsageBillingEffects(ctx, tx, &service.UsageBillingCommand{
		UserID:      42,
		BalanceCost: 10,
	}, result)
	require.NoError(t, err)
	require.NotNil(t, result.NewBalance)
	require.InDelta(t, -5.0, *result.NewBalance, 0.000001)
	require.True(t, result.BalanceOverdrafted)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

type usageBillingBonusRateSetting struct {
	service.SettingRepository
}

func (usageBillingBonusRateSetting) GetValue(_ context.Context, key string) (string, error) {
	if key == service.SettingBonusBalanceConsumptionRate {
		return "2", nil
	}
	return "", service.ErrSettingNotFound
}

func TestApplyUsageBillingEffects_BonusRateForImageGeneration(t *testing.T) {
	for _, tt := range []struct {
		name          string
		imageCount    int
		cost          float64
		quotaDisabled bool
		bonusBalance  float64
		wantBonus     float64
		wantPrincipal float64
	}{
		{name: "text uses global rate", bonusBalance: 1, wantBonus: 0.04},
		{name: "5 billed at double rate consumes 10 gift and key quota", cost: 5, bonusBalance: 10, wantBonus: 10},
		{name: "text splits bonus and principal at global rate", bonusBalance: 0.02, wantBonus: 0.02, wantPrincipal: 0.01},
		{name: "gift does not enable disabled key quota", quotaDisabled: true, bonusBalance: 1, wantBonus: 0.04},
		{name: "text without bonus counts all principal", wantPrincipal: 0.02},
		{name: "image uses one to one", imageCount: 1, bonusBalance: 1, wantBonus: 0.02},
		{name: "image splits bonus and principal one to one", imageCount: 1, bonusBalance: 0.01, wantBonus: 0.01, wantPrincipal: 0.01},
		{name: "image without bonus counts all principal", imageCount: 1, wantPrincipal: 0.02},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			cost := tt.cost
			if cost == 0 {
				cost = 0.02
			}
			quotaCost := cost
			if tt.quotaDisabled {
				quotaCost = 0
			}
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()

			const userID int64 = 42
			mock.ExpectBegin()
			mock.ExpectQuery(bonusBalanceSelectSQL).
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(tt.bonusBalance))
			if tt.wantBonus > 0 {
				mock.ExpectExec(bonusBalanceDeductSQL).
					WithArgs(tt.wantBonus, userID).
					WillReturnResult(sqlmock.NewResult(0, 1))
			}
			if tt.wantPrincipal > 0 {
				mock.ExpectQuery(conditionalBalanceDeductSQL).
					WithArgs(tt.wantPrincipal, userID).
					WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(1 - tt.wantPrincipal))
			} else {
				mock.ExpectQuery(currentBalanceSelectSQL).
					WithArgs(userID).
					WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(1))
			}
			if !tt.quotaDisabled {
				mock.ExpectQuery(apiKeyQuotaIncrementSQL).
					WithArgs(service.QuantizeUsageBillingAmount(tt.wantBonus+tt.wantPrincipal), int64(7), service.StatusAPIKeyActive, service.StatusAPIKeyQuotaExhausted).
					WillReturnRows(sqlmock.NewRows([]string{"exhausted"}).AddRow(true))
			}
			// Rate limits still meter the full billed amount, including gift-funded requests.
			mock.ExpectExec(apiKeyRateLimitIncrementSQL).
				WithArgs(cost, int64(7)).
				WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()

			tx, err := db.BeginTx(ctx, nil)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()
			repo := &usageBillingRepository{settingRepo: usageBillingBonusRateSetting{}}
			result := &service.UsageBillingApplyResult{}
			err = repo.applyUsageBillingEffects(ctx, tx, &service.UsageBillingCommand{
				UserID:              userID,
				APIKeyID:            7,
				ImageCount:          tt.imageCount,
				BalanceCost:         cost,
				APIKeyQuotaCost:     quotaCost,
				APIKeyRateLimitCost: cost,
			}, result)
			require.NoError(t, err)
			require.Equal(t, tt.wantBonus, result.BonusDeducted)
			require.Equal(t, tt.wantPrincipal, result.PrincipalDeducted)
			require.Equal(t, !tt.quotaDisabled, result.APIKeyQuotaExhausted)
			require.NoError(t, tx.Commit())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestApplyUsageBillingEffects_DeletedAPIKeyStillBillsBalance(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(bonusBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(3.0))
	mock.ExpectExec(bonusBalanceDeductSQL).
		WithArgs(3.0, int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(7.0, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(93.0))
	mock.ExpectQuery(apiKeyQuotaIncrementSQL).
		WithArgs(10.0, int64(7), service.StatusAPIKeyActive, service.StatusAPIKeyQuotaExhausted).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectExec(apiKeyRateLimitIncrementSQL).
		WithArgs(10.0, int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	result := &service.UsageBillingApplyResult{Applied: true}
	err = (&usageBillingRepository{}).applyUsageBillingEffects(ctx, tx, &service.UsageBillingCommand{
		UserID:              42,
		APIKeyID:            7,
		BalanceCost:         10,
		APIKeyQuotaCost:     10,
		APIKeyRateLimitCost: 10,
	}, result)
	require.NoError(t, err)
	require.NotNil(t, result.NewBalance)
	require.InDelta(t, 93.0, *result.NewBalance, 0.000001)
	require.False(t, result.APIKeyQuotaExhausted)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestApplyUsageBillingEffects_SubscriptionStillConsumesKeyQuota(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectExec(`(?s)UPDATE user_subscriptions us.*FROM groups g`).
		WithArgs(1.25, int64(5), int64(100)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(apiKeyQuotaIncrementSQL).
		WithArgs(1.25, int64(7), service.StatusAPIKeyActive, service.StatusAPIKeyQuotaExhausted).
		WillReturnRows(sqlmock.NewRows([]string{"exhausted"}).AddRow(true))
	mock.ExpectCommit()

	subscriptionID := int64(5)
	result := &service.UsageBillingApplyResult{}
	err = (&usageBillingRepository{}).applyUsageBillingEffects(ctx, tx, &service.UsageBillingCommand{
		UserID:           42,
		APIKeyID:         7,
		SubscriptionID:   &subscriptionID,
		SubscriptionCost: 1.25,
		InputTokens:      100,
		APIKeyQuotaCost:  1.25,
	}, result)
	require.NoError(t, err)
	require.True(t, result.APIKeyQuotaExhausted)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

// Uses an isolated schema and the real bonus-expiration/audit migrations.
// Opt in with SUB2API_CONVERSION_TEST_DSN, as with the bonus-expiry tests.
func TestUsageBillingRepositoryApply_ActualWalletKeyQuotaPostgres(t *testing.T) {
	_, db := expiryTestRepo(t)
	ctx := context.Background()
	_, err := db.Exec(`
		CREATE TABLE api_keys (
			id BIGINT PRIMARY KEY, quota NUMERIC(20,8), quota_used NUMERIC(20,8),
			status TEXT, deleted_at TIMESTAMPTZ, updated_at TIMESTAMPTZ DEFAULT NOW()
		);
		INSERT INTO api_keys(id, quota, quota_used, status) VALUES (7, 10, 0, 'active');
		CREATE TABLE usage_billing_dedup (
			id BIGSERIAL PRIMARY KEY, request_id TEXT, api_key_id BIGINT, request_fingerprint TEXT,
			UNIQUE(request_id, api_key_id)
		);
		CREATE TABLE usage_billing_dedup_archive (request_id TEXT, api_key_id BIGINT, request_fingerprint TEXT);
	`)
	require.NoError(t, err)
	repo := &usageBillingRepository{db: db, settingRepo: usageBillingBonusRateSetting{}}

	for _, tt := range []struct {
		name          string
		requestID     string
		cost          float64
		wantApplied   bool
		wantPrincipal float64
		wantBonus     float64
		wantQuota     float64
		wantExhausted bool
	}{
		{name: "gift includes double consumption rate", requestID: "gift", cost: 1, wantApplied: true, wantPrincipal: 20, wantBonus: 8, wantQuota: 2},
		{name: "mixed counts actual gift plus principal", requestID: "mixed", cost: 5, wantApplied: true, wantPrincipal: 19, wantQuota: 11, wantExhausted: true},
		{name: "replay does not double charge", requestID: "mixed", cost: 5, wantPrincipal: 19, wantQuota: 11, wantExhausted: true},
		{name: "principal keeps counting after gift runs out", requestID: "principal", cost: 0.25, wantApplied: true, wantPrincipal: 18.75, wantQuota: 11.25, wantExhausted: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result, err := repo.Apply(ctx, &service.UsageBillingCommand{
				RequestID: tt.requestID, APIKeyID: 7, UserID: 1,
				BalanceCost: tt.cost, APIKeyQuotaCost: tt.cost,
			})
			require.NoError(t, err)
			require.Equal(t, tt.wantApplied, result.Applied)
			var principal, bonus, quota float64
			var status string
			require.NoError(t, db.QueryRow(`SELECT balance, bonus_balance FROM users WHERE id=1`).Scan(&principal, &bonus))
			require.NoError(t, db.QueryRow(`SELECT quota_used, status FROM api_keys WHERE id=7`).Scan(&quota, &status))
			require.InDelta(t, tt.wantPrincipal, principal, 1e-8)
			require.InDelta(t, tt.wantBonus, bonus, 1e-8)
			require.InDelta(t, tt.wantQuota, quota, 1e-8)
			require.Equal(t, tt.wantExhausted, status == service.StatusAPIKeyQuotaExhausted)
		})
	}
}

func TestApplyUsageBillingEffects_APIKeyCounterErrorStillFails(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectExec(apiKeyRateLimitIncrementSQL).
		WithArgs(10.0, int64(7)).
		WillReturnError(sql.ErrConnDone)
	mock.ExpectRollback()

	err = (&usageBillingRepository{}).applyUsageBillingEffects(ctx, tx, &service.UsageBillingCommand{
		UserID:              42,
		APIKeyID:            7,
		APIKeyRateLimitCost: 10,
	}, &service.UsageBillingApplyResult{Applied: true})
	require.ErrorIs(t, err, sql.ErrConnDone)
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeductUsageBillingBalance_ReturnsUserNotFoundWhenNoUserUpdated(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(bonusBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(0))
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(10.0, int64(42)).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(overdraftBalanceDeductSQL).
		WithArgs(10.0, int64(42)).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()

	_, _, _, _, err = deductUsageBillingBalanceDetailed(ctx, tx, 42, 10)
	require.ErrorIs(t, err, service.ErrUserNotFound)
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeductUsageBillingBalance_UsesBonusBalanceBeforePrincipal(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(bonusBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(5.0))
	mock.ExpectExec(bonusBalanceDeductSQL).
		WithArgs(2.5, int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(currentBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(10.0))
	mock.ExpectCommit()

	newBalance, sufficient, _, _, err := deductUsageBillingBalanceDetailed(ctx, tx, 42, 2.5)
	require.NoError(t, err)
	require.True(t, sufficient)
	require.InDelta(t, 10.0, newBalance, 0.000001)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeductUsageBillingBalanceDetailed_AppliesBonusRateToTotalDeduction(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(bonusBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(5.0))
	mock.ExpectExec(bonusBalanceDeductSQL).
		WithArgs(5.0, int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(currentBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(10.0))
	mock.ExpectCommit()

	newBalance, sufficient, bonusDeducted, principalDeducted, err := deductUsageBillingBalanceDetailed(ctx, tx, 42, 2.5, 2)
	require.NoError(t, err)
	require.True(t, sufficient)
	require.InDelta(t, 10.0, newBalance, 1e-9)
	require.InDelta(t, 5.0, bonusDeducted, 1e-9)
	require.Zero(t, principalDeducted)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeductUsageBillingBalanceDetailed_SplitsBonusAndPrincipalAtRate(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(bonusBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(3.0))
	mock.ExpectExec(bonusBalanceDeductSQL).
		WithArgs(3.0, int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(1.0, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(9.0))
	mock.ExpectCommit()

	newBalance, sufficient, bonusDeducted, principalDeducted, err := deductUsageBillingBalanceDetailed(ctx, tx, 42, 2.5, 2)
	require.NoError(t, err)
	require.True(t, sufficient)
	require.InDelta(t, 9.0, newBalance, 1e-9)
	require.InDelta(t, 3.0, bonusDeducted, 1e-9)
	require.InDelta(t, 1.0, principalDeducted, 1e-9)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeductUsageBillingBalanceDetailed_QuantizesPrincipalAfterBonusConversion(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(bonusBalanceSelectSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"bonus_balance"}).AddRow(0.00000001))
	mock.ExpectExec(bonusBalanceDeductSQL).
		WithArgs(0.00000001, int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(conditionalBalanceDeductSQL).
		WithArgs(0.12345679, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow(9.87654321))
	mock.ExpectCommit()

	newBalance, sufficient, bonusDeducted, principalDeducted, err := deductUsageBillingBalanceDetailed(ctx, tx, 42, 0.12345679, 2)
	require.NoError(t, err)
	require.True(t, sufficient)
	require.InDelta(t, 9.87654321, newBalance, 1e-9)
	require.InDelta(t, 0.00000001, bonusDeducted, 1e-12)
	require.InDelta(t, 0.12345679, principalDeducted, 1e-12)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReserveUsageBillingBatchImageBalance_MovesAvailableToFrozen(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(reserveBatchImageHoldSQL).
		WithArgs(2.5, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance", "frozen_balance"}).AddRow(7.5, 2.5))
	mock.ExpectCommit()

	result, err := reserveUsageBillingBatchImageBalance(ctx, tx, &service.BatchImageBalanceHoldCommand{UserID: 42, HoldAmount: 2.5})
	require.NoError(t, err)
	require.NotNil(t, result.NewBalance)
	require.NotNil(t, result.FrozenBalance)
	require.InDelta(t, 7.5, *result.NewBalance, 0.000001)
	require.InDelta(t, 2.5, *result.FrozenBalance, 0.000001)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReserveUsageBillingBatchImageBalance_InsufficientBalance(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(reserveBatchImageHoldSQL).
		WithArgs(10.0, int64(42)).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(userExistsForBillingSQL).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"?column?"}).AddRow(1))
	mock.ExpectRollback()

	_, err = reserveUsageBillingBatchImageBalance(ctx, tx, &service.BatchImageBalanceHoldCommand{UserID: 42, HoldAmount: 10})
	require.ErrorIs(t, err, service.ErrBatchImageInsufficientBalance)
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCaptureUsageBillingBatchImageBalance_ReleasesRemainder(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(captureBatchImageHoldSQL).
		WithArgs(1.0, 0.25, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance", "frozen_balance"}).AddRow(9.75, 0.0))
	mock.ExpectCommit()

	result, err := captureUsageBillingBatchImageBalance(ctx, tx, &service.BatchImageBalanceHoldCommand{UserID: 42, HoldAmount: 1, ActualAmount: 0.25})
	require.NoError(t, err)
	require.InDelta(t, 9.75, *result.NewBalance, 0.000001)
	require.InDelta(t, 0.0, *result.FrozenBalance, 0.000001)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCaptureUsageBillingBatchImageBalance_RejectsActualCostOverHold(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectRollback()

	_, err = captureUsageBillingBatchImageBalance(ctx, tx, &service.BatchImageBalanceHoldCommand{UserID: 42, HoldAmount: 0.5, ActualAmount: 1})
	require.ErrorIs(t, err, service.ErrBatchImageSettlementCostExceedsHold)
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReleaseUsageBillingBatchImageBalance_ReturnsFrozenToAvailable(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	mock.ExpectQuery(`SELECT 1\s+FROM usage_billing_dedup\s+WHERE request_id = \$1 AND api_key_id = \$2`).
		WithArgs(service.BatchImageHoldRequestID("imgbatch_release"), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"?column?"}).AddRow(1))
	mock.ExpectQuery(releaseBatchImageHoldSQL).
		WithArgs(1.0, int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"balance", "frozen_balance"}).AddRow(10.0, 0.0))
	mock.ExpectCommit()

	result, err := releaseUsageBillingBatchImageBalance(ctx, tx, &service.BatchImageBalanceHoldCommand{UserID: 42, APIKeyID: 7, BatchID: "imgbatch_release", HoldAmount: 1})
	require.NoError(t, err)
	require.InDelta(t, 10.0, *result.NewBalance, 0.000001)
	require.InDelta(t, 0.0, *result.FrozenBalance, 0.000001)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReleaseUsageBillingBatchImageBalance_SkipsWhenHoldNeverReserved(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	// dedup 与归档表均无 hold claim：说明该 job 从未成功冻结，
	// 释放必须跳过，不得从他人冻结资金池中凭空生成余额。
	mock.ExpectQuery(`SELECT 1\s+FROM usage_billing_dedup\s+WHERE request_id = \$1 AND api_key_id = \$2`).
		WithArgs(service.BatchImageHoldRequestID("imgbatch_phantom"), int64(7)).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT 1\s+FROM usage_billing_dedup_archive\s+WHERE request_id = \$1 AND api_key_id = \$2`).
		WithArgs(service.BatchImageHoldRequestID("imgbatch_phantom"), int64(7)).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectCommit()

	result, err := releaseUsageBillingBatchImageBalance(ctx, tx, &service.BatchImageBalanceHoldCommand{UserID: 42, APIKeyID: 7, BatchID: "imgbatch_phantom", HoldAmount: 1})
	require.NoError(t, err)
	require.Nil(t, result.NewBalance)
	require.Nil(t, result.FrozenBalance)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}
