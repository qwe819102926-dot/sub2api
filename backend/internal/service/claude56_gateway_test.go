//go:build unit

package service

import (
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func claude56SignedStream() string {
	return strings.Join([]string{
		"event: message_start", "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_test\",\"model\":\"claude-opus-5-6\",\"usage\":{\"input_tokens\":5}}}", "",
		"event: content_block_start", "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"thinking\",\"thinking\":\"\",\"signature\":\"\"}}", "",
		"event: content_block_delta", "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"reason\"}}", "",
		"event: content_block_delta", "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"signature_delta\",\"signature\":\"provider-signature\"}}", "",
		"event: content_block_stop", "data: {\"type\":\"content_block_stop\",\"index\":0}", "",
		"event: message_delta", "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":5}}", "",
		"event: message_stop", "data: {\"type\":\"message_stop\"}", "",
	}, "\n")
}

func TestClaude56BufferedGatewayRetainsSignature(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	resp := &http.Response{Header: http.Header{}, Body: io.NopCloser(strings.NewReader(claude56SignedStream()))}
	_, err := (&GatewayService{}).handleResponsesBufferedStreamingResponse(resp, c, "custom-alias", "claude-opus-5-6", nil, time.Now(), apicompat.ResponsesClientToolMapping{})
	require.NoError(t, err)
	var out apicompat.ResponsesResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	require.Equal(t, "custom-alias", out.Model)
	require.NotEmpty(t, out.Output[0].EncryptedContent)
	raw, err := json.Marshal(out.Output)
	require.NoError(t, err)
	request, err := apicompat.ResponsesToAnthropicRequest(&apicompat.ResponsesRequest{Model: "claude-opus-5-6", Input: raw})
	require.NoError(t, err)
	require.Equal(t, "provider-signature", gjson.GetBytes(request.Messages[0].Content, "0.signature").String())
}

func TestClaude56AliasConvertedBeforeForwarding(t *testing.T) {
	upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(claude56SignedStream()))}}
	svc := &GatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &Account{ID: 56, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture", "model_mapping": map[string]any{"custom-alias": "claude-opus-5-6"}}}
	body := []byte("{\"model\":\"custom-alias\",\"input\":\"hello\",\"reasoning\":{\"effort\":\"xhigh\"}}")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/v1/responses", strings.NewReader(string(body)))
	_, err := svc.ForwardAsResponses(c.Request.Context(), c, account, body, nil)
	require.NoError(t, err)
	sent, err := io.ReadAll(upstream.lastReq.Body)
	require.NoError(t, err)
	require.Equal(t, "claude-opus-5-6", gjson.GetBytes(sent, "model").String())
	require.Equal(t, "adaptive", gjson.GetBytes(sent, "thinking.type").String())
	require.False(t, gjson.GetBytes(sent, "thinking.budget_tokens").Exists())
	require.Equal(t, "xhigh", gjson.GetBytes(sent, "output_config.effort").String())
}
