package service

import (
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"os"
	"testing"
)

func TestClaude56Pricing(t *testing.T) {
	raw, err := os.ReadFile("../../resources/model-pricing/model_prices_and_context_window.json")
	require.NoError(t, err)
	catalog := NewPricingService(&config.Config{}, nil)
	catalog.pricingData, err = catalog.parsePricingData(raw)
	require.NoError(t, err)
	stale := NewPricingService(&config.Config{}, nil)
	stale.pricingData = map[string]*LiteLLMModelPricing{"claude-opus-5": {InputCostPerToken: 99}, "claude-opus-5-5": {InputCostPerToken: 88}}
	for _, svc := range []*BillingService{NewBillingService(&config.Config{}, nil), NewBillingService(&config.Config{}, catalog), NewBillingService(&config.Config{}, stale)} {
		for model, input := range map[string]float64{
			"claude-opus-5-6": 4e-6, "anthropic/claude-opus-5.6": 4e-6, "claude-opus-5-6-high": 4e-6, "global.anthropic.claude-opus-5-6": 4e-6,
			"claude-sonnet-5-6": 2e-6, "claude-sonnet-5-6@20261221": 2e-6, "claude-sonnet-5-6-low": 2e-6,
		} {
			p, err := svc.GetModelPricing(model)
			require.NoError(t, err, model)
			require.InDelta(t, input, p.InputPricePerToken, 1e-12, model)
			require.InDelta(t, input*5, p.OutputPricePerToken, 1e-12, model)
			require.InDelta(t, input/20, p.CacheReadPricePerToken, 1e-12, model)
			require.InDelta(t, input*1.25, p.CacheCreation5mPrice, 1e-12, model)
			require.InDelta(t, input*2, p.CacheCreation1hPrice, 1e-12, model)
			require.Zero(t, p.LongContextInputThreshold, model)
		}
	}
	legacy, err := NewBillingService(&config.Config{}, stale).GetModelPricing("claude-opus-5")
	require.NoError(t, err)
	require.Equal(t, float64(99), legacy.InputPricePerToken)
}

func TestClaude56SettingsAndPayload(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		for _, bad := range []string{
			`{"temperature":0}`, `{"top_p":0.9}`, `{"top_k":1}`,
			`{"thinking":{"type":"enabled","budget_tokens":1024}}`, `{"thinking":{"type":"disabled"}}`,
			`{"thinking":{"type":"between_tools"}}`, `{"tool_choice":{"type":"any"}}`,
		} {
			require.Error(t, validateClaude56Request([]byte(bad), model), bad)
		}
		require.NoError(t, validateClaude56Request([]byte(`{"temperature":null,"top_p":null,"top_k":null,"thinking":{"type":"adaptive","budget_tokens":null},"tool_choice":{"type":"auto"}}`), model))
		body, _ := normalizeClaudeOAuthRequestBody([]byte(`{"messages":[{"role":"user","content":"hi"}]}`), model, claudeOAuthNormalizeOptions{})
		require.False(t, gjson.GetBytes(body, "temperature").Exists())
		p, err := createTestPayload(model, "")
		require.NoError(t, err)
		require.NotContains(t, p, "temperature")
		descriptor := newConfiguredCodexModelDescriptor(model)
		require.EqualValues(t, 1000000, descriptor.ContextWindow)
	}
	require.NoError(t, validateClaude56Request([]byte(`{"temperature":1}`), "claude-sonnet-4-6"))
}

func TestClaude56Bedrock(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		for _, region := range []string{"us-east-1", "eu-west-1", "ap-northeast-1"} {
			a := &Account{Credentials: map[string]any{"aws_region": region}}
			id, ok := ResolveBedrockModelID(a, model)
			require.True(t, ok)
			require.Equal(t, "global.anthropic."+model, id)
			explicit, ok := ResolveBedrockModelID(a, id)
			require.True(t, ok)
			require.Equal(t, id, explicit)
		}
		body := []byte(`{"messages":[{"role":"user","content":"hello"}],"thinking":{"type":"enabled","budget_tokens":2048},"output_config":{"effort":"xhigh","format":{"type":"json_schema","schema":{"type":"object"}}}}`)
		out, err := PrepareBedrockRequestBodyWithTokens(body, "global.anthropic."+model, nil, true)
		require.NoError(t, err)
		require.Equal(t, "adaptive", gjson.GetBytes(out, "thinking.type").String())
		require.False(t, gjson.GetBytes(out, "thinking.budget_tokens").Exists())
		require.Equal(t, "xhigh", gjson.GetBytes(out, "output_config.effort").String())
		require.False(t, gjson.GetBytes(out, "output_config.format").Exists())
		require.NoError(t, validateClaude56Request(out, model))
	}
}

func TestClaude56SignedHistoryAndTools(t *testing.T) {
	body := []byte(`{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"a","signature":"sig"},{"type":"redacted_thinking","data":"opaque"},{"type":"text","text":"answer"}]}]}`)
	require.JSONEq(t, string(body), string(FilterThinkingBlocks(body, "claude-sonnet-5-6")))
	invalid := []byte(`{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"a","signature":"sig"},{"type":"thinking","thinking":"b"},{"type":"text","text":"answer"}]}]}`)
	out := FilterThinkingBlocks(invalid, "claude-opus-5-6")
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(out, &parsed))
	require.Equal(t, "text", gjson.GetBytes(out, "messages.0.content.0.type").String())
	require.Len(t, gjson.GetBytes(out, "messages.0.content").Array(), 1)
	require.JSONEq(t, string(invalid), string(FilterThinkingBlocks(invalid, "deepseek-v4-pro")))
	header := "foo,fine-grained-tool-streaming-2025-05-14,bar"
	tool := []byte(`{"tools":[{"type":"computer_toolset_20260801"}]}`)
	require.Equal(t, "foo,bar", filterClaude56ToolsetBeta(header, tool, "claude-opus-5-6"))
	require.Equal(t, header, filterClaude56ToolsetBeta(header, tool, "claude-opus-4-6"))
}
