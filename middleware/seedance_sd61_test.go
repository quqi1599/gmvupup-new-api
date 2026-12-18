package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCCGSeedanceSD61Dispatch(t *testing.T) {
	sd61Base := "https://api.ccg-cli.site/v1"
	arkBase := "https://api.ccg-cli.site"
	setting := "{\"task_extend_plugin_keys\":[\"doubao\"]}"
	sd61 := &model.Channel{Id: 10, Type: constant.ChannelTypeNewAPI, BaseURL: &sd61Base, Setting: &setting}
	ark := &model.Channel{Id: 6, Type: constant.ChannelTypeNewAPI, BaseURL: &arkBase, Setting: &setting}
	const native = "/doubao/api/v3/contents/generations/tasks"
	const video = "/v1/videos"
	for _, tc := range []struct {
		name     string
		path     string
		fields   string
		eligible bool
	}{
		{"text", native, `"ratio":"16:9","duration":5`, true},
		{"legacy image", video, `"aspectRatio":"3:4","duration":4,"firstImageUrl":"https://cdn.example/frame.jpg"`, true},
		{"single frame URL", video, `"ratio":"16:9","seconds":5,"input_reference":"https://cdn.example/frame.jpg"`, true},
		{"single frame Ark asset", video, `"ratio":"16:9","seconds":5,"input_reference":"asset://frame"`, false},
		{"image fallback Ark asset", video, `"ratio":"16:9","seconds":5,"input_reference":null,"image":"asset://frame"`, false},
		{"preferred reference", video, `"ratio":"16:9","seconds":5,"input_reference":"https://cdn.example/frame.jpg","image":"asset://ignored"`, true},
		{"image list wins", video, `"ratio":"16:9","seconds":5,"input_reference":"asset://ignored","images":["https://cdn.example/frame.jpg"]`, true},
		{"explicit frame wins", video, `"ratio":"16:9","seconds":5,"input_reference":"asset://ignored","metadata":{"content":[{"type":"image_url","role":"first_frame","image_url":{"url":"https://cdn.example/frame.jpg"}}]}`, true},
		{"edit", native, `"ratio":"adaptive","duration":-1,"omni_reference_task_type":"edit"`, false},
		{"extend", native, `"metadata":{"ratio":"16:9","omni_reference_task_type":"extend"},"seconds":5`, false},
		{"asset", native, `"ratio":"16:9","duration":5,"content":[{"image_url":{"url":"asset://asset-id"}}]`, false},
		{"over fifteen", native, `"ratio":"16:9","duration":16`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader("{"+tc.fields+"}"))
			c.Request.Header.Set("Content-Type", "application/json")
			appendCCGSeedanceSD61Filter(c, "doubao-seedance-2.5")
			constraints := service.GetChannelConstraints(c)
			ok, _ := model.ChannelSatisfiesFilters(sd61, "doubao-seedance-2.5", constraints.Filters)
			require.Equal(t, tc.eligible, ok)
			ok, _ = model.ChannelSatisfiesFilters(ark, "doubao-seedance-2.5", constraints.Filters)
			require.True(t, ok)
		})
	}
}
