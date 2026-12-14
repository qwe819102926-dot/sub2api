//go:build unit

package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type userAccountExclusionTestCache struct {
	GatewayCache
	exclusions map[int64][]int64
	ttl        time.Duration
}

func (c *userAccountExclusionTestCache) ExcludeUserAccount(_ context.Context, userID, accountID int64, ttl time.Duration) error {
	c.exclusions[userID] = append(c.exclusions[userID], accountID)
	c.ttl = ttl
	return nil
}

func (c *userAccountExclusionTestCache) ListUserExcludedAccounts(_ context.Context, userID int64) ([]int64, error) {
	return c.exclusions[userID], nil
}

func TestDeepSeekChannelFailoverIsUserScoped(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx := WithGatewayUserID(context.Background(), 166)
	cache := &userAccountExclusionTestCache{exclusions: make(map[int64][]int64)}
	svc := &OpenAIGatewayService{cache: cache}
	account := &Account{ID: 2215, Platform: PlatformDeepseek, Extra: map[string]any{"deepseek_channel_failover_enabled": true}}
	resp := &http.Response{StatusCode: http.StatusBadRequest}
	response := []byte(`{"error":{"code":400,"message":"upstream 400: {\"code\":11128,\"msg\":\"Illegal API invocation from an unapproved channel"}}`)

	require.Nil(t, svc.failoverOpenAIUpstreamHTTPError(ctx, c, account, resp, []byte(`{"error":{"code":111280,"message":"invalid parameter"}}`), "", "deepseek-v4.1-flash"))
	require.Empty(t, cache.exclusions)
	failover := svc.failoverOpenAIUpstreamHTTPError(ctx, c, account, resp, response, "", "deepseek-v4.1-flash")
	require.NotNil(t, failover)
	require.True(t, failover.ShouldRetryNextAccount())
	require.False(t, failover.RetryableOnSameAccount)
	require.False(t, failover.ShouldReportAccountScheduleFailure())
	require.False(t, c.Writer.Written())
	require.Equal(t, 30*time.Minute, cache.ttl)
	failed := map[int64]struct{}{12: {}}
	require.Equal(t, map[int64]struct{}{12: {}, 2215: {}}, svc.withUserAccountExclusions(ctx, failed))
	require.Equal(t, failed, svc.withUserAccountExclusions(WithGatewayUserID(ctx, 167), failed))
	require.NotContains(t, failed, int64(2215))
}
