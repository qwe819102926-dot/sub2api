//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type miniMaxQuotaRepo struct {
	AccountRepository
	updates map[string]any
}

func (r *miniMaxQuotaRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	r.updates = updates
	return nil
}

func TestMiniMaxQuotaProbePersistsUsageAndRespectsRegion(t *testing.T) {
	for _, host := range []string{"api.minimaxi.com", "api.minimax.io"} {
		t.Run(host, func(t *testing.T) {
			repo := &miniMaxQuotaRepo{}
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(`{
					"base_resp":{"status_code":0},"current_subscribe_title":"Pro",
					"model_remains":[{"model_name":"general","current_interval_remaining_percent":25,
					"end_time":1796342400000,"current_weekly_status":1,
					"current_weekly_remaining_percent":60,"weekly_end_time":1796947200000}]
				}`)),
			}}
			account := codingAccount(PlatformMiniMax)
			account.Credentials["base_url"] = "https://" + host + "/anthropic"
			result, err := NewCNProviderQuotaService(repo, nil, upstream, nil).QueryUsageForAccount(context.Background(), account)
			require.NoError(t, err)
			require.True(t, result.Success)
			require.True(t, result.Persisted)
			require.Equal(t, "Pro", result.PlanLevel)
			require.Equal(t, "https://"+host+"/v1/api/openplatform/coding_plan/remains", upstream.lastReq.URL.String())
			require.Equal(t, http.MethodGet, upstream.lastReq.Method)
			require.Equal(t, "Bearer sk-test", upstream.lastReq.Header.Get("Authorization"))
			require.Equal(t, 75.0, repo.updates["minimax_5h_used_percent"])
			require.Equal(t, 40.0, repo.updates["minimax_weekly_used_percent"])
		})
	}
}

func TestMiniMaxQuotaProbeBusinessErrorPreservesSnapshot(t *testing.T) {
	repo := &miniMaxQuotaRepo{}
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"base_resp":{"status_code":1004,"status_msg":"invalid key"}}`)),
	}}
	result, err := NewCNProviderQuotaService(repo, nil, upstream, nil).QueryUsageForAccount(context.Background(), codingAccount(PlatformMiniMax))
	require.NoError(t, err)
	require.False(t, result.Success)
	require.Contains(t, result.Error, "1004")
	require.Nil(t, repo.updates)
}

func TestMiniMaxQuotaProbeRejectsRelayBeforeSendingKey(t *testing.T) {
	account := codingAccount(PlatformMiniMax)
	account.Credentials["base_url"] = "https://relay.example.com/minimax.io/v1"
	upstream := &recordingHTTPUpstream{}
	_, err := NewCNProviderQuotaService(&miniMaxQuotaRepo{}, nil, upstream, nil).QueryUsageForAccount(context.Background(), account)
	requireReason(t, err, "CN_QUOTA_NOT_CODING_PLAN")
	require.Zero(t, upstream.calls)
}
