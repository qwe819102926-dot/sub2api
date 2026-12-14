//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type answerCheckPlanRepo struct {
	ScheduledTestPlanRepository
	claimed bool
	next    time.Time
}

func (r *answerCheckPlanRepo) ClaimAnswerRun(_ context.Context, _ *ScheduledTestPlan, _, next time.Time) (bool, error) {
	if r.claimed {
		return false, nil
	}
	r.claimed, r.next = true, next
	return true, nil
}

type answerCheckResultRepo struct {
	ScheduledTestResultRepository
	result *ScheduledTestResult
}

func (r *answerCheckResultRepo) Create(_ context.Context, result *ScheduledTestResult) (*ScheduledTestResult, error) {
	r.result = result
	return result, nil
}

func (*answerCheckResultRepo) PruneOldResults(context.Context, int64, int) error {
	return nil
}

func TestScheduledAnswerCheckRunnerUsesSelectedAccountAndStoresConclusion(t *testing.T) {
	accountID := int64(17)
	account := &Account{
		ID: accountID, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Concurrency: 1,
		Credentials: map[string]any{"access_token": "selected-account-test-token"},
	}
	accountRepo := &openAIAccountTestRepo{
		mockAccountRepoForGemini: mockAccountRepoForGemini{accountsByID: map[int64]*Account{accountID: account}},
	}
	reply := "21 颗仍不能保证。\n最终答案：29"
	sse := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"21 颗仍不能保证。\\n最终答案：29\"}\n\n" +
		"data: {\"type\":\"response.completed\"}\n\n"
	upstream := &queuedHTTPUpstream{responses: []*http.Response{newJSONResponse(http.StatusOK, sse)}}
	accountTest := &AccountTestService{accountRepo: accountRepo, httpUpstream: upstream}
	plans, results := &answerCheckPlanRepo{}, &answerCheckResultRepo{}
	runner := NewScheduledTestRunnerService(plans, NewScheduledTestService(plans, results, accountRepo), accountTest, nil, nil)
	plan := &ScheduledTestPlan{
		ID: 42, AccountID: accountID, ModelID: "gpt-5.4", MaxResults: 100,
		CronExpression: "*/10 * * * *", Prompt: "请解这道糖果题。", ExpectedAnswer: "21",
	}

	runner.runOnePlan(context.Background(), plan)
	runner.runOnePlan(context.Background(), plan)

	require.Len(t, upstream.requests, 1)
	request := upstream.requests[0]
	require.Equal(t, "Bearer selected-account-test-token", request.Header.Get("Authorization"))
	body, err := io.ReadAll(request.Body)
	require.NoError(t, err)
	require.Equal(t, plan.ModelID, gjson.GetBytes(body, "model").String())
	require.Equal(t, plan.Prompt+scheduledAnswerInstruction, gjson.GetBytes(body, "input.0.content.0.text").String())
	require.Zero(t, plans.next.Minute()%10)
	require.NotNil(t, results.result)
	require.Equal(t, plan.ID, results.result.PlanID)
	require.Equal(t, "success", results.result.Status)
	require.Equal(t, reply, results.result.ResponseText)
	require.Equal(t, "21", results.result.ExpectedAnswer)
	require.Equal(t, "29", results.result.ParsedAnswer)
}
