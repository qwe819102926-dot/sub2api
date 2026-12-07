package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChatUsage_DeepSeekCacheNormalization(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra string
		want  int
	}{
		{"native", `,"prompt_cache_hit_tokens":800,"prompt_cache_miss_tokens":400`, 800},
		{"native with other details", `,"prompt_cache_hit_tokens":800,"prompt_tokens_details":{"audio_tokens":10}`, 800},
		{"standard wins", `,"prompt_cache_hit_tokens":800,"prompt_tokens_details":{"cached_tokens":600}`, 600},
		{"explicit standard zero wins", `,"prompt_cache_hit_tokens":800,"prompt_tokens_details":{"cached_tokens":0}`, 0},
		{"negative native ignored", `,"prompt_cache_hit_tokens":-8`, 0},
		{"no cache reported", ``, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var usage ChatUsage
			require.NoError(t, json.Unmarshal([]byte(`{"prompt_tokens":1200,"completion_tokens":30,"total_tokens":1230`+tc.extra+`}`), &usage))
			responses := ChatUsageToResponsesUsage(&usage)
			require.Equal(t, 1200, responses.InputTokens)
			require.Equal(t, 1230, responses.TotalTokens)
			cached := 0
			if responses.InputTokensDetails != nil {
				cached = responses.InputTokensDetails.CachedTokens
			}
			require.Equal(t, tc.want, cached)
			anthropic := chatUsageToAnthropicUsage(&usage)
			require.Equal(t, tc.want, anthropic.CacheReadInputTokens)
			require.Equal(t, 1200-tc.want, anthropic.InputTokens)
			if tc.name == "native with other details" {
				require.Equal(t, 10, usage.PromptTokensDetails.AudioTokens)
			}
		})
	}
}
