package service

import (
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/tidwall/gjson"
	"net/http"
	"strings"
)

func validateClaude56Request(body []byte, model string) error {
	if claude.Claude56ModelID(model) == "" {
		return nil
	}
	for _, field := range []string{"temperature", "top_p", "top_k", "thinking.budget_tokens"} {
		if v := gjson.GetBytes(body, field); v.Exists() && v.Type != gjson.Null {
			return fmt.Errorf("%s does not support %s; omit it", model, field)
		}
	}
	switch gjson.GetBytes(body, "thinking.type").String() {
	case "enabled", "disabled", "between_tools":
		return fmt.Errorf("%s requires adaptive thinking; omit thinking or use thinking.type=adaptive and output_config.effort", model)
	}
	choice := gjson.GetBytes(body, "tool_choice")
	if choice.String() == "required" {
		return fmt.Errorf("%s does not support forced tool_choice; use auto or none", model)
	}
	switch choice.Get("type").String() {
	case "any", "tool", "function", "custom", "namespace":
		return fmt.Errorf("%s does not support forced tool_choice; use auto or none", model)
	}
	return nil
}

func filterClaude56ToolsetBeta(header string, body []byte, model string) string {
	if claude.Claude56ModelID(model) == "" {
		return header
	}
	stable := false
	for _, tool := range gjson.GetBytes(body, "tools").Array() {
		switch tool.Get("type").String() {
		case "computer_toolset_20260801", "browser_toolset_20260801":
			stable = true
		}
	}
	if !stable {
		return header
	}
	parts := []string{}
	for _, token := range strings.Split(header, ",") {
		token = strings.TrimSpace(token)
		if token != "fine-grained-tool-streaming-2025-05-14" && token != "" {
			parts = append(parts, token)
		}
	}
	return strings.Join(parts, ",")
}

func filterClaude56ToolsetBetaHeader(headers http.Header, body []byte, model string) {
	header := getHeaderRaw(headers, "anthropic-beta")
	filtered := filterClaude56ToolsetBeta(header, body, model)
	if filtered == header {
		return
	}
	deleteHeaderAllForms(headers, "anthropic-beta")
	if filtered != "" {
		setHeaderRaw(headers, "anthropic-beta", filtered)
	}
}
