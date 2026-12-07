package claude

import (
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

func (ci *ClaudeResponseInfo) recordDeliveredContent(event *dto.ClaudeResponse, native bool) {
	var content *string
	switch event.Type {
	case "content_block_start":
		if b := event.ContentBlock; b != nil {
			switch b.Type {
			case "text":
				content = b.Text
			case "thinking":
				if native {
					content = b.Thinking
				}
			case "tool_use":
				content = &b.Name
			}
		}
	case "content_block_delta":
		if d := event.Delta; d != nil {
			switch d.Type {
			case "text_delta":
				content = d.Text
			case "thinking_delta":
				content = d.Thinking
			case "input_json_delta":
				content = d.PartialJson
			}
		}
	}
	if content != nil {
		ci.deliveredOutput.WriteString(*content)
	}
}

func (ci *ClaudeResponseInfo) recordDeliveredResponsesEvent(event dto.ResponsesStreamResponse) {
	switch event.Type {
	case "response.output_text.delta", "response.reasoning_summary_text.delta", "response.function_call_arguments.delta":
		ci.deliveredOutput.WriteString(event.Delta)
	case "response.output_item.added":
		if event.Item != nil && event.Item.Type == "function_call" {
			ci.deliveredOutput.WriteString(event.Item.Name)
		}
	}
}

func (ci *ClaudeResponseInfo) observeExplicitStreamError(info *relaycommon.RelayInfo, apiErr *types.NewAPIError) {
	ci.explicitStreamError = apiErr
	// A stop_reason without message_stop is provisional. The failure is
	// definitive, including for readers of the older responses_outcome field.
	if info.ResponsesOutcome != nil && info.ResponsesOutcome.State == "completed" {
		info.ResponsesOutcome = nil
	}
}

// Preserve settlement only for an explicit provider error after actual
// content was sent. A message start, usage frame or keepalive is not output.
func (ci *ClaudeResponseInfo) preserveExplicitFailureUsage(c *gin.Context, info *relaycommon.RelayInfo, apiErr *types.NewAPIError) bool {
	if apiErr == nil || ci.explicitStreamError != apiErr || ci.deliveredOutput.Len() == 0 {
		return false
	}
	u := ci.Usage
	if !ci.outputTotalReported && u.CompletionTokens == 0 {
		// Initial output_tokens:0 describes message_start, not subsequent
		// output. A zero reported in message_delta is authoritative.
		u.CompletionTokens = service.ResponseText2Usage(c, ci.deliveredOutput.String(), info.UpstreamModelName, 0).CompletionTokens
		ci.outputEstimated = u.CompletionTokens > 0
	}
	u.UsageSemantic = "anthropic"
	u.TotalTokens = u.PromptTokens + u.CompletionTokens
	info.PartialStreamError = apiErr
	recordClaudeUsageSources(info, ci)
	return true
}
