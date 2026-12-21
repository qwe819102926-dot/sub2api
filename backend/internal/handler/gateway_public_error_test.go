package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGatewayPublicErrorsHTTP(t *testing.T) {
	const raw = `{"error":{"type":"invalid_request_error","message":"CodeArts 请求约 13.0 MiB，超过上游 10 MiB 上限；请压缩上下文或新建会话后重试","code":"provider_code","param":"provider_path"},"request_id":"provider_id"}`
	const original = "CodeArts 请求约 13.0 MiB，超过上游 10 MiB 上限；请压缩上下文或新建会话后重试"
	router := gin.New()
	router.Use(GatewayOpsErrorLoggerMiddleware(nil, 0))
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		service.SetOpsUpstreamError(c, http.StatusBadRequest, original, raw)
		c.Header("X-Provider-Trace", "provider_id")
		c.Header("X-Client-Request-Id", "gateway_id")
		c.Data(http.StatusBadRequest, "application/json", []byte(raw))
		require.Equal(t, original, c.GetString(service.OpsUpstreamErrorMessageKey))
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil))
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.JSONEq(t, `{"error":{"type":"invalid_request_error","message":"请求体超过 10 MiB 上限，请压缩上下文或新建会话后重试。"}}`, recorder.Body.String())
	require.Empty(t, recorder.Header().Get("X-Provider-Trace"))
	require.Equal(t, "gateway_id", recorder.Header().Get("X-Client-Request-Id"))
}

func TestGatewayPublicErrorsOtherProvidersAndLocalValidation(t *testing.T) {
	router := gin.New()
	router.Use(GatewayPublicErrors(0))
	router.POST("/v1beta/models/:model", func(c *gin.Context) {
		service.SetOpsUpstreamError(c, http.StatusTooManyRequests, "A different vendor rejected the request", "")
		c.Header("Retry-After", "2")
		c.Data(http.StatusTooManyRequests, "text/html", []byte(`<html>A different vendor: tenant a123</html>`))
	})
	router.POST("/v1/messages", func(c *gin.Context) {
		c.JSON(http.StatusBadRequest, gin.H{"type": "error", "error": gin.H{"type": "invalid_request_error", "message": "model is required"}})
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1beta/models/example", nil))
	require.Equal(t, http.StatusTooManyRequests, recorder.Code)
	require.JSONEq(t, `{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","message":"Too many requests. Try again later."}}`, recorder.Body.String())
	require.Equal(t, "2", recorder.Header().Get("Retry-After"))
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/messages", nil))
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "model is required")
}

func TestMuseTaskStatusPreservesSanitizedFailure(t *testing.T) {
	router := gin.New()
	router.Use(GatewayPublicErrors(0))
	const body = `{"id":"task_example","status":"failed","error":"Muse rejected the requested content","error_code":"content_rejected"}`
	router.GET("/v1/videos/:request_id", func(c *gin.Context) {
		c.Set(museVideoTaskStatusContextKey, true)
		c.Data(http.StatusOK, "application/json", []byte(body))
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/videos/task_example", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, body, recorder.Body.String())
}

func TestGatewayPublicErrorsSSE(t *testing.T) {
	router := gin.New()
	router.Use(GatewayPublicErrors(0))
	const success = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"CodeArts is user content\"}\n\n"
	router.POST("/v1/responses", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		parts := []string{success, "event: response.failed\r\ndata: {\"type\":\"response.failed\",\r\n",
			"data: \"response\":{\"id\":\"provider_id\",\"error\":{\"message\":\"unlisted provider failure\"}}}\r\n\r\n"}
		for _, part := range parts {
			n, err := c.Writer.WriteString(part)
			require.NoError(t, err)
			require.Equal(t, len(part), n)
			c.Writer.Flush()
		}
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/responses", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), success)
	require.Contains(t, recorder.Body.String(), "event: response.failed\n")
	require.Contains(t, recorder.Body.String(), "The service could not complete the request.")
	require.NotContains(t, recorder.Body.String(), "provider_id")
	require.NotContains(t, recorder.Body.String(), "unlisted provider")
}
