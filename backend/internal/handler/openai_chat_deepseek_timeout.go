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
	deepSeekTokenRouterGroup   = "ds对接60亿"
	deepSeekTokenRouterHost    = "api.tokenrouter.com"
	deepSeekCodeArtsHost       = "codearts.aitokey.asia"
	deepSeekTokenRouterTimeout = 6 * time.Minute
	deepSeekChatRequestTimeout = 8 * time.Minute
)

var (
	errDeepSeekTokenRouterTimeout = errors.New("TokenRouter attempt deadline exceeded")
	errDeepSeekChatRequestTimeout = errors.New("DeepSeek chat request deadline exceeded")
)

func isDeepSeekTokenRouterGroup(group *service.Group) bool {
	return group != nil && group.Platform == service.PlatformDeepseek && group.Name == deepSeekTokenRouterGroup
}

func shouldSwitchTokenRouterToCodeArts(account *service.Account, failoverErr *service.UpstreamFailoverError) bool {
	if account.OpenAIChatUpstreamHostname() != deepSeekTokenRouterHost {
		return false
	}
	switch failoverErr.StatusCode {
	case http.StatusTooManyRequests:
		return true
	case http.StatusForbidden:
		return true
	case http.StatusServiceUnavailable:
		return true
	default:
		return false
	}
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
