package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type dashboardConcurrencyProbe struct {
	count int
	err   error
}

func (p dashboardConcurrencyProbe) GetActiveRequestCount(ctx context.Context) (int, error) {
	if _, ok := ctx.Deadline(); !ok {
		return 0, errors.New("missing deadline")
	}
	return p.count, p.err
}

func TestDashboardHandler_GetRealtimeMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, count := range []int{0, 42} {
		h := &DashboardHandler{concurrencyReader: dashboardConcurrencyProbe{count: count}}
		router := gin.New()
		router.GET("/realtime", h.GetRealtimeMetrics)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/realtime", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		var body struct {
			Data struct {
				ActiveRequests int       `json:"active_requests"`
				CollectedAt    time.Time `json:"collected_at"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Equal(t, count, body.Data.ActiveRequests)
		require.False(t, body.Data.CollectedAt.IsZero())
	}
}

func TestDashboardHandler_GetRealtimeMetricsUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, reader := range []dashboardConcurrencyReader{nil, dashboardConcurrencyProbe{err: errors.New("redis down")}} {
		h := &DashboardHandler{concurrencyReader: reader}
		router := gin.New()
		router.GET("/realtime", h.GetRealtimeMetrics)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/realtime", nil))
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		require.NotContains(t, rec.Body.String(), "active_requests")
	}
}
