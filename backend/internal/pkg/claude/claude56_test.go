package claude

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestClaude56Identity(t *testing.T) {
	for _, m := range []string{"opus", "sonnet"} {
		id := "claude-" + m + "-5-6"
		for _, alias := range []string{id, "anthropic/claude-" + m + "-5.6", "global.anthropic." + id, id + "@20261221", id + "-20261221", id + "-thinking"} {
			require.Equal(t, id, Claude56ModelID(alias), alias)
			require.Equal(t, []string{"low", "medium", "high", "xhigh", "max"}, EffortLevelsForModel(alias), alias)
		}
	}
	for _, bad := range []string{"claude-opus-5-60", "claude-opus-5-6-preview", "claude-sonnet-5-6@latest"} {
		require.Empty(t, Claude56ModelID(bad))
	}
}
