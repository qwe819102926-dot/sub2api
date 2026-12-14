package service

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

const deepSeekChannelFailoverReason = GatewayFailureReason("deepseek_channel_verification")
const deepSeekChannelExclusionTTL = 30 * time.Minute

var deepSeekChannelCodePrefix = regexp.MustCompile(`^\s*\{\s*"code"\s*:\s*(11128|"11128")\s*[,}]`)

type gatewayUserIDContextKey struct{}

func WithGatewayUserID(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, gatewayUserIDContextKey{}, userID)
}

type UserAccountExclusionCache interface {
	ExcludeUserAccount(ctx context.Context, userID, accountID int64, ttl time.Duration) error
	ListUserExcludedAccounts(ctx context.Context, userID int64) ([]int64, error)
}

func isDeepSeekChannelVerificationError(account *Account, status int, body []byte) bool {
	if account == nil || account.Platform != PlatformDeepseek || status != http.StatusBadRequest {
		return false
	}
	enabled, _ := account.Extra["deepseek_channel_failover_enabled"].(bool)
	if !enabled || !gjson.ValidBytes(body) {
		return false
	}
	if gjson.GetBytes(body, "code").String() == "11128" || gjson.GetBytes(body, "error.code").String() == "11128" {
		return true
	}
	// The relay can truncate the embedded JSON after the leading upstream code.
	wrapped, ok := strings.CutPrefix(gjson.GetBytes(body, "error.message").String(), "upstream 400: ")
	return ok && ((gjson.Valid(wrapped) && gjson.Get(wrapped, "code").String() == "11128") || deepSeekChannelCodePrefix.MatchString(wrapped))
}

func (s *OpenAIGatewayService) excludeDeepSeekChannelForUser(ctx context.Context, accountID int64) {
	userID, _ := ctx.Value(gatewayUserIDContextKey{}).(int64)
	cache, ok := s.cache.(UserAccountExclusionCache)
	if userID <= 0 || !ok {
		return
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	if err := cache.ExcludeUserAccount(cacheCtx, userID, accountID, deepSeekChannelExclusionTTL); err != nil {
		slog.WarnContext(ctx, "deepseek_channel_user_exclusion_write_failed", "user_id", userID, "account_id", accountID, "error", err)
	}
}

func (s *OpenAIGatewayService) withUserAccountExclusions(ctx context.Context, excluded map[int64]struct{}) map[int64]struct{} {
	userID, _ := ctx.Value(gatewayUserIDContextKey{}).(int64)
	cache, ok := s.cache.(UserAccountExclusionCache)
	if userID <= 0 || !ok {
		return excluded
	}
	accounts, err := cache.ListUserExcludedAccounts(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "deepseek_channel_user_exclusion_read_failed", "user_id", userID, "error", err)
		return excluded
	}
	if len(accounts) == 0 {
		return excluded
	}
	result := make(map[int64]struct{}, len(accounts)+len(excluded))
	for id := range excluded {
		result[id] = struct{}{}
	}
	for _, id := range accounts {
		result[id] = struct{}{}
	}
	return result
}
