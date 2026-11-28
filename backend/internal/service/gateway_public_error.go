package service

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

// Only the numeric limit and unit are taken from the provider's message.
var gatewayRequestSizeLimit = regexp.MustCompile(`(?i)请求\s*(?:约\s*)?[0-9]+(?:\.[0-9]+)?\s*[kmgt]i?b\s*[，,]\s*超过(?:上游\s*)?([0-9]+(?:\.[0-9]+)?)\s*([kmgt]i?b)\s*上限`)

type gatewayPublicError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

func (e gatewayPublicError) responsesCode() string {
	if e.Code != "" {
		return e.Code
	}
	switch e.Type {
	case "invalid_request_error":
		return "invalid_request"
	case "rate_limit_error":
		return "rate_limit_exceeded"
	default:
		return e.Type
	}
}

func newGatewayPublicError(status int, raw []byte, diagnostic string) gatewayPublicError {
	message := extractUpstreamErrorMessage(raw)
	for _, code := range []string{extractUpstreamErrorCode(raw), gjson.GetBytes(raw, "response.error.code").String(), gjson.GetBytes(raw, "code").String()} {
		switch code {
		case "content_policy_violation", "cyber_policy":
			return gatewayPublicError{Type: "invalid_request_error", Message: "The request was blocked by the content policy.", Code: "content_policy_violation"}
		case "invalid_encrypted_content":
			return gatewayPublicError{Type: "invalid_request_error", Message: "The encrypted content could not be verified.", Code: "invalid_encrypted_content"}
		case "previous_response_not_found":
			return gatewayPublicError{Type: "invalid_request_error", Message: "The previous response is unavailable. Start a new conversation and retry.", Code: "previous_response_not_found"}
		case "workspace_suspended", "organization_deactivated", "account_deactivated":
			return gatewayPublicError{Type: "server_error", Message: "The service is temporarily unavailable. Try again later.", Code: "server_error"}
		}
	}
	if isOpenAIRequestScopedCapacityShed(message, raw) || isOpenAICapacityShedMessage(diagnostic) {
		return gatewayPublicError{Type: "server_error", Message: "The service is busy. Try again later.", Code: "server_error"}
	}
	if status == http.StatusBadRequest || status == http.StatusRequestEntityTooLarge {
		for _, candidate := range []string{message, diagnostic} {
			if limit := gatewayRequestSizeLimit.FindStringSubmatch(candidate); limit != nil {
				unit := strings.ToUpper(limit[2])
				unit = strings.Replace(unit, "I", "i", 1)
				return gatewayPublicError{Type: "invalid_request_error", Message: "请求体超过 " + limit[1] + " " + unit + " 上限，请压缩上下文或新建会话后重试。"}
			}
		}
	}
	if isOpenAIContextWindowError(message, raw) || isOpenAIContextWindowError(diagnostic, nil) {
		return gatewayPublicError{Type: "invalid_request_error", Message: "The context is too long. Shorten the conversation or start a new one.", Code: "context_length_exceeded"}
	}
	if isOpenAIRequestBodyTooLargeError(status, message, raw) {
		return gatewayPublicError{Type: "invalid_request_error", Message: "The request body is too large. Reduce the content and retry."}
	}
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return gatewayPublicError{Type: "invalid_request_error", Message: "The request could not be processed. Check the input and try again."}
	case http.StatusPaymentRequired:
		return gatewayPublicError{Type: "insufficient_quota", Message: "The request could not be completed due to insufficient quota.", Code: "insufficient_quota"}
	case http.StatusNotFound:
		return gatewayPublicError{Type: "not_found_error", Message: "The requested resource is unavailable."}
	case http.StatusTooManyRequests:
		return gatewayPublicError{Type: "rate_limit_error", Message: "Too many requests. Try again later."}
	default:
		return gatewayPublicError{Type: "server_error", Message: "The service could not complete the request. Try again later."}
	}
}

// PublicGatewayHTTPError rebuilds the error envelope without provider-defined
// fields. The route determines the wire protocol, including when the source is HTML.
func PublicGatewayHTTPError(path string, status int, raw []byte, diagnostic string) []byte {
	public := newGatewayPublicError(status, raw, diagnostic)
	if strings.Contains(path, "/v1beta/") {
		googleStatus := "UNAVAILABLE"
		switch public.Type {
		case "invalid_request_error":
			googleStatus = "INVALID_ARGUMENT"
		case "not_found_error":
			googleStatus = "NOT_FOUND"
		case "rate_limit_error":
			googleStatus = "RESOURCE_EXHAUSTED"
		}
		body, _ := json.Marshal(map[string]any{"error": map[string]any{
			"code": status, "status": googleStatus, "message": public.Message,
		}})
		return body
	}
	envelope := map[string]any{"error": public}
	if strings.HasSuffix(path, "/messages") || strings.HasSuffix(path, "/messages/count_tokens") {
		if public.Type == "server_error" {
			public.Type = "api_error"
			envelope["error"] = public
		}
		envelope["type"] = "error"
	}
	body, _ := json.Marshal(envelope)
	return body
}

// PublicGatewayStreamError returns a replacement only for an error event. The
// type and status are interpreted for classification, never copied from a provider.
func PublicGatewayStreamError(raw []byte, event string) ([]byte, bool) {
	eventType := gjson.GetBytes(raw, "type").String()
	failed := event == "response.failed" || eventType == "response.failed"
	err := gjson.GetBytes(raw, "error")
	if failed {
		err = gjson.GetBytes(raw, "response.error")
	}
	if !failed && event != "error" && eventType != "error" && !err.IsObject() && err.Type != gjson.String {
		return raw, false
	}
	status := http.StatusBadGateway
	for _, field := range []gjson.Result{gjson.GetBytes(raw, "status"), err.Get("status_code"), err.Get("code")} {
		if value := field.Int(); value >= 400 && value <= 599 {
			status = int(value)
			break
		}
	}
	if status == http.StatusBadGateway {
		for _, value := range []string{err.Get("type").String(), err.Get("code").String(), err.Get("status").String()} {
			switch value {
			case "invalid_request", "invalid_request_error", "request_body_too_large", "context_length_exceeded", "INVALID_ARGUMENT":
				status = http.StatusBadRequest
			case "insufficient_quota":
				status = http.StatusPaymentRequired
			case "rate_limit_error", "rate_limit_exceeded", "RESOURCE_EXHAUSTED":
				status = http.StatusTooManyRequests
			}
		}
	}
	public := newGatewayPublicError(status, raw, err.Get("message").String())
	envelope := map[string]any{"error": public}
	if eventType == "error" || event == "error" {
		envelope["type"] = "error"
	}
	if failed {
		envelope = map[string]any{"type": "response.failed", "response": map[string]any{
			"id": "resp_" + uuid.NewString(), "object": "response", "created_at": time.Now().Unix(),
			"status": "failed", "output": []any{},
			"error": map[string]string{"code": public.responsesCode(), "message": public.Message},
		}}
	}
	if sequence := gjson.GetBytes(raw, "sequence_number"); sequence.Type == gjson.Number {
		envelope["sequence_number"] = sequence.Int()
	}
	body, _ := json.Marshal(envelope)
	return body, true
}
