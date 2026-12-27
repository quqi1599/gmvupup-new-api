package router

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestWanClassroomSessionAndIsolation(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, model.DB.AutoMigrate(&model.UserSession{}, &model.UserAccessToken{}, &model.Task{}, &model.WanOrder{}, &model.AuditLog{}))
	oldSecret := common.SessionSecret
	common.SessionSecret = common.GetRandomString(40)
	t.Cleanup(func() { common.SessionSecret = oldSecret })
	u := model.User{Username: "studentwan", Status: common.UserStatusEnabled, AuthVersion: 1, Group: "default", Role: common.RoleCommonUser, Quota: 700000}
	require.NoError(t, model.DB.Create(&u).Error)
	session, err := service.CreateLoginSession(u.Id, "password", "127.0.0.1", "test")
	require.NoError(t, err)
	for i := range 5 {
		tk := model.Token{Id: i + 1, UserId: u.Id, Name: "student" + strconv.Itoa(i+1), Key: "must-remain-private" + strconv.Itoa(i), Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true, ModelLimitsEnabled: true, ModelLimits: "happywan"}
		switch i {
		case 1:
			tk.UserId = u.Id + 1
		case 2:
			tk.ModelLimits = "unrelated"
		case 3:
			tk.ExpiredTime = 1
		case 4:
			tk.UnlimitedQuota = false
			tk.Status = common.TokenStatusExhausted
		}
		require.NoError(t, model.DB.Create(&tk).Error)
	}
	task := model.Task{UserId: u.Id, TaskID: "task_known", Platform: "duoyuan_happywan", Action: "reference_to_video", Status: model.TaskStatusInProgress, Progress: "60%", Properties: model.Properties{OriginModelName: "happywan", Input: "private prompt"}, PrivateData: model.TaskPrivateData{TokenId: 1, UpstreamTaskID: "not-visible"}}
	require.NoError(t, model.DB.Create(&task).Error)
	router := gin.New()
	setWanClassroomRouter(router)
	call := func(method, path, key, body string, login bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/wan/"+path, strings.NewReader(body))
		if login {
			req.Header.Set("Authorization", "Bearer "+session.AccessToken)
		}
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("X-Wan-Token-Id", key)
		}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		return out
	}
	require.Equal(t, 401, call("GET", "keys", "", "", false).Code)
	keys := call("GET", "keys", "", "", true)
	require.Equal(t, 200, keys.Code, keys.Body.String())
	for _, hidden := range []string{"must-remain-private", "student2", "student3", "student4"} {
		require.NotContains(t, keys.Body.String(), hidden)
	}
	require.Contains(t, keys.Body.String(), "student1")
	require.Contains(t, keys.Body.String(), "student5")
	for _, other := range []string{"2", "3", "4"} {
		require.Equal(t, 403, call("GET", "tasks", other, "", true).Code)
	}
	history := call("GET", "tasks", "1", "", true)
	require.Equal(t, 200, history.Code, history.Body.String())
	require.Contains(t, history.Body.String(), "task_known")
	require.NotContains(t, history.Body.String(), "private prompt")
	require.NotContains(t, history.Body.String(), "not-visible")
	require.Equal(t, 200, call("GET", "videos/task_known", "1", "", true).Code)
	require.Equal(t, 409, call("GET", "videos/task_known/content", "1", "", true).Code)
	require.Equal(t, 404, call("GET", "videos/task_known/content", "5", "", true).Code)
	require.Equal(t, 403, call("POST", "files", "5", "", true).Code)
	require.Equal(t, 400, call("POST", "videos", "1", `{"model":"happywan"}`, true).Code)
	var n int64
	require.NoError(t, model.DB.Model(&model.WanOrder{}).Count(&n).Error)
	require.Zero(t, n)
}
