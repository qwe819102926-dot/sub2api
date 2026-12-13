package usagestats

// UpstreamAccountUsage describes recorded request usage and the account's current Base URL.
type UpstreamAccountUsage struct {
	AccountID   int64   `json:"account_id"`
	AccountName string  `json:"account_name"`
	BaseURL     string  `json:"base_url"`
	Requests    int64   `json:"requests"`
	TotalTokens int64   `json:"total_tokens"`
	AccountCost float64 `json:"account_cost"`
}
