package gemini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiChatStreamSendsLastToolPayloadBeforeTerminal(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := &relaycommon.RelayInfo{IsStream: true, RelayFormat: types.RelayFormatOpenAI, ShouldIncludeUsage: true,
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-fixture"}}

	const frame = `{"candidates":[{"index":0,"finishReason":"STOP","content":{"parts":[{"functionCall":{"id":"tool_fixture","name":"lookup","args":{"term":"example"}}}]}}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":3,"totalTokenCount":8}}`
	resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: " + frame + "\n\n"))}
	usage, err := GeminiChatStreamHandler(c, info, resp)
	require.Nil(t, err)
	require.Equal(t, 8, usage.TotalTokens)
	var chunks []dto.ChatCompletionsStreamResponse
	for _, line := range strings.Split(w.Body.String(), "\n") {
		raw, ok := strings.CutPrefix(line, "data: ")
		if ok && raw != "[DONE]" {
			var chunk dto.ChatCompletionsStreamResponse
			require.NoError(t, common.UnmarshalJsonStr(raw, &chunk))
			chunks = append(chunks, chunk)
		}
	}
	require.Len(t, chunks, 4) // role, payload, terminal, provider usage
	payload := chunks[1].Choices[0]
	require.Nil(t, payload.FinishReason)
	require.Len(t, payload.Delta.ToolCalls, 1)
	require.JSONEq(t, `{"term":"example"}`, payload.Delta.ToolCalls[0].Function.Arguments)
	terminal := chunks[2].Choices[0]
	require.Equal(t, "tool_calls", *terminal.FinishReason)
	require.Empty(t, terminal.Delta)
	require.Equal(t, 8, chunks[3].Usage.TotalTokens)
	require.Contains(t, w.Body.String(), "[DONE]")
}

func TestGeminiChatChunksKeepsSeparateCandidateTerminals(t *testing.T) {
	var chunker geminiChunker
	read := func(raw string) []*dto.ChatCompletionsStreamResponse {
		t.Helper()
		var frame dto.GeminiChatResponse
		require.NoError(t, common.UnmarshalJsonStr(raw, &frame))
		return chunker.chatChunks(&frame)
	}
	out := read(`{"candidates":[{"index":0,"finishReason":"STOP","content":{"parts":[{"text":"first"}]}},{"index":1,"content":{"parts":[{"text":"second"}]}}]}`)
	require.Len(t, out, 2)
	require.Len(t, out[0].Choices, 2)
	require.Nil(t, out[0].Choices[0].FinishReason)
	require.Nil(t, out[0].Choices[1].FinishReason)
	require.Len(t, out[1].Choices, 1)
	require.Zero(t, out[1].Choices[0].Index)
	out = read(`{"candidates":[{"index":0,"finishReason":"STOP"},{"index":1,"finishReason":"MAX_TOKENS","content":{"parts":[{"text":"tail"}]}}]}`)
	require.Len(t, out, 2)
	require.Len(t, out[0].Choices, 1)
	require.Equal(t, "tail", out[0].Choices[0].Delta.GetContentString())
	require.Len(t, out[1].Choices, 1)
	require.Equal(t, 1, out[1].Choices[0].Index)
	require.Equal(t, "length", *out[1].Choices[0].FinishReason)
}
