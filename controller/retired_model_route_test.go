package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestRetiredModelInitialSelection(t *testing.T) {
	require.NoError(t, i18n.Init())
	setupCPAContractChannels(t, false)
	oldGroups, oldAuto := setting.UserUsableGroups2JSONString(), setting.AutoGroups2JsonString()
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(oldGroups))
		require.NoError(t, setting.UpdateAutoGroupsByJsonString(oldAuto))
	})
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"default","second":"second"}`))
	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["default","second"]`))
	for i, tc := range []struct {
		group, name string
		status      int
	}{
		{"default", "paused", common.ChannelStatusAutoDisabled},
		{"second", "auto-paused", common.ChannelStatusAutoDisabled},
		{"default", "withdrawn", common.ChannelStatusManuallyDisabled},
		{"private", "hidden", common.ChannelStatusEnabled},
		{"default", "gpt-4-gizmo-*", common.ChannelStatusAutoDisabled},
	} {
		ch := model.Channel{Id: 20 + i, Type: constant.ChannelTypeOpenAI, Group: tc.group, Models: tc.name, Status: tc.status}
		require.NoError(t, model.DB.Create(&ch).Error)
		require.NoError(t, model.DB.Create(&model.Ability{ChannelId: ch.Id, Group: tc.group, Model: tc.name, Enabled: tc.status == common.ChannelStatusEnabled}).Error)
	}
	for _, cached := range []bool{false, true} {
		common.MemoryCacheEnabled = cached
		model.InitChannelCache()
		for _, tc := range []struct {
			path, name, group string
			status            int
		}{
			{"/v1/chat/completions", "qwen3.5-plus", "default", 404},
			{"/v1/messages", "withdrawn", "default", 404},
			{"/v1/responses", "hidden", "auto", 404},
			{"/v1/chat/completions", "deepseek-ai/DeepSeek-R1-Distill-Qwen-7B", "default", 404},
			{"/v1beta/models/withdrawn:generateContent", "withdrawn", "default", 404},
			{"/v1/responses", "paused", "default", 503},
			{"/v1/responses", "auto-paused", "auto", 503},
			{"/v1/chat/completions", "gpt-4-gizmo-fixture", "default", 503},
		} {
			t.Run(fmt.Sprintf("cache=%t/%s/%s", cached, tc.path, tc.name), func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(fmt.Sprintf(`{"model":%q,"stream":true}`, tc.name)))
				c.Request.Header.Set("Content-Type", "application/json")
				c.Request.Header.Set("Accept-Language", "zh-CN")
				common.SetContextKey(c, constant.ContextKeyUsingGroup, tc.group)
				common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
				c.Set(common.RequestIdKey, "fixture-trace")
				middleware.Distribute()(c)
				require.True(t, c.IsAborted())
				require.Equal(t, tc.status, rec.Code, rec.Body.String())
				require.Zero(t, c.GetInt("channel_id"))
				require.Zero(t, c.GetInt("retry_attempt_no"))
				body := gjson.ParseBytes(rec.Body.Bytes())
				if tc.status == 404 {
					require.Equal(t, "model_not_found", body.Get("error.code").Str)
					require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
					require.Equal(t, "false", rec.Header().Get("X-Should-Retry"))
					require.Contains(t, body.Get("error.message").Str, "/v1/models")
					require.Contains(t, body.Get("error.message").Str, "fixture-trace")
					require.Contains(t, body.Get("error.message").Str, "已下架")
					require.NotContains(t, body.Raw, "private")
					if tc.path == "/v1/messages" {
						require.Equal(t, "error", body.Get("type").Str)
						require.Equal(t, "not_found_error", body.Get("error.type").Str)
					} else {
						require.Equal(t, "model", body.Get("error.param").Str)
					}
				} else {
					require.Empty(t, rec.Header().Get("X-Should-Retry"))
					require.NotContains(t, body.Raw, "已下架")
				}
			})
		}
	}
}

func TestRetiredModelDoesNotMaskTemporaryRouteFailures(t *testing.T) {
	require.NoError(t, i18n.Init())
	setupCPAContractChannels(t, false)
	common.MemoryCacheEnabled = true
	model.InitChannelCache()

	request := func(name string, socket bool, expected int) {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(fmt.Sprintf(`{"model":%q,"input":"fixture"}`, name)))
		c.Request.Header.Set("Content-Type", "application/json")
		common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
		if socket {
			common.SetContextKey(c, constant.ContextKeyResponsesWebSocket, &model.ResponsesSocketBinding{})
		}
		middleware.Distribute()(c)
		require.Equal(t, expected, rec.Code, rec.Body.String())
		require.True(t, c.IsAborted())
		require.Zero(t, c.GetInt("channel_id"))
		require.NotContains(t, rec.Body.String(), "abilities")
		if expected != 404 {
			require.NotContains(t, rec.Body.String(), "model_not_found")
			require.Empty(t, rec.Header().Get("X-Should-Retry"))
		}
	}
	// The model exists but this route only supports HTTP.
	request("gpt-5.6-sol", true, 426)
	request("gone", true, 404)

	// A route added after the last in-memory sync is not a retired model.
	late := model.Channel{Id: 91, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Models: "after-sync", Group: "default"}
	require.NoError(t, model.DB.Create(&late).Error)
	require.NoError(t, model.DB.Create(&model.Ability{ChannelId: late.Id, Enabled: true, Group: late.Group, Model: late.Models}).Error)
	request(late.Models, false, 503)
	require.NoError(t, model.DB.Migrator().DropTable(&model.Ability{}))
	request("gone", false, 503)
	common.MemoryCacheEnabled = false
	request("gone", false, 503)
}
