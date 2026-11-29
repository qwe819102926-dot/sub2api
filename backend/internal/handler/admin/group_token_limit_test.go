package admin

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupTokenLimit_ParsesIntegersAndUnlimited(t *testing.T) {
	for _, raw := range []string{`1000000`, `"1000000"`} {
		var limit optionalTokenLimitField
		require.NoError(t, json.Unmarshal([]byte(raw), &limit))
		require.Equal(t, int64(1000000), *limit.ToServiceInput())
	}
	for _, raw := range []string{`null`, `""`, `"  "`} {
		var limit optionalTokenLimitField
		require.NoError(t, json.Unmarshal([]byte(raw), &limit))
		require.Equal(t, int64(-1), *limit.ToServiceInput())
	}
	require.Nil(t, (optionalTokenLimitField{}).ToServiceInput())
	var update UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"daily_token_limit":null,"weekly_token_limit":0,"monthly_token_limit":123}`), &update))
	require.Equal(t, int64(-1), *update.DailyTokenLimit.ToServiceInput())
	require.Zero(t, *update.WeeklyTokenLimit.ToServiceInput())
	require.Equal(t, int64(123), *update.MonthlyTokenLimit.ToServiceInput())
}

func TestGroupTokenLimit_RejectsInvalidNumbers(t *testing.T) {
	for _, raw := range []string{`-1`, `1.5`, `"NaN"`, `"Infinity"`, `9007199254740992`, `9223372036854775808`, `true`, `{}`, `[]`} {
		t.Run(raw, func(t *testing.T) {
			var limit optionalTokenLimitField
			require.Error(t, json.Unmarshal([]byte(raw), &limit))
		})
	}
}
