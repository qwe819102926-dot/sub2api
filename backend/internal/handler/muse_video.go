package handler

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const museVideoTaskStatusContextKey = "sub2api.muse_video.task_status"

func (h *OpenAIGatewayHandler) MuseVideoModels(c *gin.Context) {
	key, ok := h.museVideoAPIKey(c)
	if !ok {
		return
	}
	models := []string{}
	available, err := h.museVideo.Available(c.Request.Context(), key.Group.ID)
	if err != nil {
		writeMuseVideoError(c, err)
		return
	}
	if available {
		models = append(models, service.MuseVideoModel)
	}
	if key.Group.ModelAllowlistEnabled() {
		models = key.Group.ModelAllowlist.FilterForListing(models)
	}
	data := make([]gin.H, 0, len(models))
	for _, id := range models {
		data = append(data, gin.H{"id": id, "object": "model", "owned_by": "muse"})
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": data})
}

func (h *OpenAIGatewayHandler) MuseVideoCreate(c *gin.Context) {
	key, ok := h.museVideoAPIKey(c)
	if !ok {
		return
	}
	contentType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if contentType != "application/json" {
		writeMuseVideoResponseError(c, http.StatusUnsupportedMediaType, "invalid_request", "Content-Type must be application/json")
		return
	}
	body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeMuseVideoResponseError(c, http.StatusRequestEntityTooLarge, "request_too_large", buildBodyTooLargeMessage(tooLarge.Limit))
		} else {
			writeMuseVideoResponseError(c, http.StatusBadRequest, "invalid_request", "Could not read video request")
		}
		return
	}
	request, err := service.ParseMuseVideoRequest(body)
	if err != nil {
		writeMuseVideoError(c, err)
		return
	}
	body, request, err = h.museVideo.PrepareWorkbenchRequest(c.Request.Context(), key, body, request, c.GetHeader("X-Video-Project-ID"), c.GetHeader("X-Video-Shot-ID"))
	if err != nil {
		writeMuseVideoError(c, err)
		return
	}
	setOpsRequestContext(c, request.Model, false)
	setOpsEndpointContext(c, "", int16(service.RequestTypeSync))
	if key.Group.ModelAllowlistEnabled() && len(key.Group.ModelAllowlist.FilterForListing([]string{request.Model})) == 0 {
		writeMuseVideoError(c, service.ErrMuseInvalidModel)
		return
	}
	requestLog := requestLogger(c, "handler.openai_gateway.muse_video", zap.Int64("api_key_id", key.ID))
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		writeMuseVideoResponseError(c, http.StatusUnauthorized, "invalid_api_key", "Invalid API key")
		return
	}
	if decision := h.checkSecurityAudit(c, requestLog, key, subject, service.ContentModerationProtocolOpenAIImages, request.Model, body); decision != nil && !decision.AllowNextStage {
		h.openAISecurityAuditError(c, decision)
		return
	}
	started := false
	release, acquired := h.acquireResponsesUserSlot(c, subject.UserID, subject.Concurrency, false, &started, requestLog)
	if !acquired {
		return
	}
	if release != nil {
		defer release()
	}
	subscription, _ := middleware2.GetSubscriptionFromContext(c)
	task, err := h.museVideo.Create(c.Request.Context(), key, subscription, request, body)
	if err != nil {
		if task != nil {
			c.Header("X-Video-Task-Id", task.ID)
		}
		writeMuseVideoError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", task.Response)
}

func (h *OpenAIGatewayHandler) MuseVideoStatus(c *gin.Context) {
	if task := h.museVideoTask(c); task != nil {
		// Keep the sanitized in-band task failure distinct from a gateway HTTP failure.
		c.Set(museVideoTaskStatusContextKey, true)
		c.Data(http.StatusOK, "application/json", task.Response)
	}
}

func (h *OpenAIGatewayHandler) MuseVideoContent(c *gin.Context) {
	task := h.museVideoTask(c)
	if task == nil {
		return
	}
	resp, err := h.museVideo.Content(c.Request.Context(), task, strings.TrimSpace(c.GetHeader("Range")))
	if err != nil {
		writeMuseVideoError(c, err)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	for _, name := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if value := resp.Header.Get(name); value != "" {
			c.Header(name, value)
		}
	}
	c.Header("Content-Type", "video/mp4")
	c.Header("Content-Disposition", "inline; filename="+task.ID+".mp4")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(resp.StatusCode)
	_, _ = io.Copy(c.Writer, resp.Body)
}

func (h *OpenAIGatewayHandler) museVideoTask(c *gin.Context) *service.MuseVideoTask {
	key, ok := h.museVideoAPIKey(c)
	if !ok {
		return nil
	}
	setOpsRequestContext(c, service.MuseVideoModel, false)
	task, err := h.museVideo.Get(c.Request.Context(), key, c.Param("request_id"))
	if err != nil {
		writeMuseVideoError(c, err)
		return nil
	}
	return task
}

func (h *OpenAIGatewayHandler) museVideoAPIKey(c *gin.Context) (*service.APIKey, bool) {
	c.Header("Cache-Control", "private, no-store")
	key, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || key == nil || key.User == nil || key.Group == nil || key.Group.Platform != service.PlatformMuse {
		writeMuseVideoResponseError(c, http.StatusUnauthorized, "invalid_api_key", "A Muse group API Key is required")
		return nil, false
	}
	if h.museVideo == nil {
		writeMuseVideoResponseError(c, http.StatusServiceUnavailable, "video_service_unavailable", "Muse video service is unavailable")
		return nil, false
	}
	return key, true
}

func writeMuseVideoError(c *gin.Context, err error) {
	status, code, message := service.MuseVideoError(err)
	writeMuseVideoResponseError(c, status, code, message)
}

func writeMuseVideoResponseError(c *gin.Context, status int, code, message string) {
	errorType := "invalid_request_error"
	if status >= 500 {
		errorType = "server_error"
	}
	c.JSON(status, gin.H{"error": gin.H{"message": message, "type": errorType, "param": nil, "code": code}})
}
