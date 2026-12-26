package middleware

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// ImageSubscriptionQuota runs after request body limits and authentication.
// Regular subscriptions and balance requests take the original path.
func ImageSubscriptionQuota(svc *service.SubscriptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		sub, ok := GetSubscriptionFromContext(c)
		if !ok || sub == nil || sub.ImageLimit == 0 {
			c.Next()
			return
		}
		path := c.Request.URL.Path
		if c.Request.Method == http.MethodPost && strings.HasSuffix(path, "/images/download") {
			c.Next()
			return
		}
		// Catalog, billing and completed task retrieval remain readable at zero quota.
		if c.Request.Method == http.MethodGet && !strings.Contains(path, "/responses") && !strings.Contains(path, "/realtime") && !strings.EqualFold(strings.TrimSpace(c.GetHeader("Upgrade")), "websocket") {
			c.Next()
			return
		}
		if svc == nil || c.Request.Method != http.MethodPost || strings.Contains(path, "/batch") || strings.HasSuffix(path, "/async") {
			AbortWithError(c, 403, "IMAGE_SUBSCRIPTION_ONLY", service.ErrImageSubscriptionOnly.Message)
			return
		}
		apiKey, _ := GetAPIKeyFromContext(c)
		model := ""
		body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			status := http.StatusBadRequest
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				status = http.StatusRequestEntityTooLarge
			}
			AbortWithError(c, status, "INVALID_REQUEST", "Cannot read image request body")
			return
		}
		requestmodel.ResetRequestBody(c.Request, body)
		count := int64(1)
		if strings.HasPrefix(c.ContentType(), "multipart/") {
			// Parse an independent reader. The edits gateway needs the original
			// multipart bytes, including uploaded image files, after admission.
			formRequest := c.Request.Clone(c.Request.Context())
			formRequest.Body = io.NopCloser(bytes.NewReader(body))
			formRequest.Form, formRequest.PostForm, formRequest.MultipartForm = nil, nil, nil
			if err := formRequest.ParseMultipartForm(32 << 20); err != nil {
				AbortWithError(c, 400, "INVALID_REQUEST", "Invalid image edit form")
				return
			}
			defer func() {
				if formRequest.MultipartForm != nil {
					_ = formRequest.MultipartForm.RemoveAll()
				}
			}()
			model = formRequest.FormValue("model")
			if n := formRequest.FormValue("n"); n != "" {
				value := gjson.Parse(n)
				if value.Type != gjson.Number || value.Float() != float64(value.Int()) || value.Int() < 1 {
					AbortWithError(c, 400, "INVALID_IMAGE_COUNT", "n must be a positive integer")
					return
				}
				count = value.Int()
			}
		} else {
			if !gjson.ValidBytes(body) {
				AbortWithError(c, 400, "INVALID_REQUEST", "Invalid JSON body")
				return
			}
			model = gjson.GetBytes(body, "model").String()
			// Go JSON decoders also accept N / n case variants. Reserve the
			// maximum candidate so alternate spellings cannot under-reserve.
			invalidCount := false
			gjson.ParseBytes(body).ForEach(func(key, n gjson.Result) bool {
				if strings.EqualFold(key.String(), "n") {
					if n.Type != gjson.Number || n.Float() != float64(n.Int()) || n.Int() < 1 || n.Int() > service.MaxSubscriptionImages {
						invalidCount = true
					} else {
						count = max(count, n.Int())
					}
				}
				return true
			})
			if invalidCount {
				AbortWithError(c, 400, "INVALID_IMAGE_COUNT", "image count must be a positive integer")
				return
			}
			for _, key := range []string{"n", "generationConfig.candidateCount", "generation_config.candidate_count"} {
				n := gjson.GetBytes(body, key)
				if n.Exists() {
					if n.Type != gjson.Number || n.Float() != float64(n.Int()) || n.Int() < 1 || n.Int() > service.MaxSubscriptionImages {
						AbortWithError(c, 400, "INVALID_IMAGE_COUNT", "image count must be a positive integer")
						return
					}
					count = max(count, n.Int())
				}
			}
		}
		platform := ""
		if apiKey != nil {
			platform = service.PlatformFromAPIKey(apiKey)
		}
		imageIntent := service.IsImageGenerationIntentForPlatform(path, model, body, platform)
		if strings.Contains(path, ":generateContent") || strings.Contains(path, ":streamGenerateContent") {
			modalities := gjson.GetBytes(body, "generationConfig.responseModalities")
			if !modalities.Exists() {
				modalities = gjson.GetBytes(body, "generation_config.response_modalities")
			}
			for _, modality := range modalities.Array() {
				if strings.EqualFold(modality.String(), "IMAGE") {
					imageIntent = true
				}
			}
			if strings.Contains(strings.ToLower(path), "image") {
				imageIntent = true
			}
		}
		if !imageIntent {
			AbortWithError(c, 403, "IMAGE_SUBSCRIPTION_ONLY", service.ErrImageSubscriptionOnly.Message)
			return
		}
		reservation, err := svc.ReserveImages(c.Request.Context(), sub.ID, count)
		if err != nil {
			if err == service.ErrImageQuotaExceeded {
				AbortWithError(c, 429, "IMAGE_QUOTA_EXHAUSTED", service.ErrImageQuotaExceeded.Message)
				return
			}
			if err == service.ErrSubscriptionExpired {
				AbortWithError(c, 403, "SUBSCRIPTION_EXPIRED", "生图订阅已过期")
				return
			}
			AbortWithError(c, 503, "BILLING_SERVICE_ERROR", "暂时无法校验图片额度，请稍后重试")
			return
		}
		defer reservation.HandlerDone()
		c.Request = c.Request.WithContext(service.WithInflightReservation(c.Request.Context(), reservation))
		c.Next()
	}
}
