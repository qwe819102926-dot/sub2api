//go:build unit

package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestForwardResponses_ChatFallbackIsolatedSessionID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const inbound = "codex-thread-1"
	const headerSession = "codex-header-thread"

	forward := func(t *testing.T, enabled bool, keyID int64, cacheKey bool, sessionHeader, override string) string {
		t.Helper()
		account := forceChatResponsesFallbackAccount()
		if enabled {
			account.Extra[OpenAIChatSessionIDExtraKey] = true
		}
		if override != "" {
			account.Credentials[credKeyHeaderOverrideEnabled] = true
			account.Credentials[credKeyHeaderOverrides] = map[string]any{"x-session-id": override}
		}
		body := []byte("{\"model\":\"gpt-5.4\",\"input\":\"hello\"}")
		if cacheKey {
			body = []byte("{\"model\":\"gpt-5.4\",\"input\":\"hello\",\"prompt_cache_key\":\"" + inbound + "\"}")
		}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
		c.Request.Header.Set(openAIChatSessionIDHeader, sessionHeader)
		if keyID > 0 {
			c.Set("api_key", &APIKey{ID: keyID})
		}
		upstream := &httpUpstreamRecorder{resp: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader("{\"id\":\"chatcmpl_session\",\"object\":\"chat.completion\",\"model\":\"gpt-5.4\",\"choices\":[{\"index\":0,\"message\":{\"role\":\"assistant\",\"content\":\"ok\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1,\"total_tokens\":2}}")),
		}}
		svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}

		_, err := svc.Forward(context.Background(), c, account, body)
		require.NoError(t, err)
		require.Equal(t, "/v1/chat/completions", upstream.lastReq.URL.Path)
		var sessions []string
		for name, values := range upstream.lastReq.Header {
			if strings.EqualFold(name, openAIChatSessionIDHeader) {
				sessions = append(sessions, values...)
			}
		}
		require.LessOrEqual(t, len(sessions), 1)
		return strings.Join(sessions, "")
	}

	first := forward(t, true, 7, true, "", "")
	require.Equal(t, isolateOpenAIUpstreamSessionID(7, forceChatResponsesFallbackAccount(), inbound), first)
	require.NotEqual(t, inbound, first)
	require.Equal(t, first, forward(t, true, 7, true, "", ""))
	require.NotEqual(t, first, forward(t, true, 8, true, "", ""))
	require.Equal(t, isolateOpenAIUpstreamSessionID(7, forceChatResponsesFallbackAccount(), headerSession),
		forward(t, true, 7, true, headerSession, ""))
	require.Empty(t, forward(t, false, 7, true, headerSession, ""))
	require.Empty(t, forward(t, true, 7, false, "", ""))
	require.Empty(t, forward(t, true, 0, true, headerSession, ""))
	require.Equal(t, "override", forward(t, true, 7, true, headerSession, "override"))
}

func TestOpenAIChatSessionIDFromMessagesMetadata(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	body := []byte("{\"metadata\":{\"user_id\":\"{\\\"session_id\\\":\\\"claude-conversation\\\"}\"}}")
	require.Equal(t, "claude-conversation", openAIChatSessionID(c, body))
}
