package router

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type tokenHub3DTransport func(*http.Request) (*http.Response, error)

func (f tokenHub3DTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTokenHub3DNativeTaskLifecycle(t *testing.T) {
	const publicModel = "test-hy3d-36"
	const upstreamTaskID = "1357237233311637504"
	const key = "tokenhub-fixture-key"
	const asset = "https://assets.example.com/result.glb?signature=fixture"
	user, token := setupJevRelayTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Task{}))
	priceConfig := ratio_setting.ModelPrice2JSONString()
	adaptorFactory := service.GetTaskAdaptorFunc
	t.Cleanup(func() {
		service.GetTaskAdaptorFunc = adaptorFactory
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(priceConfig))
	})
	service.GetTaskAdaptorFunc = func(platform constant.TaskPlatform) service.TaskPollingAdaptor {
		return relay.GetTaskAdaptor(platform)
	}
	common.RetryTimes = 2
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{}`))
	mapping := `{"test-hy3d-36":"hy-3d-3.6"}`
	ch := model.Channel{
		Name: "hy3d-fixture", Type: constant.ChannelTypeTokenHub3D, Key: key, Group: "default",
		Status: common.ChannelStatusEnabled, Models: publicModel, ModelMapping: &mapping,
	}
	require.NoError(t, model.DB.Create(&ch).Error)
	require.NoError(t, model.DB.Create(&model.Ability{ChannelId: ch.Id, Model: publicModel, Group: "default", Enabled: true}).Error)
	// Even if the same alias exists on a text channel, native submissions must
	// select the 3D channel before any billing or provider request.
	text := model.Channel{Name: "wrong-protocol", Type: constant.ChannelTypeOpenAI, Key: "text-fixture", Group: "default", Status: common.ChannelStatusEnabled, Models: publicModel}
	require.NoError(t, model.DB.Create(&text).Error)
	require.NoError(t, model.DB.Create(&model.Ability{ChannelId: text.Id, Model: publicModel, Group: "default", Enabled: true}).Error)
	stranger := model.User{Username: "3d-stranger", AffCode: "3d-foreign-aff", Status: common.UserStatusEnabled, Group: "default", Quota: 50000}
	require.NoError(t, model.DB.Create(&stranger).Error)
	strangerToken := model.Token{UserId: stranger.Id, Key: "3dstrangerfixture", Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true}
	require.NoError(t, model.DB.Create(&strangerToken).Error)

	submitCalls, queryCalls := 0, 0
	submitStatus := http.StatusOK
	submitBody := `{"id":"1357237233311637504","object":"3d_job","created_at":1795766400,"status":"queued","request_id":"submit-fixture"}`
	queryBody := `{"object":"3d_job","status":"completed","completed_at":1795766460,"request_id":"poll-fixture","data":[{"type":"glb","url":"https://assets.example.com/result.glb?signature=fixture","preview_image_url":"https://assets.example.com/preview.png"}]}`
	client := service.GetHttpClient()
	transport := client.Transport
	t.Cleanup(func() { client.Transport = transport })
	client.Transport = tokenHub3DTransport(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPost, req.Method)
		require.Equal(t, "tokenhub.tencentmaas.com", req.URL.Host)
		require.Equal(t, "https", req.URL.Scheme)
		require.Equal(t, "Bearer "+key, req.Header.Get("Authorization"))
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.Equal(t, constant.TokenHub3DModel, gjson.GetBytes(body, "model").Str)
		var response string
		status := http.StatusOK
		switch req.URL.Path {
		case constant.TokenHub3DSubmitPath:
			submitCalls++
			require.Equal(t, "false", gjson.GetBytes(body, "enable_pbr").Raw)
			require.Equal(t, "0", gjson.GetBytes(body, "ao_strength").Raw)
			require.Equal(t, "back", gjson.GetBytes(body, "multi_view_images.0.view_type").Str)
			response = submitBody
			status = submitStatus
		case constant.TokenHub3DQueryPath:
			queryCalls++
			require.Equal(t, upstreamTaskID, gjson.GetBytes(body, "id").Str)
			response = queryBody
		default:
			t.Fatalf("unexpected outbound path: %s", req.URL.Path)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(response)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
	})

	router := gin.New()
	SetRelayRouter(router)
	SetVideoRouter(router)
	post := func(path, bearer, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	const payload = `{"model":"test-hy3d-36","image_url":"https://assets.example.com/front.png","multi_view_images":[{"view_type":"back","view_image_url":"https://assets.example.com/back.png"}],"enable_pbr":false,"ao_strength":0}`
	require.Equal(t, http.StatusUnauthorized, post(constant.TokenHub3DSubmitPath, "", payload).Code)
	require.Equal(t, http.StatusBadRequest, post(constant.TokenHub3DSubmitPath, token.Key, payload).Code)
	require.Zero(t, submitCalls)
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"test-hy3d-36":0.01}`))
	invalid := post(constant.TokenHub3DSubmitPath, token.Key, `{"model":"test-hy3d-36","prompt":"text only"}`)
	require.Equal(t, http.StatusBadRequest, invalid.Code, invalid.Body.String())
	require.Zero(t, submitCalls)

	submit := func() model.Task {
		result := post(constant.TokenHub3DSubmitPath, token.Key, payload)
		require.Equal(t, http.StatusOK, result.Code, result.Body.String())
		var accepted dto.TokenHub3DJob
		require.NoError(t, common.Unmarshal(result.Body.Bytes(), &accepted))
		require.Equal(t, gjson.Get(submitBody, "status").Str, accepted.Status)
		require.NotEmpty(t, accepted.ID)
		require.NotEqual(t, upstreamTaskID, accepted.ID)
		task, found, err := model.GetByTaskId(user.Id, accepted.ID)
		require.NoError(t, err)
		require.True(t, found, "receipt must be returned after persistence")
		require.Equal(t, upstreamTaskID, task.GetUpstreamTaskID())
		require.Equal(t, ch.Id, task.ChannelId)
		require.Equal(t, model.TokenHub3DKeyFingerprint(key), task.PrivateData.TokenHub3DKey)
		require.Empty(t, task.PrivateData.Key)
		require.Equal(t, 5000, task.Quota)
		require.True(t, task.PrivateData.BillingContext.PerCallBilling)
		return *task
	}
	poll := func(task model.Task) error {
		return service.DispatchPlatformUpdateContext(context.Background(), constant.TaskPlatformTokenHub3D,
			map[int][]string{ch.Id: {task.TaskID}}, map[string]*model.Task{task.TaskID: &task})
	}
	assertQuota := func(quota int) {
		var wallet model.User
		require.NoError(t, model.DB.First(&wallet, user.Id).Error)
		require.Equal(t, quota, wallet.Quota)
		var storedToken model.Token
		require.NoError(t, model.DB.First(&storedToken, token.Id).Error)
		require.Equal(t, token.RemainQuota-(user.Quota-quota), storedToken.RemainQuota)
	}

	first := submit()
	require.Equal(t, 1, submitCalls)
	assertQuota(user.Quota - 5000)
	query, _ := common.Marshal(map[string]string{"id": first.TaskID})
	queued := post(constant.TokenHub3DQueryPath, token.Key, string(query))
	require.Equal(t, "queued", gjson.Get(queued.Body.String(), "status").Str)
	require.Equal(t, http.StatusNotFound, post(constant.TokenHub3DQueryPath, strangerToken.Key, string(query)).Code)
	require.Equal(t, http.StatusNotFound, post(constant.TokenHub3DQueryPath, token.Key, `{"id":"1357237233311637504"}`).Code)
	require.Zero(t, queryCalls)
	require.NoError(t, model.DB.Model(&ch).Update("key", "rotated-key").Error)
	require.ErrorContains(t, poll(first), "original TokenHub 3D task credential")
	require.Zero(t, queryCalls)
	require.NoError(t, model.DB.Model(&ch).Update("key", key).Error)
	require.NoError(t, poll(first))
	done := post(constant.TokenHub3DQueryPath, token.Key, string(query))
	require.Equal(t, http.StatusOK, done.Code, done.Body.String())
	require.Equal(t, "completed", gjson.Get(done.Body.String(), "status").Str)
	require.Equal(t, asset, gjson.Get(done.Body.String(), "data.0.url").Str)
	require.Equal(t, 1, queryCalls)
	assertQuota(user.Quota - 5000)
	require.NoError(t, model.DB.Model(&model.Token{}).Where("id = ?", token.Id).Updates(map[string]any{"status": common.TokenStatusExhausted, "remain_quota": 0}).Error)
	require.Equal(t, http.StatusOK, post(constant.TokenHub3DQueryPath, token.Key, string(query)).Code)
	require.Equal(t, http.StatusUnauthorized, post(constant.TokenHub3DSubmitPath, token.Key, payload).Code)
	require.NoError(t, model.DB.Model(&model.Token{}).Where("id = ?", token.Id).Update("status", common.TokenStatusDisabled).Error)
	require.Equal(t, http.StatusUnauthorized, post(constant.TokenHub3DQueryPath, token.Key, string(query)).Code)
	require.NoError(t, model.DB.Model(&model.Token{}).Where("id = ?", token.Id).Updates(map[string]any{"status": common.TokenStatusEnabled, "remain_quota": token.RemainQuota - 5000}).Error)

	submitBody = strings.Replace(submitBody, `"queued"`, `"completed"`, 1)
	failed := submit()
	failedQuery, _ := common.Marshal(map[string]string{"id": failed.TaskID})
	waiting := post(constant.TokenHub3DQueryPath, token.Key, string(failedQuery))
	require.Equal(t, "in_progress", gjson.Get(waiting.Body.String(), "status").Str)
	const vendorRequestID = "89f17d18-17ac-4c8e-b15d-4e57a3ea6db5"
	queryBody = `{"object":"3d_job","status":"failed","request_id":"` + vendorRequestID + `","error":{"code":"FailedOperation.JobNotFound","message":"private upstream error details"}}`
	pollErr := poll(failed)
	require.ErrorContains(t, pollErr, "FailedOperation.JobNotFound")
	require.ErrorContains(t, pollErr, vendorRequestID)
	require.NotContains(t, pollErr.Error(), "private upstream error details")
	stillWaiting := post(constant.TokenHub3DQueryPath, token.Key, string(failedQuery))
	require.Equal(t, "in_progress", gjson.Get(stillWaiting.Body.String(), "status").Str)
	assertQuota(user.Quota - 10000)
	queryBody = `{"object":"3d_job","status":"failed","error":{"message":"private upstream error details"}}`
	require.NoError(t, poll(failed))
	require.NoError(t, poll(failed)) // A stale concurrent poll cannot refund twice.
	assertQuota(user.Quota - 5000)
	failure := post(constant.TokenHub3DQueryPath, token.Key, string(failedQuery))
	require.Equal(t, "failed", gjson.Get(failure.Body.String(), "status").Str)
	require.NotContains(t, failure.Body.String(), "private upstream error details")

	submitBody = `{"object":"3d_job","status":"failed","error":{"code":"FailedOperation.InvalidImage","message":"private upstream error details"}}`
	malformed := post(constant.TokenHub3DSubmitPath, token.Key, payload)
	require.Equal(t, http.StatusBadGateway, malformed.Code, malformed.Body.String())
	require.Equal(t, "FailedOperation.InvalidImage", gjson.Get(malformed.Body.String(), "data.upstream_code").Str)
	require.NotContains(t, malformed.Body.String(), "private upstream error details")
	require.Equal(t, 3, submitCalls, "invalid acknowledgment from an accepted submit must never be replayed")
	requireRefund := func() {
		t.Helper()
		require.Eventually(t, func() bool {
			var wallet model.User
			var storedToken model.Token
			return model.DB.First(&wallet, user.Id).Error == nil && wallet.Quota == user.Quota-5000 &&
				model.DB.First(&storedToken, token.Id).Error == nil && storedToken.RemainQuota == token.RemainQuota-5000
		}, time.Second, 10*time.Millisecond)
	}
	requireRefund()

	submitStatus = http.StatusPaymentRequired
	submitBody = `{"request_id":"` + vendorRequestID + `","error":{"code":401007,"message":"private upstream error details"}}`
	rejected := post(constant.TokenHub3DSubmitPath, token.Key, payload)
	require.Equal(t, http.StatusPaymentRequired, rejected.Code)
	require.Equal(t, "401007", gjson.Get(rejected.Body.String(), "data.upstream_code").Str)
	require.Equal(t, vendorRequestID, gjson.Get(rejected.Body.String(), "data.upstream_request_id").Str)
	require.Contains(t, rejected.Body.String(), "no free trial")
	require.NotContains(t, rejected.Body.String(), "private upstream error details")
	require.Equal(t, 4, submitCalls)
	requireRefund()
}
