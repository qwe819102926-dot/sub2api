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

	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"github.com/google/uuid"
)

const manxueTestsURL = "https://manxue.ai/api/v1/tests"

var manxueTaskIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

type manxueCandyClient struct {
	testsURL string
	client   *http.Client
}

type manxueCandyRequest struct {
	Benchmark string `json:"benchmark"`
	BaseURL   string `json:"base_url"`
	APIKey    string `json:"api_key"`
	Model     string `json:"model"`
}

type manxueCandyTask struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Candy  *struct {
		Status     string `json:"status"`
		Answer     string `json:"answer"`
		DurationMS int64  `json:"duration_ms"`
	} `json:"candy"`
}

type manxueHTTPError struct {
	status     int
	retryAfter time.Time
}

func (e *manxueHTTPError) Error() string {
	return fmt.Sprintf("Manxue returned HTTP %d", e.status)
}

func newManxueCandyClient() *manxueCandyClient {
	return &manxueCandyClient{
		testsURL: manxueTestsURL,
		client: &http.Client{
			Timeout: 12 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func buildManxueCandyRequest(account *Account, model string) (manxueCandyRequest, error) {
	if account == nil || (account.Type != AccountTypeAPIKey && account.Type != AccountTypeUpstream) {
		return manxueCandyRequest{}, errors.New("an API Key or upstream account is required for Manxue candy checks")
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return manxueCandyRequest{}, errors.New("the upstream account has no API Key")
	}
	baseURL := strings.TrimSpace(account.GetCredential("base_url"))
	if account.IsCNProvider() && account.IsAdaptiveAPIProtocol() {
		if urls, ok := account.Credentials["api_base_urls"].(map[string]any); ok {
			if responsesURL, ok := urls[APIProtocolResponses].(string); ok && strings.TrimSpace(responsesURL) != "" {
				baseURL = strings.TrimSpace(responsesURL)
			}
		}
	}
	if baseURL == "" && account.Type == AccountTypeAPIKey && account.IsOpenAI() {
		baseURL = account.GetOpenAIBaseURL()
	}

	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return manxueCandyRequest{}, errors.New("a public HTTPS base URL without embedded credentials, query, or fragment is required for Manxue")
	}
	baseURL, err = urlvalidator.ValidateHTTPSURL(baseURL, urlvalidator.ValidationOptions{})
	if err != nil {
		return manxueCandyRequest{}, errors.New("a public HTTPS upstream base URL is required for Manxue")
	}

	endpoint := buildOpenAIResponsesURLForPlatform(account.Platform, baseURL)
	return manxueCandyRequest{
		Benchmark: "candy",
		BaseURL:   strings.TrimSuffix(endpoint, "/responses"),
		APIKey:    apiKey,
		Model:     account.GetMappedModel(model),
	}, nil
}

func (c *manxueCandyClient) submit(ctx context.Context, payload manxueCandyRequest) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", errors.New("could not encode Manxue request")
	}
	task, err := c.request(ctx, http.MethodPost, c.testsURL, body)
	if err != nil {
		return "", err
	}
	if !manxueTaskIDPattern.MatchString(task.ID) {
		return "", errors.New("Manxue did not return a valid task ID")
	}
	return task.ID, nil
}

func (c *manxueCandyClient) poll(ctx context.Context, id string) (manxueCandyTask, error) {
	if !manxueTaskIDPattern.MatchString(id) {
		return manxueCandyTask{}, errors.New("invalid Manxue task ID")
	}
	return c.request(ctx, http.MethodGet, c.testsURL+"/"+id, nil)
}

func (c *manxueCandyClient) request(ctx context.Context, method, endpoint string, body []byte) (manxueCandyTask, error) {
	var task manxueCandyTask
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return task, errors.New("could not create Manxue request")
	}
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", uuid.NewString())
	}
	resp, err := c.client.Do(req)
	if err != nil {
		// Transport errors may include the private URL of a polling task.
		return task, fmt.Errorf("could not reach Manxue: %w", manxueTransportError{err})
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		// Do not store an error body that could echo the submitted credentials.
		return task, &manxueHTTPError{
			status: resp.StatusCode, retryAfter: parseManxueRetryAfter(resp.Header.Get("Retry-After"), time.Now()),
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&task); err != nil {
		return task, errors.New("Manxue returned an invalid task response")
	}
	return task, nil
}

type manxueTransportError struct{ cause error }

func (manxueTransportError) Error() string   { return "network request failed" }
func (e manxueTransportError) Unwrap() error { return e.cause }

func parseManxueRetryAfter(value string, now time.Time) time.Time {
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 && seconds <= 3600 {
		return now.Add(time.Duration(seconds) * time.Second)
	}
	retryAt, _ := http.ParseTime(value)
	return retryAt
}
