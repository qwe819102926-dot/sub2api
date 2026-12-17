package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const (
	deepSeekChatTimeoutGroup   = "ds对接60亿"
	deepSeekTokenRouterHost    = "api.tokenrouter.com"
	deepSeekCodeArtsHost       = "codearts.aitokey.asia"
	deepSeekTokenRouterTimeout = 6 * time.Minute
	deepSeekChatRequestTimeout = 8 * time.Minute
)

var (
	errDeepSeekTokenRouterTimeout = errors.New("TokenRouter attempt deadline exceeded")
	errDeepSeekChatRequestTimeout = errors.New("DeepSeek chat request deadline exceeded")
)

func usesDeepSeekChatTimeout(group *service.Group, stream bool) bool {
	return !stream && group != nil && group.Platform == service.PlatformDeepseek && group.Name == deepSeekChatTimeoutGroup
}

func (h *OpenAIGatewayHandler) finishDeepSeekChatTimeout(c *gin.Context) bool {
	if context.Cause(c.Request.Context()) != errDeepSeekChatRequestTimeout || c.Writer.Written() {
		return false
	}
	h.writeDeepSeekChatTimeout(c, "Upstream response timed out")
	return true
}

func (h *OpenAIGatewayHandler) writeDeepSeekChatTimeout(c *gin.Context, message string) {
	service.SetOpsUpstreamError(c, 0, message, "")
	h.errorResponse(c, http.StatusGatewayTimeout, "upstream_error", message)
}
