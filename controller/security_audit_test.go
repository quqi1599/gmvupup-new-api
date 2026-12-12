package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func securityAuditRouter(t *testing.T) *gin.Engine {
	t.Helper()
	t.Setenv("LOGIN_TRUSTED_PROXY_CIDRS", "10.1.0.0/16")
	engine := gin.New()
	engine.Use(middleware.RequestId(), middleware.SecurityAudit())
	return engine
}

func securityAuditEntries(t *testing.T, count int) []model.SecurityEvent {
	t.Helper()
	var logs []model.Log
	require.NoError(t, model.LOG_DB.Where("type = ?", model.LogTypeSystem).Order("id").Find(&logs).Error)
	require.Len(t, logs, count)
	events := make([]model.SecurityEvent, len(logs))
	for i, log := range logs {
		require.Zero(t, log.UserId)
		require.Zero(t, log.TokenId)
		raw, err := common.Marshal(log)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "private-sentinel")
		require.NotContains(t, string(raw), "203.0.113.7")
		var meta struct {
			Event model.SecurityEvent `json:"admin_info"`
		}
		require.NoError(t, common.UnmarshalJsonStr(log.Other, &meta))
		require.NotEmpty(t, meta.Event.AttemptID)
		require.Equal(t, log.AttemptId, meta.Event.AttemptID)
		events[i] = meta.Event
	}
	return events
}

func TestSecurityAuditKeyViewRecordsBusinessOutcomeWithoutSecrets(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	own := seedToken(t, db, 71, "private-sentinel-name", "private-sentinel-key")
	foreign := seedToken(t, db, 72, "private-sentinel-name", "private-sentinel-key2")
	engine := securityAuditRouter(t)
	engine.POST("/api/token/:id/key", func(c *gin.Context) {
		c.Set("id", 71)
		c.Set("role", common.RoleCommonUser)
		c.Set("username", "private-sentinel-username")
		GetTokenKey(c)
	})
	for _, token := range []*model.Token{own, foreign} {
		r := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/token/%d/key?secret=private-sentinel", token.Id), strings.NewReader("private-sentinel-body"))
		r.RemoteAddr = "10.1.0.7:1234"
		r.Header.Set("X-Forwarded-For", "10.2.0.3, 203.0.113.7, 10.1.0.8")
		r.Header.Set(common.RequestIdKey, "private-sentinel-id")
		r.Header.Set("Authorization", "Bearer private-sentinel-bearer")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, token == own, strings.Contains(w.Body.String(), "private-sentinel-key"))
	}
	events := securityAuditEntries(t, 2)
	require.True(t, events[0].Success)
	require.False(t, events[1].Success)
	require.Equal(t, 71, events[0].TargetID)
	require.Zero(t, events[1].TargetID)
	for i, e := range events {
		require.Equal(t, 71, e.ActorID)
		require.Equal(t, "token.key_view", e.Action)
		require.Equal(t, []int{own.Id, foreign.Id}[i], e.TokenID)
		require.Equal(t, common.GenerateHMAC("security-audit-ip:203.0.113.7")[:20], e.Source)
	}
	logs, err := model.GetLogByTokenId(own.Id)
	require.NoError(t, err)
	require.Empty(t, logs)
}

func TestSecurityAuditLoginOnlyAfterSessionSave(t *testing.T) {
	db := setupInternalTokenControllerTestDB(t)
	user := seedInternalUser(t, db, 71, common.RoleCommonUser, "default", "private-sentinel-token")
	engine := securityAuditRouter(t)
	engine.Use(sessions.Sessions("security-audit", cookie.NewStore([]byte("local-test-only"))))
	engine.POST("/api/user/login", func(c *gin.Context) {
		securityOperation(c).Skip = true
		c.Status(http.StatusOK)
	})
	engine.POST("/api/user/login/2fa", func(c *gin.Context) { setupLogin(user, c) })
	for _, path := range []string{"/api/user/login", "/api/user/login/2fa"} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader("private-sentinel-password")))
		require.Equal(t, http.StatusOK, w.Code)
	}
	events := securityAuditEntries(t, 1)
	require.Equal(t, "login.2fa", events[0].Action)
	require.True(t, events[0].Success)
	require.Equal(t, user.Id, events[0].ActorID)
}

func TestSecurityAuditQuotaPreservesUserNoticeAndFailure(t *testing.T) {
	db := setupInternalTokenControllerTestDB(t)
	user := seedInternalUser(t, db, 71, common.RoleCommonUser, "default", "private-sentinel-token")
	engine := securityAuditRouter(t)
	engine.POST("/api/user/manage", func(c *gin.Context) {
		c.Set("id", 91)
		c.Set("role", common.RoleAdminUser)
		ManageUser(c)
	})
	for _, value := range []int{100, 0} {
		w := httptest.NewRecorder()
		body := fmt.Sprintf(`{"id":71,"mode":"add","action":"add_quota","value":%d}`, value)
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/user/manage", strings.NewReader(body)))
		require.Equal(t, http.StatusOK, w.Code)
	}
	events := securityAuditEntries(t, 2)
	require.True(t, events[0].Success)
	require.Equal(t, 91, events[0].ActorID)
	require.Equal(t, user.Id, events[0].TargetID)
	require.Equal(t, &model.UserQuotaAdjustment{Before: 0, After: 100}, events[0].QuotaChange)
	require.False(t, events[1].Success)
	require.Nil(t, events[1].QuotaChange)
	var notices []model.Log
	require.NoError(t, db.Where("user_id = ?", user.Id).Find(&notices).Error)
	require.Len(t, notices, 1)
	require.Equal(t, model.LogTypeManage, notices[0].Type)
	require.Contains(t, notices[0].Other, events[0].AttemptID)
}

func TestSecurityAuditDownloadDistinguishesFileAndErrorBytes(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	dir := t.TempDir()
	t.Setenv("LOG_EXPORT_DIR", dir)
	data := []byte("private-sentinel-test-data")
	job := model.LogExportJob{Id: "private-sentinel-job", UserId: 71, TokenId: 72,
		Status: model.LogExportJobStatusSucceeded, FilePath: filepath.Join(dir, "test.csv.gz"),
		FileName: "test.csv.gz", FileSize: int64(len(data)), DownloadToken: "private-sentinel-secret"}
	require.NoError(t, os.WriteFile(job.FilePath, data, 0600))
	require.NoError(t, db.Create(&job).Error)
	engine := securityAuditRouter(t)
	engine.GET("/api/log/token/export-jobs/:id/download", DownloadTokenLogExportJob)
	target := "/api/log/token/export-jobs/" + job.Id + "/download?download_token=" + job.DownloadToken
	for _, header := range []string{"", "bytes=0-4", "bytes=500-600", "missing"} {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		if header == "missing" {
			require.NoError(t, os.Remove(job.FilePath))
		} else if header != "" {
			r.Header.Set("Range", header)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		if header == "" {
			require.Equal(t, data, w.Body.Bytes())
		}
	}
	events := securityAuditEntries(t, 4)
	for i, e := range events {
		require.Equal(t, 71, e.TargetID)
		require.Equal(t, 72, e.TokenID)
		require.Zero(t, e.ActorID)
		require.Equal(t, "download_token", e.AuthMethod)
		require.NotEmpty(t, e.JobRef)
		require.Equal(t, events[0].JobRef, e.JobRef)
		require.Equal(t, i < 2, e.Success)
		require.NotNil(t, e.Bytes)
		require.Equal(t, []int64{job.FileSize, 5, 0, 0}[i], *e.Bytes)
	}
}

func TestSecurityAuditExportsKeepJobOwnershipAndRowCount(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	seedTokenLogsForGetLogByKey(t, 7)
	job := model.LogExportJob{Id: "private-sentinel-job", UserId: 1, TokenId: 7,
		Status: model.LogExportJobStatusQueued, DownloadToken: "private-sentinel-secret"}
	require.NoError(t, db.Create(&job).Error)
	engine := securityAuditRouter(t)
	engine.Use(func(c *gin.Context) {
		c.Set("id", 1)
		c.Set("token_id", 7)
		c.Next()
	})
	engine.POST("/api/log/token/export-jobs", CreateTokenLogExportJob)
	engine.GET("/api/log/token/export", ExportLogByKey)
	for _, end := range []string{"2678402", "40"} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/log/token/export-jobs?start_timestamp=1&end_timestamp="+end, nil))
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/log/token/export?start_timestamp=20&end_timestamp=40", nil))
	events := securityAuditEntries(t, 3)
	for _, e := range events {
		require.Equal(t, 1, e.ActorID)
		require.Equal(t, 1, e.TargetID)
		require.Equal(t, 7, e.TokenID)
		require.Equal(t, "api_key", e.AuthMethod)
	}
	require.False(t, events[0].Success)
	require.Equal(t, http.StatusBadRequest, events[0].HTTPStatus)
	require.Equal(t, "log.export_create", events[0].Action)
	require.True(t, events[1].Success)
	require.Equal(t, "log.export_reuse", events[1].Action)
	require.Equal(t, common.GenerateHMAC("log-export:" + job.Id)[:24], events[1].JobRef)
	require.True(t, events[2].Success)
	require.Equal(t, "log.export", events[2].Action)
	require.NotNil(t, events[2].Rows)
	require.Equal(t, 3, *events[2].Rows)
	require.NotNil(t, events[2].Bytes)
	require.Equal(t, int64(w.Body.Len()), *events[2].Bytes)
}
