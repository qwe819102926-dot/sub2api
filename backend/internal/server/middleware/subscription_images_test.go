package middleware

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type imageAdmissionRepo struct {
	service.UserSubscriptionRepository
	count    int64
	released int
	err      error
}

func TestImageSubscriptionEditPreservesMultipartBody(t *testing.T) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	require.NoError(t, form.WriteField("model", "gpt-image-1"))
	require.NoError(t, form.WriteField("n", "2"))
	file, err := form.CreateFormFile("image", "reference.png")
	require.NoError(t, err)
	_, err = file.Write([]byte("fixture-image"))
	require.NoError(t, err)
	require.NoError(t, form.Close())
	repo := &imageAdmissionRepo{}
	svc := service.NewSubscriptionService(nil, repo, nil, nil, nil)
	defer svc.Stop()
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(string(ContextKeySubscription), &service.UserSubscription{ID: 7, ImageLimit: 10})
		c.Next()
	})
	r.Use(ImageSubscriptionQuota(svc))
	r.POST("/v1/images/edits", func(c *gin.Context) {
		data, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		require.Equal(t, body.Bytes(), data)
		c.Status(200)
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewReader(body.Bytes()))
	req.Header.Set("Content-Type", form.FormDataContentType())
	r.ServeHTTP(w, req)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Equal(t, int64(2), repo.count)
}

func (r *imageAdmissionRepo) ReserveSubscriptionImages(_ context.Context, _ int64, n int64) (string, error) {
	r.count = n
	return "test-hold", r.err
}
func (r *imageAdmissionRepo) ReleaseSubscriptionImages(context.Context, string) error {
	r.released++
	return nil
}
func (r *imageAdmissionRepo) RenewSubscriptionImages(context.Context, string) (bool, error) {
	return true, nil
}

func TestImageSubscriptionAdmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, path, body string
		code             int
		count            int64
		exhausted        bool
	}{
		{"images", "/v1/images/generations", `{"model":"gpt-image-1","n":3}`, 200, 3, false},
		{"case_variant_count", "/v1/images/generations", `{"model":"gpt-image-1","N":3}`, 200, 3, false},
		{"responses_tool", "/v1/responses", `{"model":"gpt-5","tools":[{"type":"image_generation"}]}`, 200, 1, false},
		{"gemini", "/v1beta/models/gemini-image:generateContent", `{"generationConfig":{"responseModalities":["TEXT","IMAGE"],"candidateCount":2}}`, 200, 2, false},
		{"text_rejected", "/v1/responses", `{"model":"gpt-5","input":"hello"}`, 403, 0, false},
		{"negative_rejected", "/v1/images/generations", `{"n":-1}`, 400, 0, false},
		{"fraction_rejected", "/v1/images/generations", `{"n":1.5}`, 400, 0, false},
		{"exhausted", "/v1/images/generations", `{"n":1}`, 429, 1, true},
		{"batch_not_supported", "/v1/images/batches", `{"n":1}`, 403, 0, false},
		{"async_not_supported", "/v1/images/generations/async", `{"model":"gpt-image-1","n":1}`, 403, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &imageAdmissionRepo{}
			if tc.exhausted {
				repo.err = service.ErrImageQuotaExceeded
			}
			svc := service.NewSubscriptionService(nil, repo, nil, nil, nil)
			defer svc.Stop()
			r := gin.New()
			r.Use(func(c *gin.Context) {
				c.Set(string(ContextKeySubscription), &service.UserSubscription{ID: 7, ImageLimit: 10})
				c.Next()
			})
			r.Use(ImageSubscriptionQuota(svc))
			r.POST(tc.path, func(c *gin.Context) {
				require.NotEmpty(t, service.ImageReservationIDFromContext(c.Request.Context()))
				c.Status(200)
			})
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)
			require.Equal(t, tc.code, w.Code, w.Body.String())
			require.Equal(t, tc.count, repo.count)
			if tc.code == 200 {
				require.Equal(t, 1, repo.released)
			} else {
				require.Zero(t, repo.released)
			}
		})
	}
}
