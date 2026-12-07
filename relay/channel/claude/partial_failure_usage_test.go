package claude

import (
	"strings"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
)

func TestClaudeExplicitMidstreamFailureUsage(t *testing.T) {
	const start = `{"type":"message_start","message":{"id":"msg_1","model":"claude-test","usage":{"input_tokens":10,"output_tokens":0,"cache_read_input_tokens":30,"cache_creation_input_tokens":20}}}`
	const startWithoutInput = `{"type":"message_start","message":{"id":"msg_1","model":"claude-test","usage":{"output_tokens":0,"cache_read_input_tokens":30,"cache_creation_input_tokens":20}}}`
	const payload = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"An already delivered reply."}}`
	const terminalUsage = `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`
	const terminalZero = `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"input_tokens":0,"output_tokens":0}}`
	const tool = `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_fixture","name":"lookup","input":{}}}`
	const args = `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"item\":\"sample"}}`
	const providerError = `{"type":"error","error":{"type":"overloaded_error","message":"synthetic failure"}}`
	for _, format := range []types.RelayFormat{types.RelayFormatClaude, types.RelayFormatOpenAI, types.RelayFormatOpenAIResponses} {
		for _, tc := range []struct {
			name         string
			frames       []string
			wantPayload  string
			wantPrompt   int
			wantOutput   int // negative means an estimate greater than zero
			unknownInput bool
		}{
			{name: "metadata only", frames: []string{start, `{"type":"ping"}`, `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":""}}`}},
			{name: "estimate from text", frames: []string{start, payload}, wantPayload: "already delivered", wantPrompt: 10, wantOutput: -1},
			{name: "estimate from tool call", frames: []string{start, tool, args}, wantPayload: "sample", wantPrompt: 10, wantOutput: -1},
			{name: "missing input is not estimated", frames: []string{startWithoutInput, payload}, wantPayload: "already delivered", wantOutput: -1, unknownInput: true},
			{name: "retain provider usage", frames: []string{start, payload, terminalUsage}, wantPayload: "already delivered", wantPrompt: 10, wantOutput: 2},
			{name: "retain explicit zero", frames: []string{start, payload, terminalZero}, wantPayload: "already delivered", wantPrompt: 0, wantOutput: 0},
		} {
			t.Run(string(format)+"/"+tc.name, func(t *testing.T) {
				var sse strings.Builder
				for _, frame := range append(tc.frames, providerError) {
					sse.WriteString("data: " + frame + "\n\n")
				}
				w, c, info, resp := newClaudeStreamErrorTestContext(format, sse.String())
				info.SetEstimatePromptTokens(999)
				handle := ClaudeStreamHandler
				if format == types.RelayFormatOpenAIResponses {
					handle = ClaudeResponsesStreamHandler
				}
				usage, err := handle(c, resp, info)
				require.NotNil(t, err)
				require.Equal(t, types.ErrorCode("overloaded_error"), err.GetErrorCode())
				require.Equal(t, relaycommon.StreamEndReasonHandlerStop, info.StreamStatus.EndReason)
				require.Equal(t, "failed", info.GenerationOutcome.State)
				require.Equal(t, 1, strings.Count(w.Body.String(), "synthetic failure"))
				for _, success := range []string{"[DONE]", "message_stop", "response.completed", `"finish_reason":"stop"`} {
					require.NotContains(t, w.Body.String(), success)
				}
				if tc.wantPayload == "" {
					require.Nil(t, usage)
					require.Nil(t, info.PartialStreamError)
					return
				}
				require.Contains(t, w.Body.String(), tc.wantPayload)
				require.Same(t, err, info.PartialStreamError)
				require.NotNil(t, usage)
				require.Equal(t, tc.wantPrompt, usage.PromptTokens)
				require.Equal(t, 30, usage.PromptTokensDetails.CachedTokens)
				require.Equal(t, 20, usage.PromptTokensDetails.CachedCreationTokens)
				inputSource := "reported"
				if tc.unknownInput {
					inputSource = "unreported"
				}
				require.Equal(t, inputSource, info.GenerationOutcome.InputTokensSource)
				if tc.wantOutput < 0 {
					require.Positive(t, usage.CompletionTokens)
					require.Equal(t, "estimated", info.GenerationOutcome.OutputTokensSource)
				} else {
					require.Equal(t, tc.wantOutput, usage.CompletionTokens)
					require.Equal(t, "reported", info.GenerationOutcome.OutputTokensSource)
				}
				require.Equal(t, usage.PromptTokens+usage.CompletionTokens, usage.TotalTokens)
			})
		}
	}
}

func TestClaudeChatSuccessfulFinishStillFollowsMessageStop(t *testing.T) {
	const sse = "data: {\"type\":\"message_start\",\"message\":{\"model\":\"claude-test\"}}\n\n" +
		"data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"fixture\"}}\n\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":2}}\n\n" +
		"data: {\"type\":\"message_stop\"}\n\n"
	w, c, info, resp := newClaudeStreamErrorTestContext(types.RelayFormatOpenAI, sse)
	usage, err := ClaudeStreamHandler(c, resp, info)
	require.Nil(t, err)
	require.Equal(t, 2, usage.CompletionTokens)
	body := w.Body.String()
	require.Equal(t, 1, strings.Count(body, `"finish_reason":"stop"`))
	require.Less(t, strings.Index(body, `"finish_reason":"stop"`), strings.Index(body, "[DONE]"))
	require.Equal(t, "completed", info.GenerationOutcome.State)
}
