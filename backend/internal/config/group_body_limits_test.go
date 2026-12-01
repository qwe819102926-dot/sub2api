package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseGroupBodyLimits(t *testing.T) {
	for _, raw := range []string{"72", "0=20", "72=0", "72=-1", "72=9999", "72=20,72=30", "72=20,", "a=20", "72=x"} {
		t.Run(raw, func(t *testing.T) {
			_, err := ParseGroupBodyLimits(raw, 100)
			require.Error(t, err)
		})
	}
	limits, err := ParseGroupBodyLimits(" 72 = 20 , 73 = 30 ", 100)
	require.NoError(t, err)
	require.Equal(t, map[int64]int64{72: 20, 73: 30}, limits)
	limits, err = ParseGroupBodyLimits("", 100)
	require.NoError(t, err)
	require.Empty(t, limits)
}

func TestLoadGroupBodyLimitsFromEnv(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("GATEWAY_GROUP_BODY_LIMITS", "72=31457280")
	cfg, err := Load()
	require.NoError(t, err)
	require.EqualValues(t, 30<<20, cfg.Gateway.GroupBodyLimitBytes[72])
}

func TestLoadInvalidGroupBodyLimits(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("GATEWAY_GROUP_BODY_LIMITS", "72=invalid")
	_, err := Load()
	require.ErrorContains(t, err, "gateway.group_body_limits")
}
