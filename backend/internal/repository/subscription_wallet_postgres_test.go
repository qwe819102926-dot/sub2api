package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionWalletPostgres(t *testing.T) {
	f := newRechargeCampaignFixture(t)
	ctx := context.Background()
	rewardsMigration, err := migrations.FS.ReadFile("231_add_reward_campaigns.sql")
	require.NoError(t, err)
	_, err = f.db.Exec(string(rewardsMigration))
	require.NoError(t, err)
	_, err = f.db.Exec("ALTER TABLE subscription_plans DROP COLUMN balance_price")
	require.NoError(t, err)
	walletMigration, err := migrations.FS.ReadFile("264_subscription_balance_price.sql")
	require.NoError(t, err)
	_, err = f.db.Exec(string(walletMigration))
	require.NoError(t, err)
	defaultPricingMigration, err := migrations.FS.ReadFile("265_subscription_balance_default_price.sql")
	require.NoError(t, err)
	_, err = f.db.Exec(string(defaultPricingMigration))
	require.NoError(t, err)
	settings := NewSettingRepository(f.client)
	require.NoError(t, settings.Set(ctx, service.SettingPaymentEnabled, "true"))
	config := service.NewPaymentConfigService(f.client, settings, nil)
	group, err := f.client.Group.Create().SetName("paid subscriptions").SetSubscriptionType("subscription").SetDailyLimitUsd(5).Save(ctx)
	require.NoError(t, err)
	override := 5.25
	plan, err := config.CreatePlan(ctx, service.CreatePlanRequest{
		GroupID: group.ID, Name: "Wallet plan", Price: 9.9, BalancePrice: &override, Currency: "CNY",
		ValidityDays: 30, ValidityUnit: "days", ForSale: true,
	})
	require.NoError(t, err)
	require.NoError(t, f.client.User.UpdateOneID(f.user.ID).SetBalance(10.5).SetFrozenBalance(3).Exec(ctx))
	_, err = f.db.Exec("UPDATE users SET bonus_balance=20 WHERE id=$1", f.user.ID)
	require.NoError(t, err)
	request := service.WalletSubscriptionRequest{PlanID: plan.ID, ExpectedPrice: 5.25}
	pay := func(req service.WalletSubscriptionRequest, key string) (int64, error) {
		order, err := f.svc.PaySubscriptionWithWallet(ctx, f.user.ID, req, key, "127.0.0.1", "test.local")
		if err != nil {
			return 0, err
		}
		return order.ID, nil
	}
	checkBalance := func(balance float64) {
		t.Helper()
		payer, err := f.client.User.Get(ctx, f.user.ID)
		require.NoError(t, err)
		require.InDelta(t, balance, payer.Balance, 1e-9)
		var bonusBalance float64
		require.NoError(t, f.db.QueryRow("SELECT bonus_balance FROM users WHERE id=$1", f.user.ID).Scan(&bonusBalance))
		require.InDelta(t, 20, bonusBalance, 1e-9)
		require.InDelta(t, 3, payer.FrozenBalance, 1e-9)
	}

	// Concurrent retries of the same payment share one order and one debit.
	key := uuid.NewString()
	var ids [2]int64
	var paymentErrors [2]error
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() { ids[i], paymentErrors[i] = pay(request, key) })
	}
	wg.Wait()
	require.NoError(t, paymentErrors[0])
	require.NoError(t, paymentErrors[1])
	require.Positive(t, ids[0])
	require.Equal(t, ids[0], ids[1])
	checkBalance(5.25)
	first, err := f.client.UserSubscription.Query().Only(ctx)
	require.NoError(t, err)
	require.NotNil(t, first.SourcePlanID)
	require.Equal(t, plan.ID, *first.SourcePlanID)
	order, err := f.client.PaymentOrder.Get(ctx, ids[0])
	require.NoError(t, err)
	require.Equal(t, service.OrderStatusCompleted, order.Status)
	require.Equal(t, payment.TypeWallet, order.PaymentType)
	require.Equal(t, "USD", service.PaymentOrderCurrency(order))
	require.InDelta(t, 5.25, order.PayAmount, 1e-9)

	_, err = pay(service.WalletSubscriptionRequest{PlanID: plan.ID, ExpectedPrice: 5.24}, key)
	require.Equal(t, "WALLET_REQUEST_CONFLICT", infraerrors.Reason(err))
	_, err = pay(service.WalletSubscriptionRequest{PlanID: plan.ID, ExpectedPrice: 5.24}, uuid.NewString())
	require.Equal(t, "WALLET_PRICE_CHANGED", infraerrors.Reason(err))
	checkBalance(5.25)

	// Force a failure after both debit and subscription update, then retry the same request.
	_, err = f.db.Exec(`ALTER TABLE payment_audit_logs ADD CONSTRAINT test_wallet_audit_failure CHECK (action <> 'SUBSCRIPTION_SUCCESS') NOT VALID`)
	require.NoError(t, err)
	renewKey := uuid.NewString()
	_, err = pay(request, renewKey)
	require.ErrorContains(t, err, "record wallet payment audit")
	checkBalance(5.25)
	count, err := f.client.PaymentOrder.Query().Count(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	rolledBack, err := f.client.UserSubscription.Get(ctx, first.ID)
	require.NoError(t, err)
	require.True(t, first.ExpiresAt.Equal(rolledBack.ExpiresAt))
	_, err = f.db.Exec(`ALTER TABLE payment_audit_logs DROP CONSTRAINT test_wallet_audit_failure`)
	require.NoError(t, err)

	// Two distinct purchases race for the last available balance.
	for i, attemptKey := range []string{renewKey, uuid.NewString()} {
		wg.Go(func() { ids[i], paymentErrors[i] = pay(request, attemptKey) })
	}
	wg.Wait()
	var completed, insufficient int
	for _, err := range paymentErrors {
		if err == nil {
			completed++
		} else {
			require.Equal(t, "WALLET_INSUFFICIENT_BALANCE", infraerrors.Reason(err), "%v", err)
			insufficient++
		}
	}
	require.Equal(t, 1, completed)
	require.Equal(t, 1, insufficient)
	checkBalance(0)
	renewed, err := f.client.UserSubscription.Get(ctx, first.ID)
	require.NoError(t, err)
	require.True(t, first.ExpiresAt.AddDate(0, 0, 30).Equal(renewed.ExpiresAt))
	count, err = f.client.PaymentOrder.Query().Where(paymentorder.PaymentTypeEQ(payment.TypeWallet)).Count(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, count)
	stats, err := f.svc.GetDashboardStats(ctx, 1)
	require.NoError(t, err)
	require.Zero(t, stats.TotalCount)

	disabled := 0.0
	updated, err := config.UpdatePlan(ctx, plan.ID, service.UpdatePlanRequest{BalancePrice: &disabled})
	require.NoError(t, err)
	require.NotNil(t, updated.BalancePrice)
	require.Zero(t, *updated.BalancePrice)
	_, err = pay(request, uuid.NewString())
	require.Equal(t, "WALLET_PRICE_CHANGED", infraerrors.Reason(err))

	updated, err = config.UpdatePlan(ctx, plan.ID, service.UpdatePlanRequest{UseDefaultBalancePrice: true})
	require.NoError(t, err)
	require.Nil(t, updated.BalancePrice)
	require.NoError(t, settings.Set(ctx, service.SettingBalanceRechargeMult, "1.00"))
	require.NoError(t, f.client.User.UpdateOneID(f.user.ID).SetBalance(9.9).Exec(ctx))
	_, err = pay(service.WalletSubscriptionRequest{PlanID: plan.ID, ExpectedPrice: 9.9}, uuid.NewString())
	require.NoError(t, err)
	checkBalance(0)

	// Reset uses the original 30-day term, even if the plan now sells 60 days.
	changedTerm := 60
	_, err = config.UpdatePlan(ctx, plan.ID, service.UpdatePlanRequest{ValidityDays: &changedTerm})
	require.NoError(t, err)
	require.NoError(t, f.client.UserSubscription.UpdateOneID(first.ID).
		SetDailyUsageUsd(1).SetWeeklyUsageUsd(2).SetMonthlyUsageUsd(3).
		SetDailyTokenUsage(10).SetWeeklyTokenUsage(20).SetMonthlyTokenUsage(30).Exec(ctx))
	require.NoError(t, f.client.User.UpdateOneID(f.user.ID).SetBalance(9.9).Exec(ctx))
	resetReq := service.WalletSubscriptionRequest{PlanID: plan.ID, ExpectedPrice: 9.9, SubscriptionResetID: first.ID}
	resetKey := uuid.NewString()
	other, err := f.client.User.Create().SetEmail("other-wallet@test").SetPasswordHash("hash").SetBalance(9.9).Save(ctx)
	require.NoError(t, err)
	_, err = f.svc.PaySubscriptionWithWallet(ctx, other.ID, resetReq, uuid.NewString(), "127.0.0.1", "test.local")
	require.Equal(t, "SUBSCRIPTION_NOT_FOUND", infraerrors.Reason(err))
	other, err = f.client.User.Get(ctx, other.ID)
	require.NoError(t, err)
	require.InDelta(t, 9.9, other.Balance, 1e-9)
	_, err = f.db.Exec(`ALTER TABLE payment_audit_logs ADD CONSTRAINT test_wallet_reset_audit_failure CHECK (action <> 'SUBSCRIPTION_SUCCESS') NOT VALID`)
	require.NoError(t, err)
	_, err = pay(resetReq, resetKey)
	require.ErrorContains(t, err, "record wallet payment audit")
	checkBalance(9.9)
	unchanged, err := f.client.UserSubscription.Get(ctx, first.ID)
	require.NoError(t, err)
	require.EqualValues(t, 10, unchanged.DailyTokenUsage)
	_, err = f.db.Exec(`ALTER TABLE payment_audit_logs DROP CONSTRAINT test_wallet_reset_audit_failure`)
	require.NoError(t, err)
	resetID, err := pay(resetReq, resetKey)
	require.NoError(t, err)
	resetOrder, err := f.client.PaymentOrder.Get(ctx, resetID)
	require.NoError(t, err)
	require.True(t, service.IsSubscriptionResetOrder(resetOrder))
	require.Equal(t, 30, *resetOrder.SubscriptionDays)
	reset, err := f.client.UserSubscription.Get(ctx, first.ID)
	require.NoError(t, err)
	require.True(t, reset.StartsAt.Equal(*resetOrder.PaidAt))
	require.True(t, reset.ExpiresAt.Equal(reset.StartsAt.AddDate(0, 0, 30)))
	require.WithinDuration(t, time.Now(), reset.StartsAt, time.Minute)
	require.Zero(t, reset.DailyUsageUsd)
	require.Zero(t, reset.WeeklyUsageUsd)
	require.Zero(t, reset.MonthlyUsageUsd)
	require.Zero(t, reset.DailyTokenUsage)
	require.Zero(t, reset.WeeklyTokenUsage)
	require.Zero(t, reset.MonthlyTokenUsage)
	require.NoError(t, f.client.UserSubscription.UpdateOneID(first.ID).SetDailyTokenUsage(17).Exec(ctx))
	repeatedID, err := pay(resetReq, resetKey)
	require.NoError(t, err)
	require.Equal(t, resetID, repeatedID)
	afterRetry, err := f.client.UserSubscription.Get(ctx, first.ID)
	require.NoError(t, err)
	require.EqualValues(t, 17, afterRetry.DailyTokenUsage, "retry must preserve usage incurred after the reset")
	require.True(t, reset.ExpiresAt.Equal(afterRetry.ExpiresAt))
	_, err = pay(service.WalletSubscriptionRequest{PlanID: plan.ID, ExpectedPrice: 9.9}, resetKey)
	require.Equal(t, "WALLET_REQUEST_CONFLICT", infraerrors.Reason(err))
	_, err = pay(resetReq, uuid.NewString())
	require.Equal(t, "WALLET_INSUFFICIENT_BALANCE", infraerrors.Reason(err))
	checkBalance(0)
}
