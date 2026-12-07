package openai

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/stretchr/testify/require"
)

func TestChatEffectiveOutputIgnoresEmptyShapes(t *testing.T) {
	for _, tc := range []struct {
		choice string
		want   bool
	}{
		{`{"delta":{"role":"assistant","content":""}}`, false},
		{`{"finish_reason":"stop","delta":{}}`, false},
		{`{"delta":{"tool_calls":[{"index":0,"function":{"arguments":""}}]}}`, false},
		{`{"delta":{"content":[{"type":"text","text":""}]}}`, false},
		{`{"delta":{"content":"latest"},"finish_reason":"stop"}`, true},
		{`{"delta":{"reasoning_content":"check"}}`, true},
		{`{"delta":{"tool_calls":[{"index":0,"function":{"name":"lookup"}}]}}`, true},
		{`{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{}"}}]}}`, true},
		{`{"delta":{"function_call":{"name":"lookup"}}}`, true},
		{`{"text":"legacy completion"}`, true},
	} {
		var e map[string]any
		require.NoError(t, common.UnmarshalJsonStr(`{"choices":[`+tc.choice+`]}`, &e))
		require.Equal(t, tc.want, chatHasEffectiveOutput(e), tc.choice)
	}
}

func TestFirstEffectiveOutputDoesNotReplaceFirstEvent(t *testing.T) {
	for _, responses := range []bool{false, true} {
		for _, withOutput := range []bool{false, true} {
			c, _ := newResponsesTestContext()
			var info *relaycommon.RelayInfo
			role, item, end := "", "", ""
			if responses {
				info = relaycommon.GenRelayInfoResponses(c, &dto.OpenAIResponsesRequest{})
				role = `data: {"type":"response.created","response":{"id":"fixture","status":"in_progress"}}` + "\n\n"
				item = `data: {"type":"response.output_text.delta","delta":"actual text"}` + "\n\n"
				end = `data: {"type":"response.completed","response":{"id":"fixture","status":"completed","usage":{"input_tokens":2,"output_tokens":1,"total_tokens":3}}}` + "\n\n"
			} else {
				info = relaycommon.GenRelayInfoOpenAI(c, &dto.GeneralOpenAIRequest{})
				info.RelayMode = relayconstant.RelayModeChatCompletions
				role = `data: {"id":"fixture","choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}` + "\n\n"
				item = `data: {"id":"fixture","choices":[{"index":0,"delta":{"content":"actual text"}}]}` + "\n\n"
				end = `data: {"id":"fixture","choices":[],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}` + "\n\ndata: [DONE]\n\n"
			}
			info.ChannelMeta = &relaycommon.ChannelMeta{UpstreamModelName: "gpt-4o"}
			info.IsStream = true
			sse := role
			if withOutput {
				sse += item
			}
			resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(sse + end))}
			handle := OaiStreamHandler
			if responses {
				handle = OaiResponsesStreamHandler
			}
			_, apiErr := handle(c, info, resp)
			require.Nil(t, apiErr)
			require.True(t, info.HasSendResponse(), "metadata still sets the existing first event")
			require.Equal(t, withOutput, !info.FirstEffectiveOutputTime.IsZero())
			if withOutput {
				require.True(t, info.FirstEffectiveOutputTime.After(info.FirstResponseTime))
				initialOutput := info.FirstEffectiveOutputTime
				info.MarkFirstEffectiveOutput()
				require.Equal(t, initialOutput, info.FirstEffectiveOutputTime)
			}
		}
	}
}
