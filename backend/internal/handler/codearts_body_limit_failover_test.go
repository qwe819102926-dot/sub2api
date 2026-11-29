//go:build unit

package handler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type codeArtsBodyFailoverUpstream struct {
	service.HTTPUpstream
	hits      []int64
	bodies    [][]byte
	errorBody string
}

func (u *codeArtsBodyFailoverUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	u.hits = append(u.hits, accountID)
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.bodies = append(u.bodies, body)
	status, response := http.StatusRequestEntityTooLarge, `{"error":{"message":"Request payload is too large"}}`
	if accountID == 2244 {
		status, response = http.StatusBadRequest, u.errorBody
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response))}, nil
}

func TestCodeArtsBodyFailoverStaysInOriginalGroup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, errorBody := range []string{
		`{"error":{"code":"codearts_invalid_input","message":"CodeArts 请求约 10.6 MiB，超过上游 10 MiB 上限；请压缩上下文或新建会话后重试"}}`,
		`{"error":{"code":"codearts_parameter_rejected","message":"上游返回（InferHub.001001005.400）：The request param is invalid, Please check it"}}`,
	} {
		for _, endpoint := range []string{"chat", "responses", "messages"} {
			for _, allowFallback := range []bool{true, false} {
				name := endpoint + "/" + errorBody
				if allowFallback {
					name += "/with_fallback"
				} else {
					name += "/exhausted"
				}
				t.Run(name, func(t *testing.T) {
					accounts := []service.Account{
						bodyLimitTestAccount(2244, 0, "https://codearts.aitokey.asia"),
						bodyLimitTestAccount(2245, 1, "https://other-group.example"),
						bodyLimitTestAccount(2246, 2, "https://disabled.example"),
						bodyLimitTestAccount(2247, 3, "https://CODEARTS.aitokey.asia/v1/"),
					}
					accounts[1].GroupIDs = []int64{9999}
					accounts[2].Schedulable = false
					if allowFallback {
						accounts = append(accounts, bodyLimitTestAccount(2248, 4, "https://same-group.example"))
					}
					for i := range accounts {
						accounts[i].Platform = service.PlatformDeepseek
						accounts[i].Extra["openai_responses_supported"] = false
					}
					upstream := &codeArtsBodyFailoverUpstream{errorBody: errorBody}
					// This fixture intentionally uses simple mode's broad pool. The
					// request-local group guard must still reject account 2245.
					h := newOpenAIResponsesFailoverTestHandler(t, upstream, accounts...)
					h.maxAccountSwitches = 1
					c, rec := newOpenAIResponsesFailoverTestContext(t, context.Background())
					key, _ := c.Get(string(middleware2.ContextKeyAPIKey))
					key.(*service.APIKey).Group.Platform = service.PlatformDeepseek
					content := strings.Repeat("x", 10<<20)
					body := `{"model":"deepseek-v4.1-flash","stream":false,"max_tokens":16,"messages":[{"role":"user","content":"` + content + `"}]}`
					path := "/v1/chat/completions"
					if endpoint == "responses" {
						path = "/v1/responses"
						body = `{"model":"deepseek-v4.1-flash","stream":false,"input":"` + content + `"}`
					} else if endpoint == "messages" {
						path = "/v1/messages"
					}
					c.Request = httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
					c.Request.Header.Set("Content-Type", "application/json")
					switch endpoint {
					case "chat":
						h.ChatCompletions(c)
					case "responses":
						h.Responses(c)
					case "messages":
						h.Messages(c)
					}
					expected := []int64{2244}
					if allowFallback {
						expected = append(expected, 2248)
					}
					require.Equal(t, expected, upstream.hits, rec.Body.String())
					if allowFallback {
						require.JSONEq(t, string(upstream.bodies[0]), string(upstream.bodies[1]))
					}
					require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
				})
			}
		}
	}
}

func TestBodyFailoverGroupGuardRejectsMissingMembershipAndDisabledAccounts(t *testing.T) {
	groupID := int64(3131)
	state := make(openAIRequestBodyFailoverState)
	first := bodyLimitTestAccount(2244, 0, "https://codearts.aitokey.asia")
	first.Platform = service.PlatformDeepseek
	state.record(&first, bodyLimitFailoverTestError())
	for _, tt := range []struct {
		name        string
		groups      []int64
		schedulable bool
	}{
		{"other_group", []int64{9999}, true}, {"missing_group", nil, true}, {"disabled", []int64{3131}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := bodyLimitTestAccount(2248, 1, "https://other.example")
			a.GroupIDs, a.Schedulable = tt.groups, tt.schedulable
			released := 0
			selection := &service.AccountSelectionResult{Account: &a, ReleaseFunc: func() { released++ }}
			excluded := make(map[int64]struct{})
			require.True(t, state.skip(selection, excluded, &groupID))
			require.Equal(t, 1, released)
			require.Contains(t, excluded, a.ID)
		})
	}
	a := bodyLimitTestAccount(2248, 1, "https://other.example")
	a.GroupIDs = nil
	a.AccountGroups = []service.AccountGroup{{AccountID: a.ID, GroupID: groupID}}
	require.False(t, state.skip(&service.AccountSelectionResult{Account: &a}, make(map[int64]struct{}), &groupID))
}
