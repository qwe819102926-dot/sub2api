package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func TestGetUpstreamAccountUsageNormalizesConfiguredBaseURL(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)

	mock.ExpectQuery("(?s)FROM usage_logs WHERE group_id = \\$1 AND created_at >= \\$2 AND created_at < \\$3 GROUP BY account_id.*LEFT JOIN accounts").
		WithArgs(int64(7), start, end).
		WillReturnRows(sqlmock.NewRows([]string{"account_id", "name", "base_url", "requests", "total_tokens", "account_cost"}).
			AddRow(1, "A", " HTTPS://user:pass@API.example:443/Relay/?token=private#fragment ", 7, 20, 0.2).
			AddRow(2, "B", "https://api.example/Relay", 3, 12, 0.1).
			AddRow(3, "", "", 1, 8, 0.3))

	result, err := repo.GetUpstreamAccountUsage(context.Background(), usagestats.UsageLogFilters{
		GroupID: 7, StartTime: &start, EndTime: &end,
	})
	require.NoError(t, err)
	require.Equal(t, []usagestats.UpstreamAccountUsage{
		{AccountID: 1, AccountName: "A", BaseURL: "https://api.example/Relay", Requests: 7, TotalTokens: 20, AccountCost: 0.2},
		{AccountID: 2, AccountName: "B", BaseURL: "https://api.example/Relay", Requests: 3, TotalTokens: 12, AccountCost: 0.1},
		{AccountID: 3, Requests: 1, TotalTokens: 8, AccountCost: 0.3},
	}, result)
	require.NoError(t, mock.ExpectationsWereMet())
}
