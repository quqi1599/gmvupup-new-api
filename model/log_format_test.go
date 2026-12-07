package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"

	"github.com/stretchr/testify/require"
)

// TestFormatUserLogsStripsQuotaSaturation verifies the admin-only quota
// saturation marker (nested under other.admin_info) is removed for non-admin
// log views, since formatUserLogs strips the whole admin_info object.
func TestFormatUserLogsStripsQuotaSaturation(t *testing.T) {
	other := common.MapToJsonStr(map[string]interface{}{
		"model_price": 0.004,
		"admin_info": map[string]interface{}{
			"upstream_response": types.UpstreamResponseDiagnostic{BodyPrefix: "json_like", ReadBytes: 100},
			"quota_saturation": map[string]interface{}{
				"op":      "QuotaFromDecimal",
				"kind":    "overflow",
				"clamped": common.MaxQuota,
			},
		},
	})
	logs := []*Log{{Other: other}}

	formatUserLogs(logs, 0)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	_, hasAdminInfo := parsed["admin_info"]
	require.False(t, hasAdminInfo, "admin_info (and nested quota_saturation) must be stripped for non-admin views")
	require.NotContains(t, logs[0].Other, "upstream_response")
	// Non-admin billing fields remain visible.
	require.Contains(t, parsed, "model_price")
}

func TestFormatUserLogsUsesCustomerManagedWebPricingNote(t *testing.T) {
	other := `{"managed_web":{"provider":"deepseek","search_requests":2,"fetch_requests":1,"cny_per_1k_calls":25}}`
	logs := []*Log{
		{
			Type:    LogTypeConsume,
			Content: "模型输出达到上限, 联网由 DeepSeek 执行，搜索与抓取按人民币官方价五倍计费，不叠加分组倍率",
			Quota:   187500,
			Other:   other,
		},
		{Type: LogTypeError, Content: "status_code=502, DeepSeek search returned HTTP 402"},
		{Type: LogTypeConsume, Content: "模型调用按量计费"},
	}

	formatUserLogs(logs, 0)

	require.Equal(t, "模型输出达到上限, 联网搜索与网页抓取按次计费", logs[0].Content)
	require.Equal(t, 187500, logs[0].Quota)
	require.JSONEq(t, other, logs[0].Other)
	require.Equal(t, "status_code=502, DeepSeek search returned HTTP 402", logs[1].Content)
	require.Equal(t, "模型调用按量计费", logs[2].Content)
}
