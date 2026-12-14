package service

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// OpenAIChatSessionIDExtraKey opts an OpenAI API key account into sending an
// isolated session identifier to its Chat Completions upstream.
const OpenAIChatSessionIDExtraKey = "openai_chat_session_id"

const openAIChatSessionIDHeader = "X-Session-ID"

func applyOpenAIChatSessionIDHeader(c *gin.Context, account *Account, headers http.Header, inboundBody []byte) {
	if c == nil || c.Request == nil || account == nil || !account.IsOpenAIApiKey() || !account.getExtraBool(OpenAIChatSessionIDExtraKey) {
		return
	}

	// Use the original payload because Responses and Messages conversion can
	// remove their protocol-specific session fields before sending the request.
	sessionID := openAIChatSessionID(c, inboundBody)
	if sessionID == "" {
		return
	}
	apiKeyID := getAPIKeyIDFromContext(c)
	if apiKeyID <= 0 {
		return
	}
	headers.Set(openAIChatSessionIDHeader, isolateOpenAIUpstreamSessionID(apiKeyID, codexAccountIdentitySource(c, account), sessionID))
}

func openAIChatSessionID(c *gin.Context, inboundBody []byte) string {
	if sessionID := sanitizeSessionID(c.GetHeader(openCodeSessionHeader)); sessionID != "" {
		return sessionID
	}
	if sessionID := sanitizeSessionID(explicitOpenAIHeaderSessionID(c)); sessionID != "" {
		return sessionID
	}
	if sessionID := ClaudeCodeSessionIDFromHeader(c); sessionID != "" {
		return sessionID
	}

	view := openAIRequestPayloadView(inboundBody)
	if promptCacheKey := view.Get("prompt_cache_key"); promptCacheKey.Type == gjson.String && strings.TrimSpace(promptCacheKey.Str) != "" {
		return sanitizeSessionID(promptCacheKey.Str)
	}
	userID := view.Get("metadata.user_id").Str
	if strings.HasPrefix(strings.TrimSpace(userID), "{") {
		if sessionID := strings.TrimSpace(gjson.Get(userID, "session_id").Str); sessionID != "" {
			userID = sessionID
		}
	}
	return sanitizeSessionID(userID)
}
