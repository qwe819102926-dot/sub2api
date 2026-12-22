package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

const (
	MuseVideoModel      = "muse-video-2.0"
	DefaultMuseBaseURL  = "https://sub.skypoem.top/v1"
	museVideoEndpoint   = "/v1/videos"
	museDefaultSeconds  = 6
	musePricePerSecond  = 0.02
	museMaxJSONResponse = 1 << 20
)

var (
	ErrMuseVideoNotFound    = infraerrors.NotFound("not_found", "Video task not found or expired")
	ErrMuseVideoQueueFull   = infraerrors.TooManyRequests("queue_full", "Too many Muse video tasks are in progress")
	errMuseVideoUnavailable = infraerrors.ServiceUnavailable("upstream_unavailable", "No Muse account is currently available")
	errMuseVideoStorage     = infraerrors.ServiceUnavailable("video_service_unavailable", "Video task storage is temporarily unavailable")
	ErrMuseInvalidModel     = infraerrors.Forbidden("model_not_allowed", "This group supports muse-video-2.0")
	museUpstreamIDPattern   = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
)

type MuseVideoTask struct {
	ID, UpstreamID, UpstreamBaseURL, Status, Resolution string
	UserID, APIKeyID, GroupID, AccountID                int64
	SubscriptionID                                      *int64
	Response                                            json.RawMessage
	RequestedSeconds, PollAttempts                      int
	PricePerSecond, RateMultiplier, ReservedCost        float64
	CreatedAt, ExpiresAt                                time.Time
	ProjectID, ShotID                                   *string
	RequestSnapshot                                     json.RawMessage
}

type MuseVideoRepository interface {
	VideoWorkbenchRepository
	Reserve(ctx context.Context, task *MuseVideoTask, simpleMode bool) error
	Accept(ctx context.Context, task *MuseVideoTask) error
	Get(ctx context.Context, id string, userID, keyID, groupID int64) (*MuseVideoTask, error)
	ClaimDue(ctx context.Context, limit int) ([]MuseVideoTask, error)
	UpdateStatus(ctx context.Context, task *MuseVideoTask, nextPoll time.Time) error
	Complete(ctx context.Context, task *MuseVideoTask, usage *UsageLog, command *UsageBillingCommand) (bool, error)
	Cleanup(ctx context.Context) error
}

type MuseVideoService struct {
	gateway *OpenAIGatewayService
	keys    *APIKeyService
	store   MuseVideoRepository
	cancel  context.CancelFunc
	done    chan struct{}
}

type MuseVideoRequest struct {
	Model       string          `json:"model"`
	Prompt      string          `json:"prompt"`
	Duration    int             `json:"duration"`
	AspectRatio string          `json:"aspect_ratio"`
	Resolution  string          `json:"resolution"`
	Size        string          `json:"size"`
	Timeout     int             `json:"timeout"`
	ProjectID   *string         `json:"-"`
	ShotID      *string         `json:"-"`
	Snapshot    json.RawMessage `json:"-"`
}

func ParseMuseVideoRequest(body []byte) (MuseVideoRequest, error) {
	var req MuseVideoRequest
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() || json.Unmarshal(body, &req) != nil {
		return req, infraerrors.BadRequest("invalid_request", "Expected a JSON video request")
	}
	// Reject ambiguous billing fields before relaying the original wire payload.
	var invalid bool
	var hasDuration, hasTimeout bool
	seen := map[string]bool{}
	gjson.ParseBytes(body).ForEach(func(key, _ gjson.Result) bool {
		name := key.String()
		lower := strings.ToLower(name)
		switch lower {
		case "model", "prompt", "duration", "aspect_ratio", "resolution", "size", "timeout":
			invalid = name != lower || seen[lower]
			seen[lower] = true
		}
		hasDuration = hasDuration || name == "duration"
		hasTimeout = hasTimeout || name == "timeout"
		return !invalid
	})
	if invalid {
		return req, infraerrors.BadRequest("invalid_request", "Duplicate or noncanonical Muse parameter name")
	}
	if req.Model != MuseVideoModel {
		return req, ErrMuseInvalidModel
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return req, infraerrors.BadRequest("invalid_request", "prompt is required")
	}
	if !hasDuration {
		req.Duration = museDefaultSeconds
	}
	if req.Duration < 4 || req.Duration > 30 {
		return req, infraerrors.BadRequest("invalid_request", "duration must be an integer between 4 and 30 seconds")
	}
	switch req.AspectRatio {
	case "", "16:9", "9:16", "1:1", "4:3", "3:4", "21:9":
	default:
		return req, infraerrors.BadRequest("invalid_request", "Unsupported aspect_ratio")
	}
	if req.Resolution != "" && req.Resolution != "720p" && req.Resolution != "1080p" {
		return req, infraerrors.BadRequest("invalid_request", "resolution must be 720p or 1080p")
	}
	if hasTimeout && req.Timeout <= 0 {
		return req, infraerrors.BadRequest("invalid_request", "timeout must be a positive integer")
	}
	return req, nil
}

func museVideoResolution(req MuseVideoRequest) string {
	if req.Resolution != "" {
		return req.Resolution
	}
	widthText, heightText, _ := strings.Cut(req.Size, "x")
	width, _ := strconv.Atoi(widthText)
	height, _ := strconv.Atoi(heightText)
	if min(width, height) >= 1080 {
		return VideoBillingResolution1080P
	}
	return VideoBillingResolution720P
}

func museBaseURL(cfg *config.Config, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		raw = DefaultMuseBaseURL
	}
	normalized, err := (&OpenAIGatewayService{cfg: cfg}).validateOutboundURL(raw)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(normalized)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return "", errors.New("invalid Muse Base URL")
	}
	return normalized, nil
}

func validateMuseAccount(account *Account) error {
	if account.Platform != PlatformMuse {
		return nil
	}
	if account.Type != AccountTypeAPIKey || strings.TrimSpace(account.GetCredential("api_key")) == "" {
		return infraerrors.BadRequest("invalid_muse_account", "Muse requires an upstream API Key")
	}
	if _, err := museBaseURL(nil, account.GetCredential("base_url")); err != nil {
		return infraerrors.BadRequest("invalid_muse_base_url", "Enter a valid HTTPS Muse Base URL")
	}
	return nil
}

func requestMuse(ctx context.Context, client HTTPUpstream, account *Account, base, method, endpoint string, body []byte, byteRange string) (*http.Response, error) {
	if account == nil || account.Platform != PlatformMuse || account.Type != AccountTypeAPIKey {
		return nil, errMuseVideoUnavailable
	}
	token := strings.TrimSpace(account.GetCredential("api_key"))
	if token == "" {
		return nil, errMuseVideoUnavailable
	}
	ctx = WithHTTPUpstreamRedirectsDisabled(ctx)
	req, err := http.NewRequestWithContext(ctx, method, buildOpenAIEndpointURL(base, endpoint), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.HasSuffix(endpoint, "/content") {
		req.Header.Set("Accept", "video/mp4, application/json")
		if byteRange != "" {
			req.Header.Set("Range", byteRange)
		}
	} else {
		req.Header.Set("Accept", "application/json")
	}
	proxyURL := ""
	if account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	return client.Do(req, proxyURL, account.ID, account.Concurrency)
}

func readMuseJSON(resp *http.Response) ([]byte, error) {
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, museMaxJSONResponse+1))
	if err != nil || len(body) > museMaxJSONResponse || !json.Valid(body) {
		return nil, errors.New("invalid Muse JSON response")
	}
	return body, nil
}

type museUpstreamError struct {
	Status int
	Code   string
}

func (e *museUpstreamError) Error() string { return e.Code }

func MuseVideoError(err error) (int, string, string) {
	var upstream *museUpstreamError
	if errors.As(err, &upstream) {
		message := "Muse upstream request failed"
		switch upstream.Code {
		case "invalid_request":
			message = "Muse rejected the video request parameters"
		case "content_rejected":
			message = "Muse rejected the requested content"
		case "video_not_ready":
			message = "Video is not ready"
		case "video_failed":
			message = "Video generation failed"
		case "not_found":
			message = "Video task or content not found"
		case "range_not_satisfiable":
			message = "Requested byte range is not available"
		case "submission_unknown":
			message = "Muse did not confirm task creation. Check the task ID before submitting again."
		case "upstream_busy":
			message = "Muse is temporarily busy"
		case "upstream_timeout":
			message = "Muse generation timed out"
		}
		return upstream.Status, upstream.Code, message
	}
	var app *infraerrors.ApplicationError
	if errors.As(err, &app) {
		return int(app.Code), app.Reason, app.Message
	}
	return http.StatusServiceUnavailable, "video_service_unavailable", "Video service is temporarily unavailable"
}

func museResponseError(resp *http.Response) error {
	body, _ := readMuseJSON(resp)
	var failure struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &failure)
	code := failure.Error.Code
	switch resp.StatusCode {
	case http.StatusBadRequest:
		if code != "content_rejected" {
			code = "invalid_request"
		}
	case http.StatusNotFound:
		code = "not_found"
	case http.StatusConflict:
		if code != "video_not_ready" {
			code = "video_failed"
		}
	case http.StatusRequestedRangeNotSatisfiable:
		code = "range_not_satisfiable"
	case http.StatusTooManyRequests:
		switch code {
		case "rate_limit", "no_quota", "quota_exceeded", "daily_limit_exceeded", "queue_full":
		default:
			code = "rate_limit"
		}
	case http.StatusServiceUnavailable:
		code = "upstream_busy"
	case http.StatusGatewayTimeout:
		code = "upstream_timeout"
	default:
		return &museUpstreamError{Status: http.StatusBadGateway, Code: "upstream_error"}
	}
	return &museUpstreamError{Status: resp.StatusCode, Code: code}
}

type museUpstreamStatus struct {
	ID        string           `json:"id"`
	TaskID    string           `json:"task_id"`
	Status    string           `json:"status"`
	Phase     string           `json:"phase"`
	Progress  int              `json:"progress"`
	ErrorCode string           `json:"error_code"`
	URL       string           `json:"url"`
	Video     *museVideoOutput `json:"video"`
	Result    *museVideoOutput `json:"result"`
}

type museVideoOutput struct {
	URL        string `json:"url"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	DurationMS int64  `json:"duration_ms"`
	Bytes      int64  `json:"bytes,omitempty"`
	ByteLen    int64  `json:"byte_len,omitempty"`
	Filename   string `json:"filename,omitempty"`
	Kind       string `json:"kind,omitempty"`
}

func museBillableSeconds(status museUpstreamStatus, requested int) int {
	for _, output := range []*museVideoOutput{status.Video, status.Result} {
		if output != nil && output.DurationMS > 0 && output.DurationMS <= 30_000 {
			return int((output.DurationMS + 999) / 1000)
		}
	}
	return requested
}

func musePublicStatus(task *MuseVideoTask, upstream museUpstreamStatus) json.RawMessage {
	response := map[string]any{
		"id": task.ID, "task_id": task.ID, "object": "video.task", "status": task.Status,
		"progress": min(max(upstream.Progress, 0), 100), "created_at": task.CreatedAt.Unix(),
		"phase": task.Status, "error": nil, "error_code": nil,
	}
	switch upstream.Phase {
	case "submitting", "submitted", "accepted", "upstream_busy", "downloading", "completed", "failed":
		response["phase"] = upstream.Phase
	}
	if task.Status == "completed" {
		content := museVideoEndpoint + "/" + task.ID + "/content"
		response["progress"] = 100
		response["url"] = content
		for field, output := range map[string]*museVideoOutput{"video": upstream.Video, "result": upstream.Result} {
			if output != nil {
				copy := *output
				copy.URL = content
				copy.Filename = task.ID + ".mp4"
				copy.Kind = "video"
				response[field] = copy
			}
		}
	}
	if task.Status == "failed" {
		code, message := museTaskFailure(upstream.ErrorCode)
		response["error_code"] = code
		response["error"] = message
	}
	body, _ := json.Marshal(response)
	return body
}

func museTaskFailure(code string) (string, string) {
	switch code {
	case "content_rejected":
		return code, "Muse rejected the requested content"
	case "upstream_busy":
		return code, "Muse was too busy to finish"
	case "upstream_timeout":
		return code, "Muse generation timed out"
	case "submission_unknown":
		return code, "Muse did not confirm task creation"
	case "not_found":
		return code, "Muse no longer has this video task"
	default:
		return "video_failed", "Muse video generation failed"
	}
}

func (s *MuseVideoService) Available(ctx context.Context, groupID int64) (bool, error) {
	accounts, err := s.gateway.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, groupID, PlatformMuse)
	if err != nil {
		return false, err
	}
	for i := range accounts {
		if accounts[i].IsSchedulable() && validateMuseAccount(&accounts[i]) == nil && accounts[i].IsModelSupported(MuseVideoModel) {
			return true, nil
		}
	}
	return false, nil
}

func (s *MuseVideoService) Create(ctx context.Context, key *APIKey, sub *UserSubscription, req MuseVideoRequest, body []byte) (*MuseVideoTask, error) {
	if err := s.gateway.billingCacheService.CheckVideoBillingEligibility(ctx, key.User, key, key.Group, sub, ""); err != nil {
		return nil, err
	}
	accounts, err := s.gateway.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, key.Group.ID, PlatformMuse)
	if err != nil {
		return nil, errMuseVideoUnavailable.WithCause(err)
	}
	full := false
	for i := range accounts {
		account := &accounts[i]
		if !account.IsSchedulable() || validateMuseAccount(account) != nil || !account.IsModelSupported(MuseVideoModel) {
			continue
		}
		base, err := museBaseURL(s.gateway.cfg, account.GetCredential("base_url"))
		if err != nil {
			continue
		}
		slot, err := s.gateway.concurrencyService.AcquireAccountSlot(ctx, account.ID, account.Concurrency)
		if err != nil {
			return nil, errMuseVideoUnavailable.WithCause(err)
		}
		if !slot.Acquired {
			full = true
			continue
		}
		task, err := s.submit(ctx, key, sub, account, base, req, body)
		slot.ReleaseFunc()
		if !errors.Is(err, ErrMuseVideoQueueFull) {
			return task, err
		}
		full = true
	}
	if full {
		return nil, ErrMuseVideoQueueFull
	}
	return nil, errMuseVideoUnavailable
}

func (s *MuseVideoService) submit(ctx context.Context, key *APIKey, sub *UserSubscription, account *Account, base string, req MuseVideoRequest, body []byte) (*MuseVideoTask, error) {
	task := &MuseVideoTask{
		ID: "task_" + uuid.NewString(), UserID: key.UserID, APIKeyID: key.ID, GroupID: key.Group.ID, AccountID: account.ID,
		UpstreamBaseURL: base, Status: "submitting", RequestedSeconds: req.Duration, Resolution: museVideoResolution(req),
		PricePerSecond: musePricePerSecond, CreatedAt: time.Now().UTC(),
		ProjectID: req.ProjectID, ShotID: req.ShotID, RequestSnapshot: req.Snapshot,
	}
	if price := key.Group.GetVideoPriceForModel(MuseVideoModel, task.Resolution); price != nil {
		task.PricePerSecond = *price
	}
	task.RateMultiplier = resolveVideoRateMultiplier(key, s.gateway.ResolveUserGroupRateMultiplier(ctx, key.UserID, key.Group.ID, key.Group.RateMultiplier))
	task.ReservedCost = QuantizeUsageBillingAmount(task.PricePerSecond * float64(req.Duration) * task.RateMultiplier)
	if sub != nil {
		task.SubscriptionID = &sub.ID
	}
	simpleMode := s.gateway.cfg.RunMode == config.RunModeSimple
	if simpleMode {
		task.ReservedCost = 0
	}
	task.Response = musePublicStatus(task, museUpstreamStatus{})
	if err := s.store.Reserve(ctx, task, simpleMode); err != nil {
		return nil, err
	}

	// A disconnected caller must not interrupt saving a task the upstream accepted.
	upstreamCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	resp, err := requestMuse(upstreamCtx, s.gateway.httpUpstream, account, base, http.MethodPost, museVideoEndpoint, body, "")
	if err != nil {
		cancel()
		return task, s.unknownSubmission(ctx, task)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		upstreamErr := museResponseError(resp)
		cancel()
		if resp.StatusCode >= 500 || resp.StatusCode < 400 {
			return task, s.unknownSubmission(ctx, task)
		}
		if err := s.failSubmission(ctx, task, "video_failed"); err != nil {
			return task, err
		}
		return nil, upstreamErr
	}
	payload, err := readMuseJSON(resp)
	cancel()
	var upstream museUpstreamStatus
	if err != nil || json.Unmarshal(payload, &upstream) != nil {
		return task, s.unknownSubmission(ctx, task)
	}
	task.UpstreamID = firstNonEmpty(upstream.TaskID, upstream.ID)
	if !museUpstreamIDPattern.MatchString(task.UpstreamID) {
		return task, s.unknownSubmission(ctx, task)
	}
	task.Status = "queued"
	if upstream.Status == "processing" {
		task.Status = "processing"
	}
	task.Response = musePublicStatus(task, upstream)
	dbCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer stop()
	if err := s.store.Accept(dbCtx, task); err != nil {
		// A lost commit acknowledgement is recoverable by reading the owner-bound row.
		stored, readErr := s.store.Get(dbCtx, task.ID, task.UserID, task.APIKeyID, task.GroupID)
		if readErr == nil && stored.UpstreamID == task.UpstreamID {
			return task, nil
		}
		if retryErr := s.store.Accept(dbCtx, task); retryErr != nil {
			return task, errMuseVideoStorage.WithCause(retryErr)
		}
	}
	return task, nil
}

func (s *MuseVideoService) unknownSubmission(ctx context.Context, task *MuseVideoTask) error {
	if err := s.failSubmission(ctx, task, "submission_unknown"); err != nil {
		return err
	}
	return &museUpstreamError{Status: http.StatusBadGateway, Code: "submission_unknown"}
}

func (s *MuseVideoService) failSubmission(ctx context.Context, task *MuseVideoTask, code string) error {
	dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	task.Status = "failed"
	task.Response = musePublicStatus(task, museUpstreamStatus{ErrorCode: code})
	return s.store.Accept(dbCtx, task)
}

func (s *MuseVideoService) Get(ctx context.Context, key *APIKey, id string) (*MuseVideoTask, error) {
	if !strings.HasPrefix(id, "task_") {
		return nil, ErrMuseVideoNotFound
	}
	if _, err := uuid.Parse(strings.TrimPrefix(id, "task_")); err != nil {
		return nil, ErrMuseVideoNotFound
	}
	return s.store.Get(ctx, id, key.UserID, key.ID, key.Group.ID)
}

func (s *MuseVideoService) Content(ctx context.Context, task *MuseVideoTask, byteRange string) (*http.Response, error) {
	switch task.Status {
	case "failed":
		var status museUpstreamStatus
		_ = json.Unmarshal(task.Response, &status)
		code, _ := museTaskFailure(status.ErrorCode)
		return nil, &museUpstreamError{Status: http.StatusConflict, Code: code}
	case "completed":
	default:
		return nil, &museUpstreamError{Status: http.StatusConflict, Code: "video_not_ready"}
	}
	account, base, err := s.boundAccount(ctx, task)
	if err != nil {
		return nil, err
	}
	resp, err := requestMuse(ctx, s.gateway.httpUpstream, account, base, http.MethodGet, museVideoEndpoint+"/"+task.UpstreamID+"/content", nil, byteRange)
	if err != nil {
		return nil, errMuseVideoUnavailable.WithCause(err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return nil, museResponseError(resp)
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.SplitN(resp.Header.Get("Content-Type"), ";", 2)[0]))
	if contentType != "video/mp4" && contentType != "application/octet-stream" {
		_ = resp.Body.Close()
		return nil, &museUpstreamError{Status: http.StatusBadGateway, Code: "invalid_video_response"}
	}
	return resp, nil
}

func (s *MuseVideoService) boundAccount(ctx context.Context, task *MuseVideoTask) (*Account, string, error) {
	account, err := s.gateway.accountRepo.GetByID(ctx, task.AccountID)
	if err != nil {
		return nil, "", errMuseVideoUnavailable.WithCause(err)
	}
	if validateMuseAccount(account) != nil || !museUpstreamIDPattern.MatchString(task.UpstreamID) {
		return nil, "", errMuseVideoUnavailable
	}
	base, err := museBaseURL(s.gateway.cfg, account.GetCredential("base_url"))
	if err != nil || base != task.UpstreamBaseURL {
		return nil, "", errMuseVideoUnavailable
	}
	return account, base, nil
}

// Muse connection tests only read the upstream model catalog and never create a paid video.
func (s *AccountTestService) testMuseVideoAccount(c *gin.Context, account *Account) error {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	base, err := museBaseURL(s.cfg, account.GetCredential("base_url"))
	if err != nil {
		return s.sendErrorAndEnd(c, "Invalid Muse Base URL")
	}
	s.sendEvent(c, TestEvent{Type: "test_start", Model: MuseVideoModel})
	resp, err := requestMuse(c.Request.Context(), s.httpUpstream, account, base, http.MethodGet, "/v1/models", nil, "")
	if err != nil {
		return s.sendErrorAndEnd(c, "Could not connect to Muse")
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return s.sendErrorAndEnd(c, fmt.Sprintf("Muse model list returned HTTP %d", resp.StatusCode))
	}
	payload, err := readMuseJSON(resp)
	var models struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(payload, &models) != nil {
		return s.sendErrorAndEnd(c, "Invalid Muse model list")
	}
	for _, model := range models.Data {
		if model.ID == MuseVideoModel {
			s.sendEvent(c, TestEvent{Type: "content", Text: MuseVideoModel + " is available on this upstream key."})
			s.sendEvent(c, TestEvent{Type: "test_complete", Success: true})
			return nil
		}
	}
	return s.sendErrorAndEnd(c, "This upstream key does not expose muse-video-2.0")
}
