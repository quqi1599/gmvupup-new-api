package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRelayRouterRegistersClaudeCountTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetRelayRouter(engine)
	for _, route := range engine.Routes() {
		if route.Method == http.MethodPost && route.Path == "/v1/messages/count_tokens" {
			return
		}
	}
	t.Fatal("POST /v1/messages/count_tokens is not registered")
}

func TestAgentDiscoveryAndCountTokenRoutes(t *testing.T) {
	setupAgentRouteTestDB(t)
	user := model.User{Username: "agent-route-user", Status: common.UserStatusEnabled, Group: "default", Quota: 100}
	require.NoError(t, model.DB.Create(&user).Error)
	require.NoError(t, model.DB.Create(&model.Token{
		UserId: user.Id, Key: "agenttestroutekey", Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true,
	}).Error)

	engine := gin.New()
	SetRelayRouter(engine)

	t.Run("Gemini query key lists models", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/v1/models?key=agenttestroutekey", nil)
		engine.ServeHTTP(recorder, request)
		require.Equal(t, http.StatusOK, recorder.Code)
		var payload map[string]any
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
		require.Contains(t, payload, "models")
		require.NotContains(t, payload, "error")
	})

	t.Run("count tokens is authenticated and local", func(t *testing.T) {
		body := `{"model":"claude-haiku-4-5","messages":[{"role":"user","content":"count"}]}`
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", strings.NewReader(body))
		request.Header.Set("x-api-key", "agenttestroutekey")
		request.Header.Set("anthropic-version", "2023-06-01")
		request.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(recorder, request)
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		var payload map[string]any
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
		require.Greater(t, payload["input_tokens"].(float64), float64(0))
	})

	t.Run("count tokens rejects missing token", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", strings.NewReader(`{"model":"claude-test"}`))
		engine.ServeHTTP(recorder, request)
		require.NotEqual(t, http.StatusOK, recorder.Code)
	})
}

func setupAgentRouteTestDB(t *testing.T) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	originalIsMasterNode := common.IsMasterNode
	originalRedisEnabled := common.RedisEnabled
	originalSQLitePath := common.SQLitePath
	originalMainDatabaseType := common.MainDatabaseType()
	originalLogDatabaseType := common.LogDatabaseType()
	originalSQLDSN, hadSQLDSN := os.LookupEnv("SQL_DSN")

	common.IsMasterNode = false
	common.RedisEnabled = false
	common.SQLitePath = fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	require.NoError(t, os.Setenv("SQL_DSN", "local"))
	require.NoError(t, model.InitDB())
	model.LOG_DB = model.DB
	require.NoError(t, model.DB.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{}, &model.Ability{}))

	t.Cleanup(func() {
		if sqlDB, err := model.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
		common.IsMasterNode = originalIsMasterNode
		common.RedisEnabled = originalRedisEnabled
		common.SQLitePath = originalSQLitePath
		common.SetDatabaseTypes(originalMainDatabaseType, originalLogDatabaseType)
		if hadSQLDSN {
			require.NoError(t, os.Setenv("SQL_DSN", originalSQLDSN))
		} else {
			require.NoError(t, os.Unsetenv("SQL_DSN"))
		}
	})
}

func TestModelDiscoveryQualifiedIDAndWithdrawal(t *testing.T) {
	previousDB, previousLogDB, previousCache := model.DB, model.LOG_DB, common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { model.DB, model.LOG_DB, common.MemoryCacheEnabled = previousDB, previousLogDB, previousCache })
	setupAgentRouteTestDB(t)
	require.NoError(t, i18n.Init())
	const name = "provider/model-id"
	user := model.User{Username: "model-discovery", Group: "default", Status: common.UserStatusEnabled, Quota: 100, Setting: `{"accept_unset_model_ratio_model":true}`}
	require.NoError(t, model.DB.Create(&user).Error)
	token := model.Token{UserId: user.Id, Key: "modeldiscoveryfixture", Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true, ModelLimitsEnabled: true, ModelLimits: name + ",gpt-4o"}
	require.NoError(t, model.DB.Create(&token).Error)
	channel := model.Channel{Name: "fixture", Status: common.ChannelStatusEnabled, Models: name, Group: "default"}
	require.NoError(t, model.DB.Create(&channel).Error)
	require.NoError(t, model.DB.Create(&model.Ability{Group: "default", Model: name, ChannelId: channel.Id, Enabled: true}).Error)

	engine := gin.New()
	SetRelayRouter(engine)
	get := func(path, auth string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/models"+path, nil)
		switch auth {
		case "openai":
			req.Header.Set("Authorization", "Bearer "+token.Key)
		case "anthropic":
			req.Header.Set("x-api-key", token.Key)
			req.Header.Set("anthropic-version", "2023-06-01")
		case "gemini":
			req.Header.Set("x-goog-api-key", token.Key)
		}
		engine.ServeHTTP(rec, req)
		return rec
	}
	require.Equal(t, http.StatusUnauthorized, get("/"+name, "").Code)
	for _, path := range []string{"", "/", "/" + name, "/provider%2Fmodel-id"} {
		rec := get(path, "openai")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), `"id":"provider/model-id"`)
		require.NotContains(t, rec.Body.String(), "gpt-4o")
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	}
	require.Contains(t, get("/"+name, "anthropic").Body.String(), `"display_name":"provider/model-id"`)
	require.Contains(t, get("/"+name, "gemini").Body.String(), `"displayName":"provider/model-id"`)
	require.Equal(t, http.StatusNotFound, get("/gpt-4o", "openai").Code)
	require.NoError(t, model.DB.Model(&channel).Update("status", common.ChannelStatusManuallyDisabled).Error)
	require.NotContains(t, get("", "openai").Body.String(), name)
	for _, auth := range []string{"openai", "anthropic", "gemini"} {
		rec := get("/"+name, auth)
		require.Equal(t, http.StatusNotFound, rec.Code)
		require.Equal(t, "false", rec.Header().Get("X-Should-Retry"))
		require.Contains(t, rec.Body.String(), "model_not_found")
		if auth == "anthropic" {
			require.Contains(t, rec.Body.String(), "not_found_error")
		}
	}

	// The same authenticated key must get a permanent miss on generation,
	// before quota reservation, even with the old name still on its allowlist.
	require.NoError(t, model.DB.AutoMigrate(&model.TokenProtectedChannelBan{}))
	for _, path := range []string{"/v1/messages", "/v1/chat/completions", "/v1/responses"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"provider/model-id","messages":[{"role":"user","content":"test"}],"input":"test"}`))
		req.Header.Set("Authorization", "Bearer "+token.Key)
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "model_not_found")
		require.Equal(t, "false", rec.Header().Get("X-Should-Retry"))
	}
	var after model.User
	var afterKey model.Token
	require.NoError(t, model.DB.First(&after, user.Id).Error)
	require.NoError(t, model.DB.First(&afterKey, token.Id).Error)
	require.Equal(t, user.Quota, after.Quota)
	require.Equal(t, user.UsedQuota, after.UsedQuota)
	require.Equal(t, token.UsedQuota, afterKey.UsedQuota)
}
