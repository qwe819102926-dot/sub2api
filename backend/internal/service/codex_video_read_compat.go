package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const openAIResponsesUpstreamEndpoint = "/v1/responses"

func (s *OpenAIGatewayService) listSchedulableAccountsSinglePlatform(ctx context.Context, groupID *int64, platform string) ([]Account, error) {
	return s.listSchedulableAccounts(ctx, groupID, platform)
}
func stampOpenAIResponsesUpstreamEndpoint(_ *gin.Context, result *OpenAIForwardResult) {
	if result != nil {
		result.UpstreamEndpoint = openAIResponsesUpstreamEndpoint
	}
}
func IsReasoningEffortPolicyDenied(err error) bool {
	var target *ReasoningEffortOverLimitError
	return errors.As(err, &target)
}
func writeOpenAIReasoningEffortPolicyDeniedResponse(c *gin.Context, err error) {
	message := "reasoning effort exceeds this group's limit"
	if err != nil {
		message = err.Error()
	}
	c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"type": "invalid_request_error", "message": message}})
	c.Abort()
}

func extractOpenAINonCompletedTerminalResponse(terminalType string, payload []byte) ([]byte, bool) {
	switch terminalType {
	case "response.incomplete", "response.cancelled", "response.canceled":
	default:
		return nil, false
	}
	if response := gjson.GetBytes(payload, "response"); response.Exists() && response.IsObject() {
		return []byte(response.Raw), true
	}
	return nil, false
}
func normalizeGPT63ResponsesRequest(body []byte, model string) ([]byte, error) {
	if openai.GPT63ModelID(model) == "" {
		return body, nil
	}
	if err := openai.ValidateGPT63ReasoningEffort(model, gjson.GetBytes(body, "reasoning.effort").String()); err != nil {
		return body, err
	}
	out := body
	if gjson.GetBytes(body, "reasoning.effort").String() != "none" {
		for _, key := range []string{"temperature", "top_p", "top_logprobs", "logprobs"} {
			var err error
			out, err = sjson.DeleteBytes(out, key)
			if err != nil {
				return body, err
			}
		}
	}

	if gjson.GetBytes(body, "reasoning.effort").String() != "none" {
		include := gjson.GetBytes(out, "include").Array()
		for i := len(include) - 1; i >= 0; i-- {
			if include[i].String() == "message.output_text.logprobs" {
				var err error
				out, err = sjson.DeleteBytes(out, fmt.Sprintf("include.%d", i))
				if err != nil {
					return body, err
				}
			}
		}
	}
	return out, nil
}

func openAIResponsesOutputHasVisibleProduct(output gjson.Result) bool {
	for _, item := range output.Array() {
		if !item.IsObject() {
			return true
		}
		switch strings.TrimSpace(item.Get("type").String()) {
		case "reasoning":
			continue
		case "message":
			if openAIResponsesMessageItemHasVisibleText(item) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

func openAIResponsesMessageItemHasVisibleText(item gjson.Result) bool {
	if text := item.Get("text"); text.Exists() && strings.TrimSpace(text.String()) != "" {
		return true
	}
	content := item.Get("content")
	if !content.Exists() || content.Type == gjson.Null {
		return false
	}
	if content.Type == gjson.String {
		return strings.TrimSpace(content.String()) != ""
	}
	for _, part := range content.Array() {
		switch strings.TrimSpace(part.Get("type").String()) {
		case "output_text", "text":
			if strings.TrimSpace(part.Get("text").String()) != "" {
				return true
			}
		case "refusal":
			if strings.TrimSpace(part.Get("refusal").String()) != "" {
				return true
			}
		default:
			return true
		}
	}
	return false
}
