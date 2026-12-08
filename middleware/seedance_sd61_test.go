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
	for _, tc := range []struct {
		name     string
		fields   string
		eligible bool
	}{
		{"text", "\"ratio\":\"16:9\",\"duration\":5", true},
		{"legacy image", "\"aspectRatio\":\"3:4\",\"duration\":4,\"firstImageUrl\":\"https://cdn.example/frame.jpg\"", true},
		{"edit", "\"ratio\":\"adaptive\",\"duration\":-1,\"omni_reference_task_type\":\"edit\"", false},
		{"extend", "\"metadata\":{\"ratio\":\"16:9\",\"omni_reference_task_type\":\"extend\"},\"seconds\":5", false},
		{"asset", "\"ratio\":\"16:9\",\"duration\":5,\"content\":[{\"image_url\":{\"url\":\"asset://asset-id\"}}]", false},
		{"over fifteen", "\"ratio\":\"16:9\",\"duration\":16", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/doubao/api/v3/contents/generations/tasks", strings.NewReader("{"+tc.fields+"}"))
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
