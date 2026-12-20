//go:build unit

package handler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type tokenRouterFailoverUpstream struct {
	service.HTTPUpstream
	status  int
	errBody string
	calls   []int64
	bodies  [][]byte
}

func (u *tokenRouterFailoverUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.calls = append(u.calls, accountID)
	u.bodies = append(u.bodies, body)
	status := http.StatusOK
	contentType := "application/json"
	response := `{"id":"backup","model":"codearts-model","choices":[{"message":{"role":"assistant","content":"backup answer"}}]}`
	if len(u.calls) == 1 {
		status, response = u.status, u.errBody
	} else if gjson.GetBytes(body, "stream").Bool() {
		contentType = "text/event-stream"
		response = "data: {\"id\":\"backup\",\"model\":\"codearts-model\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"backup answer\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {contentType}},
		Body:       io.NopCloser(strings.NewReader(response)),
	}, nil
}

func TestDeepSeekTokenRouterChatFailover(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const model = "deepseek-v4.1-flash"
	const forbidden = "<html><h1>403 Forbidden</h1></html>"
	const rateLimited = `{"error":{"message":"Too many requests. Try again later."}}`
	const overload = `{"error":{"type":"ServiceUnavailable","message":"gateway overloaded: cache-aware admission is unavailable (request id: test)"}}`
	newAccount := func(id int64, host, mappedModel string) service.Account {
		account := bodyLimitTestAccount(id, int(id), "https://"+host+"/v1")
		account.Platform = service.PlatformDeepseek
		account.Credentials["model_mapping"] = map[string]any{model: mappedModel}
		return account
	}
	first := newAccount(1, deepSeekTokenRouterHost, "tokenrouter-model")
	first.Credentials["pool_mode"] = true
	first.Credentials["pool_mode_retry_status_codes"] = []any{http.StatusForbidden, http.StatusServiceUnavailable}
	sameProvider := newAccount(2, "API.TOKENROUTER.COM.:443", "tokenrouter-model")
	otherProvider := newAccount(3, "other.example", "other-model")
	codeArts := newAccount(4, deepSeekCodeArtsHost, "codearts-model")
	outsideGroup := newAccount(5, deepSeekCodeArtsHost, "codearts-model")
	outsideGroup.GroupIDs = []int64{9999}

	for _, tt := range []struct {
		name     string
		status   int
		body     string
		group    string
		accounts []service.Account
		calls    []int64
		code     int
	}{
		{"rate limit skips same relay", http.StatusTooManyRequests, rateLimited, deepSeekTokenRouterGroup,
			[]service.Account{first, sameProvider, otherProvider, codeArts}, []int64{1, 4}, http.StatusOK},
		{"forbidden skips same relay", http.StatusForbidden, forbidden, deepSeekTokenRouterGroup,
			[]service.Account{first, sameProvider, otherProvider, codeArts}, []int64{1, 4}, http.StatusOK},
		{"overload skips same relay", http.StatusServiceUnavailable, overload, deepSeekTokenRouterGroup,
			[]service.Account{first, sameProvider, otherProvider, codeArts}, []int64{1, 4}, http.StatusOK},
		{"no eligible CodeArts", http.StatusForbidden, forbidden, deepSeekTokenRouterGroup,
			[]service.Account{first, sameProvider, otherProvider, outsideGroup}, []int64{1}, http.StatusBadGateway},
		{"other group keeps its retry policy", http.StatusForbidden, forbidden, "other group",
			[]service.Account{first, sameProvider, codeArts}, []int64{1, 1}, http.StatusOK},
		{"all 503 skips same relay", http.StatusServiceUnavailable, `{"error":{"message":"Maintenance in progress"}}`, deepSeekTokenRouterGroup,
			[]service.Account{first, sameProvider, codeArts}, []int64{1, 4}, http.StatusOK},
	} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", tt.name, stream), func(t *testing.T) {
				upstream := &tokenRouterFailoverUpstream{status: tt.status, errBody: tt.body}
				h := newOpenAIResponsesFailoverTestHandler(t, upstream, tt.accounts...)
				h.maxAccountSwitches = 1
				c, rec := newOpenAIResponsesFailoverTestContext(t, context.Background())
				payload := fmt.Sprintf(`{"model":%q,"stream":%t,"messages":[{"role":"user","content":"hello"}]}`, model, stream)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(payload))
				c.Request.Header.Set("Content-Type", "application/json")
				apiKey, _ := middleware2.GetAPIKeyFromContext(c)
				apiKey.Group.Platform = service.PlatformDeepseek
				apiKey.Group.Name = tt.group
				h.ChatCompletions(c)

				require.Equal(t, tt.calls, upstream.calls)
				require.Equal(t, tt.code, rec.Code, rec.Body.String())
				if tt.code != http.StatusOK {
					return
				}
				if tt.calls[1] == codeArts.ID {
					require.Equal(t, "tokenrouter-model", gjson.GetBytes(upstream.bodies[0], "model").String())
					require.Equal(t, "codearts-model", gjson.GetBytes(upstream.bodies[1], "model").String())
					require.Equal(t, stream, gjson.GetBytes(upstream.bodies[1], "stream").Bool())
					require.Equal(t, "hello", gjson.GetBytes(upstream.bodies[1], "messages.0.content").String())
				}
				require.Contains(t, rec.Body.String(), "backup answer")
				if stream {
					require.Contains(t, rec.Header().Get("Content-Type"), "text/event-stream")
					require.Contains(t, rec.Body.String(), "data: [DONE]")
				}
			})
		}
	}
}
