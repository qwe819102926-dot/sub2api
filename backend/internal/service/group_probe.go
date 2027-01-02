package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/lmfpd"
)

const (
	GroupProbeCandy       = "candy"
	GroupProbeFingerprint = "fingerprint"
)

type GroupProbeConfig struct {
	GroupID         int64               `json:"group_id"`
	ProbeType       string              `json:"probe_type"`
	Enabled         bool                `json:"enabled"`
	IntervalSeconds int                 `json:"interval_seconds"`
	ModelID         string              `json:"model_id"`
	LastRunAt       *time.Time          `json:"last_run_at"`
	NextRunAt       *time.Time          `json:"next_run_at"`
	LastStatus      string              `json:"last_status"`
	LastAccountID   *int64              `json:"last_account_id"`
	LastAccountName string              `json:"last_account_name"`
	LastSummary     string              `json:"last_summary"`
	LastError       string              `json:"last_error"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
	RecentResults   []*GroupProbeResult `json:"recent_results,omitempty"`
}

type GroupProbeResult struct {
	ID           int64     `json:"id"`
	GroupID      int64     `json:"group_id"`
	ProbeType    string    `json:"probe_type"`
	AccountID    *int64    `json:"account_id"`
	AccountName  string    `json:"account_name"`
	ModelID      string    `json:"model_id"`
	Status       string    `json:"status"`
	Summary      string    `json:"summary"`
	Prediction   string    `json:"prediction"`
	Probability  *float64  `json:"probability"`
	ResponseText string    `json:"response_text"`
	ErrorMessage string    `json:"error_message"`
	LatencyMs    int64     `json:"latency_ms"`
	StartedAt    time.Time `json:"started_at"`
	FinishedAt   time.Time `json:"finished_at"`
	CreatedAt    time.Time `json:"created_at"`
}

type GroupProbeRepository interface {
	ListConfigs(ctx context.Context) ([]*GroupProbeConfig, error)
	ListByGroup(ctx context.Context, groupID int64) ([]*GroupProbeConfig, error)
	GetConfig(ctx context.Context, groupID int64, probeType string) (*GroupProbeConfig, error)
	UpsertConfig(ctx context.Context, config *GroupProbeConfig) (*GroupProbeConfig, error)
	SaveResult(ctx context.Context, result *GroupProbeResult) error
	ListResults(ctx context.Context, groupID int64, probeType string, limit int) ([]*GroupProbeResult, error)
}

type GroupProbeService struct {
	repo        GroupProbeRepository
	groupRepo   GroupRepository
	accountRepo AccountRepository
	accountTest *AccountTestService
	loadOnce    sync.Once
	detector    *lmfpd.Detector
	detectorErr error
}

func NewGroupProbeService(repo GroupProbeRepository, groupRepo GroupRepository, accountRepo AccountRepository, accountTest *AccountTestService) *GroupProbeService {
	svc := &GroupProbeService{repo: repo, groupRepo: groupRepo, accountRepo: accountRepo, accountTest: accountTest}
	// The worker is deliberately lightweight: it only wakes once per minute and
	// executes configurations whose next_run_at has elapsed.
	svc.StartRunner()
	return svc
}

func validGroupProbeType(value string) bool {
	return value == GroupProbeCandy || value == GroupProbeFingerprint
}

func (s *GroupProbeService) ListConfigs(ctx context.Context, groupID int64) ([]*GroupProbeConfig, error) {
	if s == nil || s.repo == nil {
		return nil, errors.New("group probe service is not configured")
	}
	configs, err := s.repo.ListByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	byType := make(map[string]*GroupProbeConfig, len(configs))
	for _, config := range configs {
		byType[config.ProbeType] = config
	}
	for _, probeType := range []string{GroupProbeCandy, GroupProbeFingerprint} {
		if _, ok := byType[probeType]; !ok {
			byType[probeType] = &GroupProbeConfig{GroupID: groupID, ProbeType: probeType, IntervalSeconds: 1800}
		}
	}
	// Keep the list response useful even for configurations created before the
	// result summary was persisted. The latest result is the authoritative
	// source for the account that was actually hit.
	for _, config := range byType {
		latest, resultErr := s.repo.ListResults(ctx, groupID, config.ProbeType, 5)
		if resultErr != nil {
			return nil, resultErr
		}
		if len(latest) == 0 {
			continue
		}
		config.RecentResults = make([]*GroupProbeResult, 0, len(latest))
		for _, item := range latest {
			preview := *item
			preview.ResponseText = ""
			config.RecentResults = append(config.RecentResults, &preview)
		}
		result := latest[0]
		finishedAt := result.FinishedAt
		config.LastRunAt = &finishedAt
		config.LastStatus = result.Status
		config.LastAccountID = result.AccountID
		config.LastAccountName = result.AccountName
		config.LastSummary = result.Summary
		config.LastError = result.ErrorMessage
	}
	return []*GroupProbeConfig{byType[GroupProbeCandy], byType[GroupProbeFingerprint]}, nil
}

func (s *GroupProbeService) Configure(ctx context.Context, groupID int64, probeType string, enabled bool, intervalSeconds int, modelID string) (*GroupProbeConfig, error) {
	if !validGroupProbeType(probeType) {
		return nil, errors.New("probe_type must be candy or fingerprint")
	}
	if intervalSeconds == 0 {
		intervalSeconds = 1800
	}
	if intervalSeconds < 60 || intervalSeconds > 86400 {
		return nil, errors.New("interval_seconds must be between 60 and 86400")
	}
	if _, err := s.groupRepo.GetByIDLite(ctx, groupID); err != nil {
		return nil, fmt.Errorf("group not found: %w", err)
	}
	current, err := s.repo.GetConfig(ctx, groupID, probeType)
	if err != nil && !isNotFoundError(err) {
		return nil, err
	}
	if current == nil || isNotFoundError(err) {
		current = &GroupProbeConfig{GroupID: groupID, ProbeType: probeType}
	}
	current.Enabled, current.IntervalSeconds, current.ModelID = enabled, intervalSeconds, strings.TrimSpace(modelID)
	if enabled {
		next := time.Now().Add(time.Duration(intervalSeconds) * time.Second)
		current.NextRunAt = &next
	} else {
		current.NextRunAt = nil
	}
	return s.repo.UpsertConfig(ctx, current)
}

func (s *GroupProbeService) ListResults(ctx context.Context, groupID int64, probeType string, limit int) ([]*GroupProbeResult, error) {
	if !validGroupProbeType(probeType) {
		return nil, errors.New("invalid probe_type")
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.ListResults(ctx, groupID, probeType, limit)
}

func (s *GroupProbeService) Run(ctx context.Context, groupID int64, probeType string) (*GroupProbeResult, error) {
	if !validGroupProbeType(probeType) {
		return nil, errors.New("invalid probe_type")
	}
	group, err := s.groupRepo.GetByIDLite(ctx, groupID)
	if err != nil {
		return nil, err
	}
	accounts, err := s.accountRepo.ListSchedulableByGroupID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	result := &GroupProbeResult{GroupID: groupID, ProbeType: probeType, StartedAt: started, Status: "failed"}
	if len(accounts) == 0 {
		result.ErrorMessage, result.Summary = "no schedulable account is bound to this group", "未找到可测试账号"
		result.FinishedAt = time.Now()
		_ = s.repo.SaveResult(ctx, result)
		return result, errors.New(result.ErrorMessage)
	}
	account := accounts[0]
	accountName := strings.TrimSpace(account.Name)
	if accountName == "" {
		accountName = fmt.Sprintf("账号 #%d", account.ID)
	}
	result.AccountID, result.AccountName = &account.ID, accountName
	modelID := ""
	if cfg, cfgErr := s.repo.GetConfig(ctx, groupID, probeType); cfgErr == nil && cfg != nil {
		modelID = cfg.ModelID
	}
	if modelID == "" {
		modelID = defaultProbeModel(group.Platform)
	}
	result.ModelID = modelID
	if probeType == GroupProbeCandy {
		if s.accountTest == nil {
			result.ErrorMessage = "account test service is not configured"
		} else {
			background, runErr := s.accountTest.RunTestBackground(ctx, account.ID, modelID, candyPrompt)
			result.ResponseText, result.LatencyMs = background.ResponseText, background.LatencyMs
			if runErr != nil || background.Status != "success" {
				result.ErrorMessage = background.ErrorMessage
				if result.ErrorMessage == "" && runErr != nil {
					result.ErrorMessage = runErr.Error()
				}
			}
			if result.ErrorMessage == "" {
				if candyAnswerOK(background.ResponseText) {
					result.Status, result.Summary = "success", "糖果测试通过"
				} else {
					result.Summary = "糖果题答案不正确"
				}
			}
		}
	} else {
		prediction, probability, summary, runErr := s.runFingerprint(ctx, &account, modelID)
		result.Prediction, result.Probability, result.Summary, result.ErrorMessage = prediction, probability, summary, ""
		if runErr != nil {
			result.ErrorMessage = runErr.Error()
		} else {
			result.Status = "success"
		}
	}
	result.FinishedAt = time.Now()
	if err := s.repo.SaveResult(ctx, result); err != nil {
		return nil, err
	}
	if cfg, cfgErr := s.repo.GetConfig(ctx, groupID, probeType); cfgErr == nil && cfg != nil {
		cfg.LastRunAt, cfg.LastStatus, cfg.LastAccountID, cfg.LastAccountName, cfg.LastSummary, cfg.LastError = &result.FinishedAt, result.Status, result.AccountID, result.AccountName, result.Summary, result.ErrorMessage
		if cfg.Enabled {
			next := result.FinishedAt.Add(time.Duration(cfg.IntervalSeconds) * time.Second)
			cfg.NextRunAt = &next
		}
		_, _ = s.repo.UpsertConfig(ctx, cfg)
	}
	return result, nil
}

const candyPrompt = `请做一道糖果逻辑题。袋子里有红、蓝、绿三种糖果，数量分别是 3、4、5，闭眼取糖。至少取出多少颗，才能保证其中有两颗颜色相同？只输出最后的整数，不要解释。`

var candyAnswerPattern = regexp.MustCompile(`\b([0-9]{1,3})\b`)

func candyAnswerOK(text string) bool {
	matches := candyAnswerPattern.FindAllStringSubmatch(text, -1)
	return len(matches) > 0 && matches[len(matches)-1][1] == "4"
}

func defaultProbeModel(platform string) string {
	switch platform {
	case PlatformOpenAI:
		return "gpt-4o-mini"
	case PlatformGemini:
		return "gemini-2.0-flash"
	case PlatformGrok:
		return "grok-3-mini"
	default:
		return "claude-3-5-haiku-latest"
	}
}

func (s *GroupProbeService) runFingerprint(ctx context.Context, account *Account, modelID string) (string, *float64, string, error) {
	s.loadOnce.Do(func() { s.detector, s.detectorErr = lmfpd.Load(ctx, lmfpd.LoadOptions{}) })
	if s.detectorErr != nil {
		return "", nil, "指纹库加载失败", s.detectorErr
	}
	if s.accountTest == nil {
		return "", nil, "", errors.New("account test service is not configured")
	}
	challenges, err := lmfpd.GenerateChallenges(3)
	if err != nil {
		return "", nil, "", err
	}
	outputs := make([]lmfpd.Output, 0, len(challenges))
	for _, challenge := range challenges {
		background, runErr := s.accountTest.RunTestBackground(ctx, account.ID, modelID, challenge.Prompt)
		if runErr != nil || background.Status != "success" {
			message := background.ErrorMessage
			if message == "" && runErr != nil {
				message = runErr.Error()
			}
			return "", nil, "指纹检测请求失败", errors.New(message)
		}
		outputs = append(outputs, lmfpd.Output{Text: background.ResponseText, ExpectedCount: challenge.ExpectedCount})
	}
	analysis, err := s.detector.Analyze(outputs, false)
	if err != nil {
		return "", nil, "指纹检测未得出排名", err
	}
	if analysis == nil || analysis.Prediction == "" {
		return "", nil, "指纹检测未得出排名", errors.New("fingerprint analysis is unavailable")
	}
	return analysis.Prediction, analysis.Probability, fmt.Sprintf("指纹命中 %s", analysis.Prediction), nil
}
func isNotFoundError(err error) bool {
	return err != nil && (errors.Is(err, sql.ErrNoRows) || strings.Contains(strings.ToLower(err.Error()), "not found"))
}

func (s *GroupProbeService) StartRunner() func() {
	stop := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.runDue(context.Background())
			case <-stop:
				return
			}
		}
	}()
	return func() { once.Do(func() { close(stop) }) }
}

func (s *GroupProbeService) runDue(ctx context.Context) {
	configs, err := s.repo.ListConfigs(ctx)
	if err != nil {
		return
	}
	for _, cfg := range configs {
		if cfg.Enabled && cfg.NextRunAt != nil && !cfg.NextRunAt.After(time.Now()) {
			_, _ = s.Run(ctx, cfg.GroupID, cfg.ProbeType)
		}
	}
}
