package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type rechargeCampaignFixture struct {
	db     *sql.DB
	client *dbent.Client
	svc    *service.PaymentService
	user   *dbent.User
	group  *dbent.Group
	cfg    service.RechargeSubscriptionCampaign
}

func newRechargeCampaignFixture(t *testing.T) *rechargeCampaignFixture {
	t.Helper()
	dsn := os.Getenv("SUB2API_ACTIVITY_TEST_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_ACTIVITY_TEST_DSN for isolated PostgreSQL recharge tests")
	}
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	schema := fmt.Sprintf("recharge_campaign_%d", time.Now().UnixNano())
	_, err = base.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = base.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); _ = base.Close() })
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	db.SetMaxOpenConns(12)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx))
	raw, err := migrations.FS.ReadFile("259_recharge_subscription_campaigns.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(raw))
	require.NoError(t, err)
	groups := NewGroupRepository(client, db)
	sub := service.NewSubscriptionService(groups, NewUserSubscriptionRepository(client), nil, client, nil)
	t.Cleanup(sub.Stop)
	svc := service.NewPaymentService(client, nil, nil, nil, sub, service.NewPaymentConfigService(client, NewSettingRepository(client), nil), NewUserRepository(client, db), groups, nil)
	user, err := client.User.Create().SetEmail("recharge@test").SetPasswordHash("hash").SetBalance(100).Save(ctx)
	require.NoError(t, err)
	group, err := client.Group.Create().SetName("reward").SetSubscriptionType("subscription").SetDailyLimitUsd(2).Save(ctx)
	require.NoError(t, err)
	now := time.Now().In(time.FixedZone("Shanghai", 8*3600))
	cfg, err := svc.SaveRechargeSubscriptionCampaign(ctx, service.RechargeSubscriptionCampaign{Enabled: true, Title: "Activity", StartDate: now.AddDate(0, 0, -40).Format("2006-01-02"), EndDate: now.AddDate(0, 0, 30).Format("2006-01-02"), Threshold: 10, Currency: "CNY", RewardGroupID: group.ID, RewardDays: 30})
	require.NoError(t, err)
	return &rechargeCampaignFixture{db: db, client: client, svc: svc, user: user, group: group, cfg: *cfg}
}
func (f *rechargeCampaignFixture) order(t *testing.T, pay, credited float64, currency, kind, status string, paidAt time.Time) *dbent.PaymentOrder {
	t.Helper()
	now := time.Now().UTC()
	order, err := f.client.PaymentOrder.Create().SetUserID(f.user.ID).SetUserEmail(f.user.Email).SetUserName("").SetAmount(credited).SetPayAmount(pay).SetRechargeCode(fmt.Sprint(now.UnixNano())).SetOutTradeNo(fmt.Sprint(now.UnixNano())).SetPaymentType("alipay").SetPaymentTradeNo("test").SetOrderType(kind).SetStatus(status).SetPaidAt(paidAt).SetCompletedAt(now).SetExpiresAt(now.Add(time.Hour)).SetClientIP("127.0.0.1").SetSrcHost("test.local").SetProviderSnapshot(map[string]any{"currency": currency}).Save(context.Background())
	require.NoError(t, err)
	return order
}

func TestRechargeSubscriptionPostgresActualPaymentsCrossMonthsAndAutoGrant(t *testing.T) {
	f := newRechargeCampaignFixture(t)
	ctx := context.Background()
	now := time.Now()
	f.order(t, 4, 40, "CNY", "balance", "COMPLETED", now.AddDate(0, 0, -35))
	f.order(t, 100, 100, "USD", "balance", "COMPLETED", now)
	f.order(t, 100, 100, "CNY", "subscription", "COMPLETED", now)
	f.order(t, 100, 100, "CNY", "balance", "PENDING", now)
	f.order(t, 100, 100, "CNY", "balance", "REFUNDED", now)
	f.order(t, 100, 100, "CNY", "balance", "COMPLETED", now.AddDate(0, 0, -41))
	statuses, err := f.svc.GetRechargeSubscriptionStatuses(ctx, f.user.ID)
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	require.Equal(t, 4.0, statuses[0].TotalRecharged)
	require.False(t, statuses[0].Granted)
	order := f.order(t, 6, 60, "CNY", "balance", "COMPLETED", now)
	require.NoError(t, f.svc.ExecuteBalanceFulfillment(ctx, order.ID))
	statuses, err = f.svc.GetRechargeSubscriptionStatuses(ctx, f.user.ID)
	require.NoError(t, err)
	require.Equal(t, 10.0, statuses[0].TotalRecharged)
	require.True(t, statuses[0].Granted)
	require.NotNil(t, statuses[0].SubscriptionID)
	sub, err := f.client.UserSubscription.Get(ctx, *statuses[0].SubscriptionID)
	require.NoError(t, err)
	require.WithinDuration(t, sub.StartsAt.AddDate(0, 0, 30), sub.ExpiresAt, time.Microsecond)
	require.NoError(t, f.svc.ExecuteBalanceFulfillment(ctx, order.ID))
	again, err := f.client.UserSubscription.Get(ctx, sub.ID)
	require.NoError(t, err)
	require.True(t, sub.ExpiresAt.Equal(again.ExpiresAt))
	report, err := f.svc.GetRechargeSubscriptionReport(ctx, f.cfg.ID, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 1, report["granted_users"])
	require.EqualValues(t, 1, report["eligible_users"])
}

func TestRechargeSubscriptionPostgresConcurrentGrantsAndRenewal(t *testing.T) {
	f := newRechargeCampaignFixture(t)
	ctx := context.Background()
	now := time.Now()
	old, err := f.client.UserSubscription.Create().SetUserID(f.user.ID).SetGroupID(f.group.ID).SetStartsAt(now.AddDate(0, 0, -10)).SetExpiresAt(now.AddDate(0, 0, 20)).SetDailyUsageUsd(0.5).SetWeeklyUsageUsd(1).Save(ctx)
	require.NoError(t, err)
	f.order(t, 10, 10, "CNY", "balance", "COMPLETED", now)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	applied := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := f.svc.AutoGrantRechargeSubscription(ctx, f.user.ID, f.cfg.ID)
			errs <- err
			applied <- ok
		}()
	}
	wg.Wait()
	close(errs)
	close(applied)
	for err := range errs {
		require.NoError(t, err)
	}
	count := 0
	for ok := range applied {
		if ok {
			count++
		}
	}
	require.Equal(t, 1, count)
	current, err := f.client.UserSubscription.Get(ctx, old.ID)
	require.NoError(t, err)
	require.WithinDuration(t, old.ExpiresAt.AddDate(0, 0, 30), current.ExpiresAt, time.Microsecond)
	require.Equal(t, 0.5, current.DailyUsageUsd)
	require.Equal(t, 1.0, current.WeeklyUsageUsd)
}

func TestRechargeSubscriptionPostgresRollbackRecoveryPauseAndFreeze(t *testing.T) {
	f := newRechargeCampaignFixture(t)
	ctx := context.Background()
	f.order(t, 10, 10, "CNY", "balance", "COMPLETED", time.Now())
	_, err := f.db.Exec(`CREATE FUNCTION fail_reward() RETURNS TRIGGER LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test grant failure'; END; $$; CREATE TRIGGER fail_reward BEFORE INSERT ON recharge_subscription_grants FOR EACH ROW EXECUTE FUNCTION fail_reward()`)
	require.NoError(t, err)
	_, err = f.svc.AutoGrantRechargeSubscription(ctx, f.user.ID, f.cfg.ID)
	require.Error(t, err)
	var count int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM user_subscriptions`).Scan(&count))
	require.Zero(t, count)
	_, err = f.db.Exec(`DROP TRIGGER fail_reward ON recharge_subscription_grants`)
	require.NoError(t, err)
	f.cfg.Enabled = false
	_, err = f.svc.SaveRechargeSubscriptionCampaign(ctx, f.cfg)
	require.NoError(t, err)
	n, err := f.svc.ReconcileRechargeSubscriptionRewards(ctx)
	require.NoError(t, err)
	require.Zero(t, n)
	f.cfg.Enabled = true
	_, err = f.svc.SaveRechargeSubscriptionCampaign(ctx, f.cfg)
	require.NoError(t, err)
	n, err = f.svc.ReconcileRechargeSubscriptionRewards(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	n, err = f.svc.ReconcileRechargeSubscriptionRewards(ctx)
	require.NoError(t, err)
	require.Zero(t, n)
	f.cfg.Threshold = 20
	f.cfg.RulesLocked = false // Client-supplied flags must never bypass the lock.
	_, err = f.svc.SaveRechargeSubscriptionCampaign(ctx, f.cfg)
	require.ErrorContains(t, err, "CAMPAIGN_RULES_FROZEN")
	f.cfg.Enabled = false
	_, err = f.svc.SaveRechargeSubscriptionCampaign(ctx, f.cfg)
	require.ErrorContains(t, err, "CAMPAIGN_RULES_FROZEN", "pausing cannot bypass frozen rules")
}

func TestRechargeSubscriptionPostgresRefundRoundingAndIsolation(t *testing.T) {
	f := newRechargeCampaignFixture(t)
	ctx := context.Background()
	order := f.order(t, 9.99, 100, "CNY", "balance", "COMPLETED", time.Now())
	_, err := f.client.PaymentOrder.UpdateOneID(order.ID).SetRefundAmount(33.33).SetStatus("PARTIALLY_REFUNDED").Save(ctx)
	require.NoError(t, err)
	statuses, err := f.svc.GetRechargeSubscriptionStatuses(ctx, f.user.ID)
	require.NoError(t, err)
	require.Equal(t, 6.66, statuses[0].TotalRecharged)
	require.False(t, statuses[0].Granted)
	other, err := f.client.User.Create().SetEmail("other@test").SetPasswordHash("hash").Save(ctx)
	require.NoError(t, err)
	_, err = f.client.PaymentOrder.UpdateOneID(order.ID).SetUserID(other.ID).Save(ctx)
	require.NoError(t, err)
	statuses, err = f.svc.GetRechargeSubscriptionStatuses(ctx, f.user.ID)
	require.NoError(t, err)
	require.Zero(t, statuses[0].TotalRecharged)
	_, err = f.client.SubscriptionPlan.Create().SetGroupID(f.group.ID).SetName("unsafe paid plan").SetPrice(9.9).Save(ctx)
	require.ErrorContains(t, err, "cannot be assigned to paid plans")
	raw, err := migrations.FS.ReadFile("259_recharge_subscription_campaigns.sql")
	require.NoError(t, err)
	_, err = f.db.Exec(string(raw))
	require.NoError(t, err)
	indexes, err := migrations.FS.ReadFile("260_recharge_subscription_order_indexes_notx.sql")
	require.NoError(t, err)
	for range 2 {
		for _, statement := range strings.Split(string(indexes), ";") {
			if strings.TrimSpace(statement) != "" {
				_, err = f.db.Exec(statement)
				require.NoError(t, err)
			}
		}
	}
}

func TestRechargeSubscriptionPostgresClosedActivityAndExactBoundaries(t *testing.T) {
	f := newRechargeCampaignFixture(t)
	ctx := context.Background()
	loc := time.FixedZone("Shanghai", 8*3600)
	start, err := time.ParseInLocation("2006-01-02", f.cfg.StartDate, loc)
	require.NoError(t, err)
	end := start.AddDate(0, 0, 2)
	_, err = f.db.Exec(`UPDATE recharge_subscription_campaigns SET ends_at=$2 WHERE id=$1`, f.cfg.ID, end)
	require.NoError(t, err)
	f.order(t, 100, 100, "CNY", "balance", "COMPLETED", start.Add(-time.Microsecond))
	f.order(t, 4, 4, "CNY", "balance", "COMPLETED", start)
	f.order(t, 6, 6, "CNY", "balance", "COMPLETED", end.Add(-time.Microsecond))
	f.order(t, 100, 100, "CNY", "balance", "COMPLETED", end)
	n, err := f.svc.ReconcileRechargeSubscriptionRewards(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, n, "an ended activity still repairs delayed fulfillment")
	statuses, err := f.svc.GetRechargeSubscriptionStatuses(ctx, f.user.ID)
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	require.Equal(t, 10.0, statuses[0].TotalRecharged)
	require.True(t, statuses[0].Granted)
}

func TestRechargeSubscriptionPostgresDraftAndOverlap(t *testing.T) {
	f := newRechargeCampaignFixture(t)
	ctx := context.Background()
	cfg := f.cfg
	cfg.ID = 0
	cfg.Threshold = 20
	_, err := f.svc.SaveRechargeSubscriptionCampaign(ctx, cfg)
	require.ErrorContains(t, err, "CAMPAIGN_OVERLAP")
	cfg.Enabled = false
	draft, err := f.svc.SaveRechargeSubscriptionCampaign(ctx, cfg)
	require.NoError(t, err)
	require.False(t, draft.RulesLocked)
	draft.Threshold = 30
	_, err = f.svc.SaveRechargeSubscriptionCampaign(ctx, *draft)
	require.NoError(t, err, "disabled drafts remain editable")
}
