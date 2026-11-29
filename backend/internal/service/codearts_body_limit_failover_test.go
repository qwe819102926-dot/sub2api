//go:build unit

package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const codeArtsParameterError = `{"error":{"code":"codearts_parameter_rejected","message":"上游返回（InferHub.001001005.400）：The request param is invalid, Please check it","type":"invalid_request_error"}}`
const codeArtsBodySizeError = `{"error":{"code":"codearts_invalid_input","message":"CodeArts 请求约 10.6 MiB，超过上游 10 MiB 上限；请压缩上下文或新建会话后重试","type":"invalid_request_error"}}`

func TestCodeArtsBodyLimitClassification(t *testing.T) {
	require.True(t, isOpenAIRequestBodyTooLargeError(400, "", []byte(codeArtsBodySizeError)))
	require.False(t, isOpenAIRequestBodyTooLargeError(400, "", []byte(codeArtsParameterError)))
	for _, tt := range []struct {
		name         string
		status, size int
		body         string
		want         bool
	}{
		{"at_limit", 400, 10 << 20, codeArtsParameterError, true},
		{"over_limit", 400, 11 << 20, codeArtsParameterError, true},
		{"below_limit", 400, (10 << 20) - 1, codeArtsParameterError, false},
		{"unknown_size", 400, 0, codeArtsParameterError, false},
		{"unrelated_status", 403, 11 << 20, codeArtsParameterError, false},
		{"other_provider", 400, 11 << 20, strings.Replace(codeArtsParameterError, "codearts_parameter_rejected", "invalid_request", 1), false},
		{"other_code", 400, 11 << 20, strings.Replace(codeArtsParameterError, "001001005", "81001", 1), false},
		{"echoed_input", 400, 11 << 20, `{"error":{"message":"invalid input"},"input":` + codeArtsParameterError + `}`, false},
		{"context_limit", 400, 11 << 20, strings.Replace(codeArtsParameterError, `{"error":`, `{"code":"context_length_exceeded","error":`, 1), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, isCodeArtsLargeRequestParameterError(tt.status, []byte(tt.body), tt.size))
		})
	}
}

func TestCodeArtsRawChatBodyLimitFailsOverBeforeWriting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name, errorBody string
		size            int
		failover        bool
	}{
		{"explicit_limit", codeArtsBodySizeError, 64, true},
		{"large_parameter_error", codeArtsParameterError, 10 << 20, true},
		{"small_parameter_error", codeArtsParameterError, 64, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte(`{"model":"deepseek-v4.1-flash","messages":[{"role":"user","content":"` + strings.Repeat("x", tt.size) + `"}],"stream":false}`)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: 400, Header: http.Header{"Content-Type": {"application/json"}},
				Body: io.NopCloser(strings.NewReader(tt.errorBody)),
			}}
			cfg := rawChatCompletionsTestConfig()
			repo := &tempUnschedulableOpenAIAccountRepo{}
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream,
				rateLimitService: NewRateLimitService(repo, nil, cfg, nil, nil),
			}
			account := rawChatCompletionsTestAccount()
			account.Platform = PlatformDeepseek
			account.Credentials["pool_mode"] = true
			account.Credentials["temp_unschedulable_enabled"] = tt.failover
			account.Credentials["temp_unschedulable_rules"] = []any{map[string]any{
				"error_code": float64(400), "keywords": []any{"MiB", "InferHub.001001005.400"}, "duration_minutes": float64(1),
			}}
			account.Extra = map[string]any{"openai_responses_supported": false}
			result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
			require.Nil(t, result)
			var failoverErr *UpstreamFailoverError
			if !tt.failover {
				require.False(t, errors.As(err, &failoverErr))
				require.Equal(t, 400, rec.Code)
				return
			}
			require.ErrorAs(t, err, &failoverErr)
			require.True(t, failoverErr.IsOpenAIRequestBodyTooLarge())
			require.True(t, failoverErr.ShouldRetryNextAccount())
			require.False(t, failoverErr.RetryableOnSameAccount)
			require.Equal(t, 413, failoverErr.ClientStatusCode)
			require.False(t, c.Writer.Written())
			require.Empty(t, rec.Body.String())
			require.Zero(t, repo.modelRateLimitAccountID, "body size limits must not disable scheduling for other requests")
			require.JSONEq(t, string(body), string(upstream.lastBody))

			// An eligible alternative accepts the original request unchanged.
			upstream.resp = &http.Response{StatusCode: http.StatusOK,
				Header: http.Header{"Content-Type": {"application/json"}},
				Body:   io.NopCloser(strings.NewReader(`{"id":"chatcmpl-fallback","model":"deepseek-v4.1-flash","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)),
			}
			secondRecorder := httptest.NewRecorder()
			secondContext, _ := gin.CreateTestContext(secondRecorder)
			secondContext.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			alternative := *account
			alternative.ID++
			result, err = svc.ForwardAsChatCompletions(context.Background(), secondContext, &alternative, body, "", "")
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, http.StatusOK, secondRecorder.Code)
			require.Contains(t, secondRecorder.Body.String(), `"content":"OK"`)
			require.JSONEq(t, string(body), string(upstream.lastBody))
		})
	}
}

func TestCodeArtsBodyLimitDoesNotOverrideCyberPolicy(t *testing.T) {
	body := []byte(strings.Replace(codeArtsBodySizeError, "codearts_invalid_input", "cyber_policy", 1))
	svc := &OpenAIGatewayService{}
	account := rawChatCompletionsTestAccount()
	require.Nil(t, svc.failoverOpenAIUpstreamHTTPError(context.Background(), nil, account,
		&http.Response{StatusCode: http.StatusBadRequest}, body, "", "deepseek-v4.1-flash", 11<<20))
}
