package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type dashboardConcurrencyAccounts struct {
	AccountRepository
	accounts []Account
	err      error
}

func (r *dashboardConcurrencyAccounts) ListOpsAccountsForStats(context.Context, string, *int64) ([]Account, error) {
	return r.accounts, r.err
}

type dashboardConcurrencyCache struct {
	ConcurrencyCache
	calls int
	fail  int
}

func (c *dashboardConcurrencyCache) GetAccountConcurrencyBatch(ctx context.Context, ids []int64) (map[int64]int, error) {
	c.calls++
	if c.calls == c.fail {
		return nil, errors.New("redis unavailable")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := make(map[int64]int, len(ids))
	for _, id := range ids {
		result[id] = 2
	}
	return result, nil
}

func TestGetActiveRequestCount(t *testing.T) {
	accounts := []Account{{ID: 0}, {ID: -1}, {ID: 1}}
	for id := int64(1); id <= 201; id++ {
		// Include accounts with different statuses; existing in-flight work
		// still counts after an account is disabled or rate limited.
		accounts = append(accounts, Account{ID: id, Status: StatusDisabled})
	}
	repo := &dashboardConcurrencyAccounts{accounts: accounts}
	cache := &dashboardConcurrencyCache{}
	svc := &OpsService{accountRepo: repo, concurrencyService: NewConcurrencyService(cache)}
	total, err := svc.GetActiveRequestCount(context.Background())
	require.NoError(t, err)
	require.Equal(t, 402, total, "duplicate account IDs must not be counted twice")
	require.Equal(t, 2, cache.calls, "large account lists are chunked")

	cache.calls, cache.fail = 0, 2
	total, err = svc.GetActiveRequestCount(context.Background())
	require.Error(t, err)
	require.Zero(t, total, "failed batches must not expose partial totals")

	repo.err = errors.New("database unavailable")
	_, err = svc.GetActiveRequestCount(context.Background())
	require.Error(t, err)
}

func TestGetActiveRequestCountEmptyAndUnavailable(t *testing.T) {
	svc := &OpsService{
		accountRepo:        &dashboardConcurrencyAccounts{},
		concurrencyService: NewConcurrencyService(&dashboardConcurrencyCache{}),
	}
	total, err := svc.GetActiveRequestCount(context.Background())
	require.NoError(t, err)
	require.Zero(t, total)

	svc.concurrencyService = NewConcurrencyService(nil)
	_, err = svc.GetActiveRequestCount(context.Background())
	require.Error(t, err)
}
