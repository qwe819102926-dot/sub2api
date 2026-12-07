package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtractOpenAIUsage_DeepSeekCache(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra string
		want  int
	}{
		{"native", `,"prompt_cache_hit_tokens":800,"prompt_cache_miss_tokens":400`, 800},
		{"other details", `,"prompt_cache_hit_tokens":800,"prompt_tokens_details":{"audio_tokens":10}`, 800},
		{"standard wins", `,"prompt_cache_hit_tokens":800,"prompt_tokens_details":{"cached_tokens":600}`, 600},
		{"explicit standard zero wins", `,"prompt_cache_hit_tokens":800,"prompt_tokens_details":{"cached_tokens":0}`, 0},
		{"negative native ignored", `,"prompt_cache_hit_tokens":-8`, 0},
		{"no cache reported", ``, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := `{"usage":{"prompt_tokens":1200,"completion_tokens":30,"total_tokens":1230` + tc.extra + `}}`
			usage, ok := extractOpenAIUsageFromJSONBytes([]byte(payload))
			require.True(t, ok)
			require.Equal(t, 1200, usage.InputTokens)
			require.Equal(t, 30, usage.OutputTokens)
			require.Equal(t, tc.want, usage.CacheReadInputTokens)
			stream := extractCCStreamUsage(payload)
			require.NotNil(t, stream)
			require.Equal(t, usage, *stream)
		})
	}
}
