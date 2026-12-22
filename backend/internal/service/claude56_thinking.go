package service

import (
	"encoding/json"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Preserve signed blocks when thinking is omitted (5.6 defaults to adaptive).
// A partially invalid signed history must be removed together, not spliced.
func filterClaude56ThinkingBlocks(body []byte) []byte {
	invalid := false
	for _, msg := range gjson.GetBytes(body, "messages").Array() {
		for _, b := range msg.Get("content").Array() {
			switch b.Get("type").String() {
			case "thinking":
				if msg.Get("role").String() != "assistant" || b.Get("signature").String() == "" || b.Get("signature").String() == antigravity.DummyThoughtSignature {
					invalid = true
				}
			case "redacted_thinking":
				if msg.Get("role").String() != "assistant" || b.Get("data").String() == "" {
					invalid = true
				}
			}
		}
	}
	if !invalid {
		return body
	}
	result := body
	for i, msg := range gjson.GetBytes(body, "messages").Array() {
		if !msg.Get("content").IsArray() {
			continue
		}
		blocks := []json.RawMessage{}
		for _, b := range msg.Get("content").Array() {
			if b.Get("type").String() != "thinking" && b.Get("type").String() != "redacted_thinking" {
				blocks = append(blocks, json.RawMessage(b.Raw))
			}
		}
		if len(blocks) == 0 {
			blocks = append(blocks, json.RawMessage("{\"type\":\"text\",\"text\":\"(thinking history removed)\"}"))
		}
		encoded, _ := json.Marshal(blocks)
		var err error
		result, err = sjson.SetRawBytes(result, fmt.Sprintf("messages.%d.content", i), encoded)
		if err != nil {
			return body
		}
	}
	return result
}
