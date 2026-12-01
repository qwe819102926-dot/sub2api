package middleware

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
)

func groupBodyLimitRouter(groupID, limit int64, handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(string(ContextKeyAPIKey), &service.APIKey{Group: &service.Group{ID: groupID}})
		c.Next()
	})
	r.Use(WithGroupBodyLimits(map[int64]int64{72: limit}, GroupModelAllowlist()))
	for _, path := range []string{"/v1/chat/completions", "/chat/completions", "/v1/responses", "/responses"} {
		r.POST(path, handler)
	}
	return r
}

type unreadGroupBody struct{ reads int }

func (b *unreadGroupBody) Read([]byte) (int, error) { b.reads++; return 0, io.EOF }
func (*unreadGroupBody) Close() error               { return nil }

func TestGroupBodyLimitRejectsKnownOversizeBeforeReading(t *testing.T) {
	const limit = 30 << 20
	r := groupBodyLimitRouter(72, limit, func(c *gin.Context) { t.Error("oversize request reached handler") })
	for _, path := range []string{"/v1/chat/completions", "/chat/completions", "/v1/responses", "/responses"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		body := &unreadGroupBody{}
		req.Body, req.ContentLength = body, limit+1
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusRequestEntityTooLarge, w.Code, path)
		require.Contains(t, w.Body.String(), "invalid_request_error")
		require.NotContains(t, w.Body.String(), "model_not_found")
		require.Zero(t, body.reads, path)
	}
}

func TestGroupBodyLimitAcceptsExact30MiB(t *testing.T) {
	const limit = 30 << 20
	payload := bytes.Repeat([]byte("x"), limit)
	called := false
	r := groupBodyLimitRouter(72, limit, func(c *gin.Context) {
		called = true
		body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
		require.NoError(t, err)
		require.Equal(t, payload, body)
		c.Status(http.StatusNoContent)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(payload)))
	require.Equal(t, http.StatusNoContent, w.Code)
	require.True(t, called)
}

func TestGroupBodyLimitUnknownLengthAndOtherGroup(t *testing.T) {
	for _, groupID := range []int64{72, 73} {
		called := false
		r := groupBodyLimitRouter(groupID, 128, func(c *gin.Context) { called = true; c.Status(http.StatusNoContent) })
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(strings.Repeat("x", 129)))
		req.ContentLength = -1
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if groupID == 72 {
			require.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
			require.False(t, called)
		} else {
			require.Equal(t, http.StatusNoContent, w.Code)
			require.True(t, called)
		}
	}
}

func TestGroupBodyLimitRejectsDecompressionBypass(t *testing.T) {
	payload := bytes.Repeat([]byte("x"), 512)
	for _, encoding := range []string{"gzip", "deflate", "zstd"} {
		t.Run(encoding, func(t *testing.T) {
			var compressed bytes.Buffer
			switch encoding {
			case "gzip":
				w := gzip.NewWriter(&compressed)
				_, err := w.Write(payload)
				require.NoError(t, err)
				require.NoError(t, w.Close())
			case "deflate":
				w := zlib.NewWriter(&compressed)
				_, err := w.Write(payload)
				require.NoError(t, err)
				require.NoError(t, w.Close())
			case "zstd":
				w, err := zstd.NewWriter(&compressed)
				require.NoError(t, err)
				_, err = w.Write(payload)
				require.NoError(t, err)
				require.NoError(t, w.Close())
			}
			require.Less(t, compressed.Len(), 128)
			r := groupBodyLimitRouter(72, 128, func(c *gin.Context) { t.Error("decompressed oversize request reached handler") })
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", &compressed)
			req.Header.Set("Content-Encoding", encoding)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
		})
	}
}

func TestGroupBodyLimitAlsoBoundsJSONNormalization(t *testing.T) {
	r := groupBodyLimitRouter(72, 12, func(c *gin.Context) {
		_, err := httputil.ReadLenientJSONRequestBodyWithPrealloc(c.Request, 256<<20)
		var maxErr *http.MaxBytesError
		require.True(t, errors.As(err, &maxErr))
		require.EqualValues(t, 12, maxErr.Limit)
		c.Status(http.StatusRequestEntityTooLarge)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader("{\"x\":\"\x00\x00\"}")))
	require.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
}
