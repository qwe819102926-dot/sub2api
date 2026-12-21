package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

func TestMuseVideoRequestDuration(t *testing.T) {
	for _, tc := range []struct {
		field   string
		seconds int
	}{
		{"", 6}, {`,"duration":4`, 4}, {`,"duration":30`, 30},
		{`,"duration":31`, 0}, {`,"duration":3`, 0}, {`,"duration":0`, 0}, {`,"duration":null`, 0}, {`,"duration":5.5`, 0},
	} {
		req, err := ParseMuseVideoRequest([]byte(`{"model":"muse-video-2.0","prompt":"a blue boat"` + tc.field + "}"))
		if tc.seconds == 0 {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, tc.seconds, req.Duration)
	}
}

func TestMuseVideoCompletedStatusUsesLocalDownloadAndActualDuration(t *testing.T) {
	task := &MuseVideoTask{ID: "task_public", Status: "completed", CreatedAt: time.Now()}
	var response museUpstreamStatus
	require.NoError(t, json.Unmarshal([]byte(`{"id":"private_id","status":"completed","url":"https://upstream.test/media/x","video":{"url":"https://upstream.test/media/x","duration_ms":30000},"result":{"url":"https://upstream.test/media/x","filename":"private-file.mp4"},"upstream_text":"private-text"}`), &response))
	require.Equal(t, 30, museBillableSeconds(response, 6))
	require.Equal(t, 6, museBillableSeconds(museUpstreamStatus{}, 6))
	output := string(musePublicStatus(task, response))
	require.Contains(t, output, "/v1/videos/task_public/content")
	require.Contains(t, output, `"task_id":"task_public"`)
	require.NotContains(t, output, "private")
	require.NotContains(t, output, "upstream.test")
}

type museRequestRecorder struct {
	t *testing.T
}

func (r museRequestRecorder) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	require.Equal(r.t, "https://example.org/muse/v1/videos/task_123/content", req.URL.String())
	require.Equal(r.t, "Bearer upstream-key", req.Header.Get("Authorization"))
	require.Equal(r.t, "bytes=10-14", req.Header.Get("Range"))
	require.True(r.t, HTTPUpstreamRedirectsDisabled(req.Context()))
	return &http.Response{StatusCode: http.StatusPartialContent, Body: io.NopCloser(strings.NewReader("video"))}, nil
}

func (r museRequestRecorder) DoWithTLS(*http.Request, string, int64, int, *tlsfingerprint.Profile) (*http.Response, error) {
	r.t.Fatal("unexpected TLS override")
	return nil, nil
}

func TestMuseVideoUpstreamRequest(t *testing.T) {
	account := &Account{Platform: PlatformMuse, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "upstream-key"}}
	resp, err := requestMuse(context.Background(), museRequestRecorder{t}, account, "https://example.org/muse/v1", http.MethodGet, "/v1/videos/task_123/content", nil, "bytes=10-14")
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
}
