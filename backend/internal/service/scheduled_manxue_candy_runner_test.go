//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type manxuePlanTestRepo struct {
	ScheduledTestPlanRepository
	pausedPlan *ScheduledTestPlan
	manualRun  bool
}

func (r *manxuePlanTestRepo) GetCandyPlans(_ context.Context, ids []int64) ([]*ScheduledTestPlan, error) {
	if r.pausedPlan != nil && len(ids) == 1 && ids[0] == r.pausedPlan.ID {
		return []*ScheduledTestPlan{r.pausedPlan}, nil
	}
	return nil, nil
}

func (r *manxuePlanTestRepo) ClaimManxueRun(_ context.Context, plan *ScheduledTestPlan, _ time.Time, nextRunAt *time.Time) (int64, error) {
	if nextRunAt == nil {
		if r.manualRun {
			return 0, nil
		}
		r.manualRun = true
	}
	return plan.ID + 100, nil
}

type manxueResultTestRepo struct {
	ScheduledTestResultRepository
	tasks    map[int64]string
	finished map[int64]ScheduledTestResult
}

func (r *manxueResultTestRepo) SetManxueTask(_ context.Context, id int64, taskID string, _ time.Time) error {
	r.tasks[id] = taskID
	return nil
}

func (r *manxueResultTestRepo) FinishManxueRun(_ context.Context, result *ScheduledTestResult) (bool, error) {
	r.finished[result.ID] = *result
	return true, nil
}

func (*manxueResultTestRepo) PruneOldResults(context.Context, int64, int) error { return nil }

func TestScheduledManxueCandyKeepsUpstreamAccountsSeparate(t *testing.T) {
	const upstream = "https://relay.example.com/v1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			if r.URL.Path != "/api/v1/tests" || r.Header.Get("Idempotency-Key") == "" {
				t.Error("submission is missing the endpoint or idempotency key")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			var payload manxueCandyRequest
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode submission: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if payload.Benchmark != "candy" || payload.BaseURL != upstream || payload.Model != "upstream-model" {
				t.Error("submission did not use the selected upstream and mapped model")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			switch payload.APIKey {
			case "first-fake-key":
				_, _ = fmt.Fprint(w, `{"id":"task-one","status":"queued"}`)
			case "second-fake-key":
				_, _ = fmt.Fprint(w, `{"id":"task-two","status":"queued"}`)
			default:
				t.Error("submission did not use the selected account's API key")
			}
			return
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("polling unexpectedly included an authorization credential")
		}
		switch r.URL.Path {
		case "/api/v1/tests/task-one":
			_, _ = fmt.Fprint(w, `{"status":"succeeded","candy":{"status":"passed","answer":"21","duration_ms":1200}}`)
		case "/api/v1/tests/task-two":
			_, _ = fmt.Fprint(w, `{"status":"succeeded","candy":{"status":"incorrect","answer":"29 (second-fake-key)","duration_ms":1300}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	account := func(id int64, key string, accountType string) *Account {
		return &Account{
			ID: id, Platform: PlatformOpenAI, Type: accountType,
			Credentials: map[string]any{
				"base_url": upstream, "api_key": key,
				"model_mapping": map[string]any{"selected-model": "upstream-model"},
			},
		}
	}
	accounts := &mockAccountRepoForGemini{accountsByID: map[int64]*Account{
		1: account(1, "first-fake-key", AccountTypeUpstream),
		2: account(2, "second-fake-key", AccountTypeAPIKey),
	}}
	plans := &manxuePlanTestRepo{}
	results := &manxueResultTestRepo{tasks: map[int64]string{}, finished: map[int64]ScheduledTestResult{}}
	runner := NewScheduledTestRunnerService(plans, NewScheduledTestService(plans, results, accounts), nil, nil, nil)
	runner.manxue.testsURL = server.URL + "/api/v1/tests"
	ctx := context.Background()

	for _, id := range []int64{1, 2} {
		plan := &ScheduledTestPlan{ID: id + 20, AccountID: id, ModelID: "selected-model", CronExpression: "*/10 * * * *", ManxueCandy: true}
		runID := plan.ID + 100
		if id == 1 {
			plan.Enabled = true
			runner.runOnePlan(ctx, plan)
		} else {
			plans.pausedPlan = plan
			manualID, err := runner.RunCandyPlan(ctx, plan.ID)
			require.NoError(t, err)
			require.Equal(t, runID, manualID)
			require.True(t, plans.manualRun, "the claim must preserve the schedule")
			_, err = runner.RunCandyPlan(ctx, plan.ID)
			require.ErrorContains(t, err, "a test is already running")
		}
		require.NotEmpty(t, results.tasks[runID])
		runner.pollManxueRun(ctx, ScheduledManxueRun{
			ID: runID, PlanID: plan.ID, AccountID: id, TaskID: results.tasks[runID], StartedAt: time.Now(),
		})
	}

	require.Equal(t, "task-one", results.tasks[121])
	require.Equal(t, "task-two", results.tasks[122])
	require.Equal(t, "correct", results.finished[121].Status)
	require.Equal(t, "21", results.finished[121].ResponseText)
	require.EqualValues(t, 1200, results.finished[121].LatencyMs)
	require.Equal(t, "incorrect", results.finished[122].Status)
	require.Equal(t, "29 ([redacted])", results.finished[122].ResponseText)
}

func TestManxueCandyRejectsOAuthAndPrivateUpstreamURL(t *testing.T) {
	_, err := buildManxueCandyRequest(&Account{Type: AccountTypeOAuth}, "model")
	require.ErrorContains(t, err, "API Key or upstream account")
	credentials := map[string]any{"api_key": "fake-key", "base_url": "https://127.0.0.1/v1"}
	_, err = buildManxueCandyRequest(&Account{Type: AccountTypeUpstream, Credentials: credentials}, "model")
	require.ErrorContains(t, err, "public HTTPS")
}

func TestManxueCandyDoesNotFollowRedirectWithCredentials(t *testing.T) {
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
		if r.URL.Path == "/unexpected" {
			t.Error("redirect was followed")
		}
	}))
	defer first.Close()
	client := newManxueCandyClient()
	client.testsURL = first.URL + "/api/v1/tests"
	_, err := client.submit(context.Background(), manxueCandyRequest{APIKey: "fake-key"})
	require.ErrorContains(t, err, "307")
}
