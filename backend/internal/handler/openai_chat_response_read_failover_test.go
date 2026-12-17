//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type chatResponseReadFailoverUpstream struct {
	service.HTTPUpstream
	accounts  []int64
	bodies    []string
	interrupt func()
}

func (u *chatResponseReadFailoverUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	u.accounts = append(u.accounts, accountID)
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.bodies = append(u.bodies, string(body))
	var response io.Reader = strings.NewReader(`{"id":"backup","model":"deepseek-v4.1-flash","choices":[{"message":{"role":"assistant","content":"ok"}}]}`)
	if len(u.accounts) == 1 {
		if u.interrupt != nil {
			u.interrupt()
		}
		response = io.MultiReader(strings.NewReader(`{"id":"truncated"`), iotest.ErrReader(io.ErrUnexpectedEOF))
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(response),
	}, nil
}

func TestChatResponseReadFailoverSkipsAccountsOnFailedUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const payload = `{"model":"deepseek-v4.1-flash","stream":false,"messages":[{"role":"user","content":"hello"}]}`
	first := bodyLimitTestAccount(1, 0, "https://api.tokenrouter.example")
	sameHost := bodyLimitTestAccount(2, 1, "https://API.TokenRouter.Example.:443/alternate/v1/")
	backup := bodyLimitTestAccount(3, 2, "https://backup.example")
	first.Platform, sameHost.Platform, backup.Platform = service.PlatformDeepseek, service.PlatformDeepseek, service.PlatformDeepseek

	for _, tt := range []struct {
		name      string
		accounts  []service.Account
		cancel    bool
		wantCalls []int64
		wantCode  int
	}{
		{"different upstream", []service.Account{first, sameHost, backup}, false, []int64{1, 3}, http.StatusOK},
		{"only same upstream", []service.Account{first, sameHost}, false, []int64{1}, http.StatusBadGateway},
		{"client gone", []service.Account{first, sameHost, backup}, true, []int64{1}, statusClientClosedRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			upstream := &chatResponseReadFailoverUpstream{}
			if tt.cancel {
				upstream.interrupt = cancel
			}
			h := newOpenAIResponsesFailoverTestHandler(t, upstream, tt.accounts...)
			h.maxAccountSwitches = 1
			c, rec := newOpenAIResponsesFailoverTestContext(t, ctx)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(payload)).WithContext(ctx)
			c.Request.Header.Set("Content-Type", "application/json")
			apiKey, _ := middleware2.GetAPIKeyFromContext(c)
			apiKey.Group.Platform = service.PlatformDeepseek
			h.ChatCompletions(c)

			require.Equal(t, tt.wantCalls, upstream.accounts)
			for _, body := range upstream.bodies {
				require.JSONEq(t, payload, body)
			}
			require.Equal(t, tt.wantCode, c.Writer.Status(), rec.Body.String())
			require.NotContains(t, rec.Body.String(), "truncated")
			if tt.wantCode == http.StatusOK {
				require.Contains(t, rec.Body.String(), `"id":"backup"`)
			}
		})
	}
}
