package handler

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

func (h *OpenAIGatewayHandler) workbenchOwner(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "Authentication required")
		return 0, false
	}
	if h.museVideo == nil {
		response.Error(c, 503, "Video service unavailable")
		return 0, false
	}
	return subject.UserID, true
}

func (h *OpenAIGatewayHandler) VideoProjects(c *gin.Context) {
	owner, ok := h.workbenchOwner(c)
	if !ok {
		return
	}
	projects, err := h.museVideo.WorkbenchRepository().ListVideoProjects(c.Request.Context(), owner)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, projects)
}

func (h *OpenAIGatewayHandler) SaveVideoProject(c *gin.Context) {
	owner, ok := h.workbenchOwner(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	var project service.VideoProject
	if err := c.ShouldBindJSON(&project); err != nil {
		response.InvalidRequest(c)
		return
	}
	if project.ID != c.Param("id") {
		response.InvalidRequest(c)
		return
	}
	if response.ErrorFrom(c, service.ValidateVideoProject(&project)) {
		return
	}
	store := h.museVideo.WorkbenchRepository()
	assets, err := store.ListVideoAssets(c.Request.Context(), owner)
	if response.ErrorFrom(c, err) {
		return
	}
	available := make(map[string]bool, len(assets))
	for _, asset := range assets {
		available[asset.ID] = true
	}
	for _, shot := range project.Shots {
		for _, id := range shot.AssetIDs {
			if !available[id] {
				response.NotFound(c, "Reference image not found")
				return
			}
		}
	}
	if response.ErrorFrom(c, store.SaveVideoProject(c.Request.Context(), owner, &project)) {
		return
	}
	response.Success(c, project)
}

func (h *OpenAIGatewayHandler) DeleteVideoProject(c *gin.Context) {
	owner, ok := h.workbenchOwner(c)
	if !ok {
		return
	}
	if _, err := uuid.Parse(c.Param("id")); err != nil {
		response.InvalidRequest(c)
		return
	}
	if response.ErrorFrom(c, h.museVideo.WorkbenchRepository().DeleteVideoProject(c.Request.Context(), owner, c.Param("id"))) {
		return
	}
	response.Success(c, nil)
}

func (h *OpenAIGatewayHandler) VideoAssets(c *gin.Context) {
	owner, ok := h.workbenchOwner(c)
	if !ok {
		return
	}
	assets, err := h.museVideo.WorkbenchRepository().ListVideoAssets(c.Request.Context(), owner)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, assets)
}

func (h *OpenAIGatewayHandler) UploadVideoAsset(c *gin.Context) {
	owner, ok := h.workbenchOwner(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, (5<<20)+(64<<10))
	if err := c.Request.ParseMultipartForm(5 << 20); err != nil {
		response.BadRequest(c, "Upload an image up to 5 MB")
		return
	}
	defer func() { _ = c.Request.MultipartForm.RemoveAll() }()
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "Image file required")
		return
	}
	defer func() { _ = file.Close() }()
	body, err := io.ReadAll(io.LimitReader(file, (5<<20)+1))
	if err != nil || len(body) > 5<<20 {
		response.BadRequest(c, "Image must be up to 5 MB")
		return
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(body))
	types := map[string]string{"jpeg": "image/jpeg", "png": "image/png", "gif": "image/gif", "webp": "image/webp"}
	if err != nil || types[format] == "" || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 40_000_000 {
		response.BadRequest(c, "Use a valid JPG, PNG, GIF or WebP image up to 40 megapixels")
		return
	}
	name := strings.TrimSpace(header.Filename)
	if len(name) > 200 {
		name = "Reference image"
	}
	asset := service.VideoAsset{ID: uuid.NewString(), Name: name, ContentType: types[format], Size: len(body), Content: body}
	if response.ErrorFrom(c, h.museVideo.WorkbenchRepository().SaveVideoAsset(c.Request.Context(), owner, &asset)) {
		return
	}
	response.Success(c, asset)
}

func (h *OpenAIGatewayHandler) VideoAssetContent(c *gin.Context) {
	owner, ok := h.workbenchOwner(c)
	if !ok {
		return
	}
	if _, err := uuid.Parse(c.Param("id")); err != nil {
		response.InvalidRequest(c)
		return
	}
	asset, err := h.museVideo.WorkbenchRepository().GetVideoAsset(c.Request.Context(), owner, c.Param("id"))
	if response.ErrorFrom(c, err) {
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, asset.ContentType, asset.Content)
}

func (h *OpenAIGatewayHandler) DeleteVideoAsset(c *gin.Context) {
	owner, ok := h.workbenchOwner(c)
	if !ok {
		return
	}
	if _, err := uuid.Parse(c.Param("id")); err != nil {
		response.InvalidRequest(c)
		return
	}
	if response.ErrorFrom(c, h.museVideo.WorkbenchRepository().DeleteVideoAsset(c.Request.Context(), owner, c.Param("id"))) {
		return
	}
	response.Success(c, nil)
}

func (h *OpenAIGatewayHandler) VideoHistory(c *gin.Context) {
	owner, ok := h.workbenchOwner(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	if page > 10000 {
		response.InvalidRequest(c)
		return
	}
	project := c.Query("project_id")
	if project != "" {
		if _, err := uuid.Parse(project); err != nil {
			response.InvalidRequest(c)
			return
		}
	}
	items, err := h.museVideo.WorkbenchRepository().ListVideoHistory(c.Request.Context(), owner, project, 50, (page-1)*50)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, items)
}

func (h *OpenAIGatewayHandler) VideoEstimate(c *gin.Context) {
	owner, ok := h.workbenchOwner(c)
	if !ok {
		return
	}
	keyID, err := strconv.ParseInt(c.Query("key_id"), 10, 64)
	if err != nil {
		response.InvalidRequest(c)
		return
	}
	prices, err := h.museVideo.EstimateVideo(c.Request.Context(), owner, keyID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, prices)
}
