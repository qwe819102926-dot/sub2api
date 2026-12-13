package repository

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

func (r *usageLogRepository) GetUpstreamAccountUsage(ctx context.Context, filters UsageLogFilters) ([]usagestats.UpstreamAccountUsage, error) {
	where, args := usageStatsWhere(filters)
	query := fmt.Sprintf(`
		WITH account_usage AS (
			SELECT
				account_id,
				COUNT(*) AS requests,
				COALESCE(SUM(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens), 0) AS total_tokens,
				COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0) AS account_cost
			FROM usage_logs
			%s
			GROUP BY account_id
		)
		SELECT usage.account_id, COALESCE(accounts.name, ''),
			COALESCE(accounts.credentials->>'base_url', ''),
			usage.requests, usage.total_tokens, usage.account_cost
		FROM account_usage AS usage
		LEFT JOIN accounts ON accounts.id = usage.account_id
		ORDER BY usage.requests DESC, usage.account_id
	`, where)
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	results := make([]usagestats.UpstreamAccountUsage, 0)
	for rows.Next() {
		var result usagestats.UpstreamAccountUsage
		if err := rows.Scan(&result.AccountID, &result.AccountName, &result.BaseURL, &result.Requests, &result.TotalTokens, &result.AccountCost); err != nil {
			return nil, err
		}
		result.BaseURL = normalizeUsageBaseURL(result.BaseURL)
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// normalizeUsageBaseURL removes URL credentials, query and fragment and normalizes
// the origin and trailing slash while preserving the case of the path.
func normalizeUsageBaseURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	isDefaultPort := (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443")
	switch {
	case port != "" && !isDefaultPort:
		host = net.JoinHostPort(host, port)
	case strings.Contains(host, ":"):
		host = "[" + host + "]"
	}
	return u.Scheme + "://" + host + strings.TrimRight(u.EscapedPath(), "/")
}
