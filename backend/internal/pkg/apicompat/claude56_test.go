package apicompat

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestClaude56AdaptiveAndSignedRoundTrip(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		blocks := []AnthropicContentBlock{{Type: "thinking", Thinking: "reason", Signature: "provider-signature"}, {Type: "text", Text: "answer"}, {Type: "redacted_thinking", Data: "opaque-data"}}
		resp := AnthropicToResponsesResponse(&AnthropicResponse{Model: model, Content: blocks})
		require.Len(t, resp.Output, 3)
		raw, err := json.Marshal(resp.Output)
		require.NoError(t, err)
		req, err := ResponsesToAnthropicRequest(&ResponsesRequest{Model: model, Input: raw, Reasoning: &ResponsesReasoning{Effort: "xhigh"}})
		require.NoError(t, err)
		require.Equal(t, "adaptive", req.Thinking.Type)
		require.Zero(t, req.Thinking.BudgetTokens)
		require.Equal(t, "xhigh", req.OutputConfig.Effort)
		require.Len(t, req.Messages, 1)
		var restored []AnthropicContentBlock
		require.NoError(t, json.Unmarshal(req.Messages[0].Content, &restored))
		require.Equal(t, blocks, restored)
		temp := 1.0
		_, err = ResponsesToAnthropicRequest(&ResponsesRequest{Model: model, Input: json.RawMessage("\"hi\""), Temperature: &temp})
		require.Error(t, err)
	}
}
func TestClaude56StreamingSignatures(t *testing.T) {
	s := NewAnthropicEventToResponsesState()
	AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "message_start", Message: &AnthropicResponse{Model: "claude-opus-5-6"}}, s)
	AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "content_block_start", ContentBlock: &AnthropicContentBlock{Type: "thinking"}}, s)
	AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "content_block_delta", Delta: &AnthropicDelta{Type: "thinking_delta", Thinking: "reason"}}, s)
	AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "content_block_delta", Delta: &AnthropicDelta{Type: "signature_delta", Signature: "provider-signature"}}, s)
	AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "content_block_stop"}, s)
	require.Len(t, s.Outputs, 1)
	raw, err := json.Marshal(s.Outputs)
	require.NoError(t, err)
	req, err := ResponsesToAnthropicRequest(&ResponsesRequest{Model: "claude-opus-5-6", Input: raw})
	require.NoError(t, err)
	var blocks []AnthropicContentBlock
	require.NoError(t, json.Unmarshal(req.Messages[0].Content, &blocks))
	require.Equal(t, "provider-signature", blocks[0].Signature)
	require.Equal(t, "reason", blocks[0].Thinking)
}
