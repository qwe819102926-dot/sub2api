//go:build unit

package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestForwardResponses_DeepSeekNativeCacheUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%t", stream), func(t *testing.T) {
			body := []byte(fmt.Sprintf(`{"model":"deepseek-v4.1-flash","input":"hello","stream":%t}`, stream))
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			usageJSON := `{"prompt_tokens":1200,"completion_tokens":30,"total_tokens":1230,"prompt_cache_hit_tokens":800,"prompt_cache_miss_tokens":400}`
			responseBody := `{"id":"chatcmpl_cache","object":"chat.completion","model":"deepseek-v4.1-flash","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":` + usageJSON + `}`
			contentType := "application/json"
			if stream {
				contentType = "text/event-stream"
				responseBody = "data: " + `{"id":"chatcmpl_cache","object":"chat.completion.chunk","model":"deepseek-v4.1-flash","choices":[{"index":0,"delta":{"role":"assistant","content":"ok"},"finish_reason":null}]}` + "\n\n" +
					"data: " + `{"id":"chatcmpl_cache","object":"chat.completion.chunk","choices":[],"usage":` + usageJSON + `}` + "\n\ndata: [DONE]\n\n"
			}
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{contentType}},
				Body:       io.NopCloser(strings.NewReader(responseBody)),
			}}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			result, err := svc.Forward(context.Background(), c, forceChatResponsesFallbackAccount(), body)
			require.NoError(t, err)
			require.Equal(t, 1200, result.Usage.InputTokens)
			require.Equal(t, 800, result.Usage.CacheReadInputTokens)
			output := rec.Body.String()
			if stream {
				for _, line := range strings.Split(output, "\n") {
					payload := strings.TrimPrefix(line, "data: ")
					if gjson.Get(payload, "type").String() == "response.completed" {
						output = gjson.Get(payload, "response").Raw
						break
					}
				}
			}
			require.Equal(t, int64(800), gjson.Get(output, "usage.input_tokens_details.cached_tokens").Int())

			// Verify the parsed cache hits reach usage storage and are excluded
			// from ordinary input billing, rather than only appearing in the response.
			usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
			billing := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			result.Model = "gpt-5.1" // existing deterministic pricing fixture
			result.BillingModel = "gpt-5.1"
			result.Duration = time.Second
			require.NoError(t, billing.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result: result, APIKey: &APIKey{ID: 1}, User: &User{ID: 2}, Account: &Account{ID: 3},
			}))
			require.NotNil(t, usageRepo.lastLog)
			require.Equal(t, 400, usageRepo.lastLog.InputTokens)
			require.Equal(t, 800, usageRepo.lastLog.CacheReadTokens)
			expected := expectedOpenAICost(t, billing, "gpt-5.1", OpenAIUsage{InputTokens: 1200, OutputTokens: 30, CacheReadInputTokens: 800}, 1.1)
			require.InDelta(t, expected.ActualCost, usageRepo.lastLog.ActualCost, 1e-12)
		})
	}
}
