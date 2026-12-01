package middleware

import (
	"errors"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/gin-gonic/gin"
)

// WithGroupBodyLimits runs after authentication and before model extraction or
// routing reads the body. Unconfigured groups keep the existing fast path.
func WithGroupBodyLimits(limits map[int64]int64, next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey, ok := GetAPIKeyFromContext(c)
		if !ok || apiKey == nil || apiKey.Group == nil || c.Request == nil {
			next(c)
			return
		}
		limit := limits[apiKey.Group.ID]
		if limit <= 0 || c.Request.Body == nil || c.Request.Body == http.NoBody {
			next(c)
			return
		}
		if routeLimit := c.GetInt64(requestBodyLimitKey); routeLimit > 0 && routeLimit < limit {
			limit = routeLimit
		}
		c.Set(requestBodyLimitKey, limit)
		c.Request = httputil.WithRequestBodyLimit(c.Request, limit)
		body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			status, message := http.StatusBadRequest, "Failed to read request body"
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				status = http.StatusRequestEntityTooLarge
				message = httputil.BodyTooLargeMessage(maxErr.Limit)
			}
			writeGatewayInvalidRequest(c, status, message)
			c.Abort()
			return
		}
		requestmodel.ResetRequestBody(c.Request, body)
		next(c)
	}
}
