//go:build integration

package handler

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestGroupUserConcurrencySharesSlotsAcrossKeysAndTransports(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cache := repository.NewConcurrencyCache(client, 15, 900)
	helper := NewConcurrencyHelper(service.NewConcurrencyService(cache), SSEPingFormatNone, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	group := &service.Group{ID: 10, UserConcurrencyLimit: 1}
	firstKey := &service.APIKey{ID: 101, UserID: 7, Group: group}
	secondKey := &service.APIKey{ID: 102, UserID: 7, Group: group}
	c, _ := newHelperTestContext(http.MethodPost, "/v1/messages")
	c.Request = c.Request.WithContext(ctx)
	c.Set(string(middleware.ContextKeyAPIKey), firstKey)
	var streamStarted bool
	release, err := helper.AcquireUserSlotWithWait(c, 7, 3, false, &streamStarted)
	require.NoError(t, err)
	release = wrapReleaseOnDone(ctx, release)
	defer release()

	otherRequest, _ := newHelperTestContext(http.MethodPost, "/v1/responses")
	otherRequest.Set(string(middleware.ContextKeyAPIKey), secondKey)
	blockedRelease, err := helper.AcquireUserSlotWithWait(otherRequest, 7, 3, false, &streamStarted)
	require.Nil(t, blockedRelease)
	var limitErr *ConcurrencyError
	require.ErrorAs(t, err, &limitErr)
	require.Equal(t, groupUserConcurrencySlot, limitErr.SlotType)
	status, _, _, _ := concurrencyErrorResponse(err, "user")
	require.Equal(t, http.StatusTooManyRequests, status)

	wsRelease, allowed, err := helper.TryAcquireUserSlotForAPIKey(context.Background(), 7, 3, secondKey)
	require.NoError(t, err)
	require.False(t, allowed)
	require.Nil(t, wsRelease)

	otherGroup := &service.APIKey{ID: 103, UserID: 7, Group: &service.Group{ID: 11, UserConcurrencyLimit: 1}}
	otherGroupRelease, allowed, err := helper.TryAcquireUserSlotForAPIKey(context.Background(), 7, 3, otherGroup)
	require.NoError(t, err)
	require.True(t, allowed)
	defer otherGroupRelease()

	otherUser := &service.APIKey{ID: 104, UserID: 8, Group: group}
	otherUserRelease, allowed, err := helper.TryAcquireUserSlotForAPIKey(context.Background(), 8, 3, otherUser)
	require.NoError(t, err)
	require.True(t, allowed)
	defer otherUserRelease()

	count, err := cache.GetUserConcurrency(context.Background(), 7)
	require.NoError(t, err)
	require.Equal(t, 2, count, "rejected requests must return their global slots")

	uncappedGroup := &service.APIKey{ID: 105, UserID: 7, Group: &service.Group{ID: 12}}
	_, allowed, err = helper.TryAcquireUserSlotForAPIKey(context.Background(), 7, 2, uncappedGroup)
	require.NoError(t, err)
	require.False(t, allowed, "the global user limit must still apply")

	cancel()
	require.Eventually(t, func() bool {
		count, err := cache.GetUserConcurrency(context.Background(), 7)
		return err == nil && count == 1
	}, time.Second, 10*time.Millisecond, "canceling the request must release its slots")
	wsRelease, allowed, err = helper.TryAcquireUserSlotForAPIKey(context.Background(), 7, 3, secondKey)
	require.NoError(t, err)
	require.True(t, allowed)
	wsRelease()
}

func TestWebSocketWaitPreservesGroupUserLimitAndReturnsGlobalSlot(t *testing.T) {
	for _, waited := range []bool{false, true} {
		t.Run(map[bool]string{false: "immediate", true: "after_global_wait"}[waited], func(t *testing.T) {
			server := miniredis.RunT(t)
			client := redis.NewClient(&redis.Options{Addr: server.Addr()})
			t.Cleanup(func() { _ = client.Close() })
			cache := repository.NewConcurrencyCache(client, 15, 900)
			helper := NewConcurrencyHelper(service.NewConcurrencyService(cache), SSEPingFormatNone, time.Second)
			ctx := context.Background()
			group := &service.Group{ID: 21, UserConcurrencyLimit: 1}
			first := &service.APIKey{ID: 211, UserID: 7, Group: group}
			second := &service.APIKey{ID: 212, UserID: 7, Group: group}
			holder, acquired, err := helper.TryAcquireUserSlotForAPIKey(ctx, 7, 3, first)
			require.NoError(t, err)
			require.True(t, acquired)
			defer holder()
			if waited {
				other := &service.APIKey{ID: 213, UserID: 7, Group: &service.Group{ID: 22}}
				releaseOther, ok, acquireErr := helper.TryAcquireUserSlotForAPIKey(ctx, 7, 3, other)
				require.NoError(t, acquireErr)
				require.True(t, ok)
				defer releaseOther()
				timer := time.AfterFunc(150*time.Millisecond, releaseOther)
				defer timer.Stop()
			}
			limit := 3
			if waited {
				limit = 2
			}
			release, err := helper.AcquireUserSlotForAPIKeyWithWait(ctx, 7, limit, second, 2*time.Second)
			require.Nil(t, release)
			var concurrencyErr *ConcurrencyError
			require.ErrorAs(t, err, &concurrencyErr)
			require.Equal(t, groupUserConcurrencySlot, concurrencyErr.SlotType)
			count, err := cache.GetUserConcurrency(ctx, 7)
			require.NoError(t, err)
			require.Equal(t, 1, count, "a denied group slot must not leak its global slot")
			counts, err := service.NewConcurrencyService(cache).GetAPIKeyConcurrencyBatch(ctx, []int64{second.ID})
			require.NoError(t, err)
			require.Zero(t, counts[second.ID])
			holder()
			release, err = helper.AcquireUserSlotForAPIKeyWithWait(ctx, 7, limit, second, time.Second)
			require.NoError(t, err)
			require.NotNil(t, release)
			release()
			count, err = cache.GetUserConcurrency(ctx, 7)
			require.NoError(t, err)
			require.Zero(t, count)
		})
	}
}
