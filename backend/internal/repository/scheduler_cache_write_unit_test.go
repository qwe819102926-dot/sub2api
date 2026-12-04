//go:build unit

package repository

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type schedulerWriteObserver struct {
	mu        sync.Mutex
	sets      []string
	reads     int
	failRead  bool
	failWrite bool
}

func (h *schedulerWriteObserver) DialHook(next redis.DialHook) redis.DialHook { return next }
func (h *schedulerWriteObserver) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if strings.EqualFold(cmd.Name(), "mget") {
			h.mu.Lock()
			h.reads++
			fail := h.failRead
			h.mu.Unlock()
			if fail {
				return errors.New("injected MGET failure")
			}
		}
		return next(ctx, cmd)
	}
}
func (h *schedulerWriteObserver) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		h.mu.Lock()
		fail := h.failWrite
		for _, cmd := range cmds {
			if cmd.Name() == "set" {
				key, ok := cmd.Args()[1].(string)
				if !ok {
					return errors.New("unexpected SET key")
				}
				h.sets = append(h.sets, key)
			}
		}
		h.mu.Unlock()
		if fail {
			return errors.New("injected write failure")
		}
		return next(ctx, cmds)
	}
}
func (h *schedulerWriteObserver) reset() { h.mu.Lock(); h.sets = nil; h.reads = 0; h.mu.Unlock() }
func newObservedSchedulerCache(t *testing.T, chunk int) (*schedulerCache, *schedulerWriteObserver) {
	t.Helper()
	cache := newSchedulerCacheUnit(t)
	cache.writeChunkSize = chunk
	require.NoError(t, cache.rdb.Ping(context.Background()).Err())
	observer := &schedulerWriteObserver{}
	cache.rdb.AddHook(observer)
	return cache, observer
}
func TestSchedulerCacheWriteAccountIDsSkipsUnchangedPayloads(t *testing.T) {
	ctx := context.Background()
	cache, observer := newObservedSchedulerCache(t, 2)
	account := service.Account{ID: 901, Platform: service.PlatformMiniMax, Name: "same", GroupIDs: []int64{77}, Credentials: map[string]any{service.UpstreamRecoveryEnabledCredential: true, "account_scheduling_threshold": 75.0}}
	ids, err := cache.writeAccountIDs(ctx, []service.Account{account, account})
	require.NoError(t, err)
	require.Equal(t, []int64{901, 901}, ids)
	require.NoError(t, cache.UpdateLastUsed(ctx, map[int64]time.Time{901: time.Now().UTC()}))
	hotKey := schedulerAccountLastUsedPrefix + "901"
	hotBefore, err := cache.rdb.Get(ctx, hotKey).Result()
	require.NoError(t, err)
	observer.reset()
	ids, err = cache.writeAccountIDs(ctx, []service.Account{account, account})
	require.NoError(t, err)
	require.Equal(t, []int64{901, 901}, ids)
	require.Empty(t, observer.sets)
	require.Equal(t, 1, observer.reads)
	hotAfter, err := cache.rdb.Get(ctx, hotKey).Result()
	require.NoError(t, err)
	require.Equal(t, hotBefore, hotAfter)
	cached, err := cache.GetAccount(ctx, 901)
	require.NoError(t, err)
	require.Equal(t, []int64{77}, cached.GroupIDs)
	require.Equal(t, true, cached.Credentials[service.UpstreamRecoveryEnabledCredential])
}
func TestSchedulerCacheWriteAccountIDsOnlyWritesChangedKeysAcrossChunks(t *testing.T) {
	ctx := context.Background()
	cache, observer := newObservedSchedulerCache(t, 1)
	accounts := []service.Account{{ID: 911, Platform: service.PlatformOpenAI, Name: "one"}, {ID: 912, Platform: service.PlatformMiniMax, Name: "two"}}
	_, err := cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	accounts[1].Priority = 9
	observer.reset()
	_, err = cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	require.Equal(t, []string{schedulerAccountKey("912"), schedulerAccountMetaKey("912")}, observer.sets)
	require.Equal(t, 2, observer.reads)
	observer.reset()
	note := "full only"
	accounts[1].Notes = &note
	_, err = cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	require.Equal(t, []string{schedulerAccountKey("912")}, observer.sets)
}
func TestSchedulerCacheWriteAccountIDsRepairsMissingMetadata(t *testing.T) {
	ctx := context.Background()
	cache, observer := newObservedSchedulerCache(t, 1)
	accounts := []service.Account{{ID: 921, Platform: service.PlatformMiniMax}}
	_, err := cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	require.NoError(t, cache.rdb.Del(ctx, schedulerAccountMetaKey("921")).Err())
	observer.reset()
	_, err = cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	require.Equal(t, []string{schedulerAccountMetaKey("921")}, observer.sets)
}
func TestSchedulerCacheWriteAccountIDsReadFailureStillPublishesChangedAccount(t *testing.T) {
	ctx := context.Background()
	cache, observer := newObservedSchedulerCache(t, 1)
	accounts := []service.Account{{ID: 931, Platform: service.PlatformOpenAI}}
	_, err := cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	observer.reset()
	observer.failRead = true
	accounts[0].Platform = service.PlatformMiniMax
	ids, err := cache.writeAccountIDs(ctx, accounts)
	require.NoError(t, err)
	require.Equal(t, []int64{931}, ids)
	require.Equal(t, []string{schedulerAccountKey("931"), schedulerAccountMetaKey("931")}, observer.sets)
	observer.failRead = false
	cached, err := cache.GetAccount(ctx, 931)
	require.NoError(t, err)
	require.Equal(t, service.PlatformMiniMax, cached.Platform)
}
func TestSchedulerCacheWriteAccountIDsReturnsWriteFailure(t *testing.T) {
	cache, observer := newObservedSchedulerCache(t, 1)
	observer.failWrite = true
	ids, err := cache.writeAccountIDs(context.Background(), []service.Account{{ID: 941, Platform: service.PlatformMiniMax}})
	require.ErrorContains(t, err, "injected write failure")
	require.Nil(t, ids)
}
func TestSchedulerCacheWriteAccountIDsPreservesLastDuplicateValue(t *testing.T) {
	cache, observer := newObservedSchedulerCache(t, 3)
	ctx := context.Background()
	original := service.Account{ID: 951, Platform: service.PlatformMiniMax, Name: "original"}
	_, err := cache.writeAccountIDs(ctx, []service.Account{original})
	require.NoError(t, err)
	changed := original
	changed.Name = "changed"
	observer.reset()
	ids, err := cache.writeAccountIDs(ctx, []service.Account{changed, original})
	require.NoError(t, err)
	require.Equal(t, []int64{951, 951}, ids)
	cached, err := cache.GetAccount(ctx, 951)
	require.NoError(t, err)
	require.Equal(t, "original", cached.Name)
}
