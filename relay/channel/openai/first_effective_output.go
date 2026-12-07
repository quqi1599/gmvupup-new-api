package openai

import (
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

// Telemetry only. Unlike the framing and accounting predicates, this also
// accepts payload in the same chunk as a finish reason, but ignores tool
// placeholders and unknown metadata.
func chatHasEffectiveOutput(event map[string]any) bool {
	text := func(value any) bool {
		s, _ := value.(string)
		return s != ""
	}
	callHasOutput := func(value any) bool {
		call, _ := value.(map[string]any)
		return text(call["name"]) || text(call["arguments"])
	}
	choices, _ := event["choices"].([]any)
	for _, c := range choices {
		choice, _ := c.(map[string]any)
		if text(choice["text"]) {
			return true
		}
		delta, _ := choice["delta"].(map[string]any)
		for _, key := range []string{"content", "reasoning_content", "reasoning", "refusal"} {
			if text(delta[key]) {
				return true
			}
		}
		if parts, _ := delta["content"].([]any); len(parts) > 0 {
			for _, p := range parts {
				part, _ := p.(map[string]any)
				if text(part["text"]) || text(part["refusal"]) {
					return true
				}
			}
		}
		if callHasOutput(delta["function_call"]) {
			return true
		}
		if calls, _ := delta["tool_calls"].([]any); len(calls) > 0 {
			for _, c := range calls {
				call, _ := c.(map[string]any)
				if callHasOutput(call["function"]) {
					return true
				}
			}
		}
	}
	return false
}

func markFirstResponsesOutput(info *relaycommon.RelayInfo, event *dto.ResponsesStreamResponse) {
	if !info.FirstEffectiveOutputTime.IsZero() {
		return
	}
	switch event.Type {
	case "response.output_text.delta", "response.reasoning_text.delta", "response.reasoning_summary_text.delta",
		"response.refusal.delta", "response.function_call_arguments.delta", "response.custom_tool_call_input.delta":
		if event.Delta != "" {
			info.MarkFirstEffectiveOutput()
		}
	case "response.output_item.added":
		if event.Item != nil && (event.Item.Type == "function_call" || event.Item.Type == "custom_tool_call") && event.Item.Name != "" {
			info.MarkFirstEffectiveOutput()
		}
	}
}
