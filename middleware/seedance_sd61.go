package middleware

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const ccgSeedanceSD61FilterApplied = "ccg_seedance_sd61_filter_applied"

func appendCCGSeedanceSD61Filter(c *gin.Context, model string) {
	if c.Request.Method != http.MethodPost || !strings.EqualFold(model, "doubao-seedance-2.5") ||
		c.GetBool(ccgSeedanceSD61FilterApplied) {
		return
	}
	c.Set(ccgSeedanceSD61FilterApplied, true)
	if supportsCCGSeedanceSD61(c) {
		return
	}
	service.GetChannelConstraints(c).AddFilter(dto.ChannelFilter{Kind: dto.FilterExcludeCCGSeedanceSD61})
}

// The sd61 wire format has fixed duration and aspect ratio. Native-only
// operations stay eligible for the Ark passthrough channel.
func supportsCCGSeedanceSD61(c *gin.Context) bool {
	if !strings.HasPrefix(c.GetHeader("Content-Type"), "application/json") {
		return false
	}
	var body map[string]any
	if err := common.UnmarshalBodyReusable(c, &body); err != nil {
		return false
	}
	metadata, _ := body["metadata"].(map[string]any)
	for _, fields := range []map[string]any{body, metadata} {
		for _, name := range []string{"draft", "frames", "service_tier", "callback_url", "execution_expires_after", "camera_fixed", "watermark"} {
			if value := fields[name]; value != nil && value != false {
				return false
			}
		}
		mode, _ := fields["omni_reference_task_type"].(string)
		if mode != "" && mode != "auto" && mode != "reference" {
			return false
		}
	}
	duration := body["duration"]
	if value := body["seconds"]; value != nil {
		duration = value
	}
	if duration == nil {
		duration = metadata["duration"]
	}
	var seconds float64
	switch value := duration.(type) {
	case float64:
		seconds = value
	case string:
		seconds, _ = strconv.ParseFloat(value, 64)
	}
	if seconds < 4 || seconds > 15 || seconds != float64(int(seconds)) {
		return false
	}
	ratio, _ := body["ratio"].(string)
	if ratio == "" {
		ratio, _ = body["aspectRatio"].(string)
	}
	if ratio == "" {
		ratio, _ = metadata["ratio"].(string)
	}
	if ratio == "" {
		// Omitted ratios can ask Ark to infer the aspect from a reference.
		// Keep those requests on Ark, where the implicit default lives.
		return false
	}
	if !slices.Contains([]string{"21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}, ratio) {
		return false
	}
	// Do not turn Ark asset IDs or draft references into URLs for another API.
	for _, fields := range []map[string]any{body, metadata} {
		content, _ := fields["content"].([]any)
		for _, value := range content {
			item, _ := value.(map[string]any)
			role, _ := item["role"].(string)
			if role == "draft" || item["type"] == "draft_task" {
				return false
			}
			for _, name := range []string{"image_url", "video_url", "audio_url"} {
				source, _ := item[name].(map[string]any)
				if url, ok := source["url"].(string); ok && !isSD61MediaURL(url) {
					return false
				}
			}
		}
	}
	// Match Doubao's OpenAI video decoder. A single frame is used only
	// when no native content, image list or explicit metadata media wins.
	if c.Request.URL.Path == "/v1/videos" {
		_, nativeContent := body["content"].([]any)
		images, _ := body["images"].([]any)
		content, _ := metadata["content"].([]any)
		explicitMedia := slices.ContainsFunc(content, func(value any) bool {
			item, _ := value.(map[string]any)
			return item != nil && item["type"] != "text"
		})
		if !nativeContent && len(images) == 0 && !explicitMedia {
			frame := body["input_reference"]
			if frame == nil {
				frame = body["image"]
			}
			if url, ok := frame.(string); ok && !isSD61MediaURL(strings.TrimSpace(url)) {
				return false
			}
		}
	}
	for _, name := range []string{"firstImageUrl", "lastImageUrl"} {
		if url, ok := body[name].(string); ok && !isSD61MediaURL(url) {
			return false
		}
	}
	for _, name := range []string{"refImageUrls", "refVideoUrls", "refAudioUrls"} {
		if urls, ok := body[name].([]any); ok {
			for _, value := range urls {
				if url, ok := value.(string); !ok || !isSD61MediaURL(url) {
					return false
				}
			}
		}
	}
	return true
}

func isSD61MediaURL(url string) bool {
	return (strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://")) &&
		!strings.ContainsAny(url, " \t\r\n")
}
