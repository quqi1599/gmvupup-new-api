package relay

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestClaudeProviderFailureSettlesOnlyDeliveredOutput(t *testing.T) {
	service.InitHttpClient()
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldRedis, oldBatch, oldLog, oldExport := common.RedisEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "claude-partial.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	model.DB, model.LOG_DB = db, db
	common.RedisEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled = false, false, true, false
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.RedisEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled = oldRedis, oldBatch, oldLog, oldExport
		_ = sqlDB.Close()
	})
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{}, &model.Log{}))

	const initialQuota = 10_000
	const opened = "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_fixture\",\"model\":\"claude-fixture\",\"usage\":{\"input_tokens\":2,\"cache_read_input_tokens\":4,\"output_tokens\":0}}}\n\n"
	const delivered = "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"fixture\"}}\n\n" +
		"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n"
	const failed = "data: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"fixture failure\"}}\n\n"
	for _, tc := range []struct {
		name, payload string
		charge        int
	}{
		{name: "metadata"},
		{name: "partial", payload: delivered, charge: 6}, // 2 new input + 4 × .25 cached + 3 output
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, info, calls := newConvertedResponsesFixture(t, convertedResponsesCase{
				name: tc.name, body: opened + tc.payload + failed, upstreamPath: "/v1/messages", allowWrites: -1,
			})
			c.Request.URL.Path = "/v1/responses"
			info.RelayFormat, info.RelayMode = types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses
			info.OriginModelName, info.RequestURLPath = "claude-fixture", c.Request.URL.Path
			info.Request = &dto.OpenAIResponsesRequest{Model: "claude-fixture", Stream: common.GetPointer(true), Input: []byte(`"fixture"`)}
			user := &model.User{Username: "claude-" + tc.name, AffCode: "claude-" + tc.name, Status: common.UserStatusEnabled, Quota: initialQuota}
			require.NoError(t, db.Create(user).Error)
			token := &model.Token{UserId: user.Id, Name: "fixture", Key: "fixture-" + tc.name, Status: common.TokenStatusEnabled, RemainQuota: initialQuota, ExpiredTime: -1}
			require.NoError(t, db.Create(token).Error)
			ch := &model.Channel{Name: "fixture", Type: constant.ChannelTypeAnthropic}
			require.NoError(t, db.Create(ch).Error)
			common.SetContextKey(c, constant.ContextKeyChannelId, ch.Id)
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeAnthropic)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, info.OriginModelName)
			info.UserId, info.TokenId, info.TokenKey = user.Id, token.Id, token.Key
			info.UserSetting = dto.UserSetting{BillingPreference: "wallet_only", QuotaWarningThreshold: 1}
			info.PriceData = types.PriceData{ModelRatio: 1, CompletionRatio: 1, CacheRatio: 0.25, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1}}
			require.Nil(t, service.PreConsumeBilling(c, 100, info))

			apiErr := ResponsesHelper(c, info)
			require.NotNil(t, apiErr)
			require.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
			require.Equal(t, types.ErrorCode("overloaded_error"), apiErr.GetErrorCode())
			require.EqualValues(t, 1, calls.Load())
			require.False(t, info.ShouldRecordChannelSuccess())
			require.Equal(t, tc.charge == 0, info.Billing.NeedsRefund())
			info.Billing.Refund(c)
			info.Billing.Refund(c)

			var logs []model.Log
			require.NoError(t, db.Where("user_id = ? AND type = ?", user.Id, model.LogTypeConsume).Find(&logs).Error)
			if tc.charge == 0 {
				require.Empty(t, logs)
			} else {
				require.Len(t, logs, 1)
				require.Equal(t, tc.charge, logs[0].Quota)
				var other struct {
					Outcome       *relaycommon.ResponsesOutcome `json:"generation_outcome"`
					ModelTerminal *relaycommon.ResponsesOutcome `json:"responses_outcome"`
				}
				require.NoError(t, common.UnmarshalJsonStr(logs[0].Other, &other))
				require.NotNil(t, other.Outcome)
				require.Equal(t, "failed", other.Outcome.State)
				require.Nil(t, other.ModelTerminal)
				require.Equal(t, "reported", other.Outcome.OutputTokensSource)
			}
			require.Eventually(t, func() bool {
				var u model.User
				var tok model.Token
				return db.First(&u, user.Id).Error == nil && db.First(&tok, token.Id).Error == nil &&
					u.Quota == initialQuota-tc.charge && u.UsedQuota == tc.charge &&
					tok.RemainQuota == initialQuota-tc.charge && tok.UsedQuota == tc.charge
			}, time.Second, time.Millisecond)
		})
	}
}
