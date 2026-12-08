package plugins_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDoubaoCCGSeedanceSD61Lifecycle(t *testing.T) {
	_, plugin := newDoubaoPlugin(t)
	call := func(hook string, args ...any) any {
		t.Helper()
		val, err := plugin.Engine.Call(t.Context(), hook, args...)
		require.NoError(t, err)
		return val
	}
	const model = "doubao-seedance-2.5"
	const upstreamID = "task_upstream42"
	const base = "https://api.ccg-cli.site/v1"
	input := map[string]any{
		"model": model, "ratio": "16:9", "duration": 5, "resolution": "480p", "generate_audio": false,
		"content": []any{
			map[string]any{"type": "text", "text": "A small blue cube rotates."},
			map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]any{"url": "https://cdn.example/frame.png"}},
		},
	}
	ctx := map[string]any{
		"baseUrl": base, "apiKey": "test-key", "model": model, "upstreamModel": model,
		"requestBody": map[string]any{"vendorBody": input},
		"upstream":    map[string]any{"kind": "new_api"},
	}
	request := alibabaObject(t, call("buildSubmitRequest", ctx))
	require.Equal(t, base+"/videos", request["url"])
	require.Equal(t, map[string]any{
		"model": model, "userPrompt": "A small blue cube rotates.", "aspectRatio": "16:9",
		"duration": float64(5), "quality": "480p", "firstImageUrl": "https://cdn.example/frame.png", "generateAudio": false,
	}, request["body"])
	usage := alibabaObject(t, call("extractUsage", ctx))
	require.Equal(t, map[string]any{"tokens": float64(48037.5), "video_input": "none", "resolution": "480p"}, usage)

	submitted := alibabaObject(t, call("parseSubmitResponse", ctx, map[string]any{"body": map[string]any{"id": upstreamID}}))
	require.Equal(t, upstreamID, submitted["taskId"])
	queryContext := map[string]any{"taskId": upstreamID, "state": submitted["state"], "apiKey": "test-key"}
	query := alibabaObject(t, call("buildQueryRequest", queryContext))
	require.Equal(t, base+"/videos/"+upstreamID, query["url"])
	done := map[string]any{"id": upstreamID, "status": "completed", "url": "/v1/videos/" + upstreamID + "/content", "duration": 5, "quality": "480p"}
	outcome := alibabaObject(t, call("parseTaskResult", queryContext, done))
	require.Equal(t, "SUCCESS", outcome["status"])
	result, err := plugin.Engine.CallPath(t.Context(), "native", []string{"taskStatus"},
		map[string]any{"artifacts": map[string]any{"video": map[string]any{"url": "/v1/tasks/public-id/artifacts/video/content"}}},
		map[string]any{"task_id": "public-id", "data": done, "status": "SUCCESS"})
	require.NoError(t, err)
	reply := alibabaObject(t, result)
	require.Equal(t, "succeeded", reply["status"])
	require.NotContains(t, reply, "url")
	require.Equal(t, map[string]any{"video_url": "/v1/tasks/public-id/artifacts/video/content"}, reply["content"])

	content := alibabaObject(t, call("buildContentRequest", map[string]any{
		"upstreamTaskId": upstreamID, "artifactKey": "video", "data": done, "apiKey": "test-key",
		"clientRequest": map[string]any{"method": "GET"},
	}))
	require.Equal(t, base+"/videos/"+upstreamID+"/content", content["url"])
	require.Equal(t, map[string]any{"Authorization": "Bearer test-key"}, content["headers"])
	ctx["baseUrl"] = "https://api.ccg-cli.site"
	original := alibabaObject(t, call("buildSubmitRequest", ctx))
	require.Equal(t, "https://api.ccg-cli.site/doubao/api/v3/contents/generations/tasks", original["url"])
	require.Contains(t, alibabaObject(t, original["body"]), "content")
	require.Equal(t, usage, call("extractUsage", ctx))
}
