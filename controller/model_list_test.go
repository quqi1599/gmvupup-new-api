package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type listModelsResponse struct {
	Success bool               `json:"success"`
	Data    []dto.OpenAIModels `json:"data"`
	Object  string             `json:"object"`
}

func setupModelListControllerTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	initModelListColumnNames(t)

	gin.SetMode(gin.TestMode)
	common.UsingSQLite = true
	common.UsingMySQL = false
	common.UsingPostgreSQL = false
	common.RedisEnabled = false

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	model.LOG_DB = db

	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Channel{}, &model.Ability{}, &model.Model{}, &model.Vendor{}))

	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})

	return db
}

func initModelListColumnNames(t *testing.T) {
	t.Helper()

	originalIsMasterNode := common.IsMasterNode
	originalSQLitePath := common.SQLitePath
	originalUsingSQLite := common.UsingSQLite
	originalUsingMySQL := common.UsingMySQL
	originalUsingPostgreSQL := common.UsingPostgreSQL
	originalSQLDSN, hadSQLDSN := os.LookupEnv("SQL_DSN")
	defer func() {
		common.IsMasterNode = originalIsMasterNode
		common.SQLitePath = originalSQLitePath
		common.UsingSQLite = originalUsingSQLite
		common.UsingMySQL = originalUsingMySQL
		common.UsingPostgreSQL = originalUsingPostgreSQL
		if hadSQLDSN {
			require.NoError(t, os.Setenv("SQL_DSN", originalSQLDSN))
		} else {
			require.NoError(t, os.Unsetenv("SQL_DSN"))
		}
	}()

	common.IsMasterNode = false
	common.SQLitePath = fmt.Sprintf("file:%s_init?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	common.UsingSQLite = false
	common.UsingMySQL = false
	common.UsingPostgreSQL = false
	require.NoError(t, os.Setenv("SQL_DSN", "local"))

	require.NoError(t, model.InitDB())
	if model.DB != nil {
		sqlDB, err := model.DB.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	}
}

func withTieredBillingConfig(t *testing.T, modes map[string]string, exprs map[string]string) {
	t.Helper()

	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		if strings.HasPrefix(key, "billing_setting.") {
			saved[key] = value
		}
		return nil
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
		model.InvalidatePricingCache()
	})

	modeBytes, err := common.Marshal(modes)
	require.NoError(t, err)
	exprBytes, err := common.Marshal(exprs)
	require.NoError(t, err)

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": string(modeBytes),
		"billing_setting.billing_expr": string(exprBytes),
	}))
	model.InvalidatePricingCache()
}

func withSelfUseModeDisabled(t *testing.T) {
	t.Helper()

	original := operation_setting.SelfUseModeEnabled
	operation_setting.SelfUseModeEnabled = false
	t.Cleanup(func() {
		operation_setting.SelfUseModeEnabled = original
	})
}

func decodeListModelsResponse(t *testing.T, recorder *httptest.ResponseRecorder) map[string]struct{} {
	t.Helper()

	require.Equal(t, http.StatusOK, recorder.Code)
	var payload listModelsResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
	require.True(t, payload.Success)
	require.Equal(t, "list", payload.Object)

	ids := make(map[string]struct{}, len(payload.Data))
	for _, item := range payload.Data {
		ids[item.Id] = struct{}{}
	}
	return ids
}

func pricingByModelName(pricings []model.Pricing) map[string]model.Pricing {
	byName := make(map[string]model.Pricing, len(pricings))
	for _, pricing := range pricings {
		byName[pricing.ModelName] = pricing
	}
	return byName
}

func TestPricingGroupLabelsByViewer(t *testing.T) {
	oldDB, oldLogDB, oldRedis := model.DB, model.LOG_DB, common.RedisEnabled
	oldSQLite, oldMySQL, oldPostgres := common.UsingSQLite, common.UsingMySQL, common.UsingPostgreSQL
	oldGroups := setting.UserUsableGroups2JSONString()
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.RedisEnabled = oldDB, oldLogDB, oldRedis
		common.UsingSQLite, common.UsingMySQL, common.UsingPostgreSQL = oldSQLite, oldMySQL, oldPostgres
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(oldGroups))
		model.InvalidatePricingCache()
	})
	db := setupModelListControllerTestDB(t)
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Public"}`))
	member := model.User{Username: "pricing-member", Group: "team", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&member).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Model: "mixed", Group: "default", ChannelId: 1, Enabled: true},
		{Model: "mixed", Group: "team", ChannelId: 1, Enabled: true},
		{Model: "wildcard", Group: "all", ChannelId: 1, Enabled: true},
		{Model: "wildcard", Group: "team", ChannelId: 1, Enabled: true},
		{Model: "team-only", Group: "team", ChannelId: 1, Enabled: true},
	}).Error)
	model.InvalidatePricingCache()

	view := func(userID int) map[string]model.Pricing {
		t.Helper()
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
		if userID != 0 {
			ctx.Set("id", userID)
		}
		GetPricing(ctx)
		require.Equal(t, http.StatusOK, recorder.Code)
		var body struct {
			Success bool            `json:"success"`
			Data    []model.Pricing `json:"data"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &body))
		require.True(t, body.Success)
		return pricingByModelName(body.Data)
	}
	guest := view(0)
	require.Equal(t, []string{"default"}, guest["mixed"].EnableGroup)
	require.Equal(t, []string{"all"}, guest["wildcard"].EnableGroup)
	require.NotContains(t, guest, "team-only")
	// Reading as a guest must not change the shared cache used for the member.
	team := view(member.Id)
	require.ElementsMatch(t, []string{"default", "team"}, team["mixed"].EnableGroup)
	require.ElementsMatch(t, []string{"all", "team"}, team["wildcard"].EnableGroup)
	require.Equal(t, []string{"team"}, team["team-only"].EnableGroup)
	require.Equal(t, guest, view(0))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{}`))
	require.Empty(t, view(0))
}

// Other controller tests use the empty database helper and must not
// inherit discovery fixtures or initialize the global translator early.
func setupDiscoveryCatalog(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.Create(&model.Channel{Id: 1, Status: common.ChannelStatusEnabled, Type: constant.ChannelTypeOpenAI}).Error)
	require.NoError(t, i18n.Init())
	return db
}

func TestListModelsIncludesTieredBillingModel(t *testing.T) {
	withSelfUseModeDisabled(t)
	withTieredBillingConfig(t, map[string]string{
		"zz-tiered-visible-model":      "tiered_expr",
		"zz-tiered-empty-expr-model":   "tiered_expr",
		"zz-tiered-missing-expr-model": "tiered_expr",
	}, map[string]string{
		"zz-tiered-visible-model":    `tier("base", p * 1 + c * 2)`,
		"zz-tiered-empty-expr-model": "   ",
	})

	db := setupDiscoveryCatalog(t)
	require.NoError(t, db.Create(&model.User{
		Id:       1001,
		Username: "model-list-user",
		Password: "password",
		Group:    "default",
		Status:   common.UserStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Group: "default", Model: "zz-tiered-visible-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-tiered-empty-expr-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-tiered-missing-expr-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-unpriced-model", ChannelId: 1, Enabled: true},
	}).Error)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	ctx.Set("id", 1001)

	ListModels(ctx, constant.ChannelTypeOpenAI)

	ids := decodeListModelsResponse(t, recorder)
	require.Contains(t, ids, "zz-tiered-visible-model")
	require.NotContains(t, ids, "zz-tiered-empty-expr-model")
	require.NotContains(t, ids, "zz-tiered-missing-expr-model")
	require.NotContains(t, ids, "zz-unpriced-model")

	for _, name := range []string{"zz-tiered-visible-model", "zz-unpriced-model"} {
		detail := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(detail)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/models/"+name, nil)
		c.Set("id", 1001)
		c.Params = gin.Params{{Key: "model", Value: "/" + name}}
		RetrieveModel(c, constant.ChannelTypeOpenAI)
		if _, visible := ids[name]; visible {
			require.Equal(t, http.StatusOK, detail.Code)
		} else {
			require.Equal(t, http.StatusNotFound, detail.Code)
		}
	}

	pricingByName := pricingByModelName(model.GetPricing())
	visiblePricing, ok := pricingByName["zz-tiered-visible-model"]
	require.True(t, ok)
	require.Equal(t, "tiered_expr", visiblePricing.BillingMode)
	require.NotEmpty(t, visiblePricing.BillingExpr)

	emptyExprPricing, ok := pricingByName["zz-tiered-empty-expr-model"]
	require.True(t, ok)
	require.Empty(t, emptyExprPricing.BillingMode)
	require.Empty(t, emptyExprPricing.BillingExpr)

	missingExprPricing, ok := pricingByName["zz-tiered-missing-expr-model"]
	require.True(t, ok)
	require.Empty(t, missingExprPricing.BillingMode)
	require.Empty(t, missingExprPricing.BillingExpr)
}

func TestListModelsTokenLimitIncludesTieredBillingModel(t *testing.T) {
	withSelfUseModeDisabled(t)
	withTieredBillingConfig(t, map[string]string{
		"zz-token-tiered-visible-model":      "tiered_expr",
		"zz-token-tiered-empty-expr-model":   "tiered_expr",
		"zz-token-tiered-missing-expr-model": "tiered_expr",
	}, map[string]string{
		"zz-token-tiered-visible-model":    `tier("base", p * 1 + c * 2)`,
		"zz-token-tiered-empty-expr-model": "",
	})

	db := setupDiscoveryCatalog(t)
	user := model.User{Username: "tiered-list-user", Group: "default", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Group: "default", Model: "zz-token-tiered-visible-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-token-tiered-empty-expr-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-token-tiered-missing-expr-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "zz-token-unpriced-model", ChannelId: 1, Enabled: true},
	}).Error)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	ctx.Set("id", user.Id)
	common.SetContextKey(ctx, constant.ContextKeyTokenModelLimitEnabled, true)
	common.SetContextKey(ctx, constant.ContextKeyTokenModelLimit, map[string]bool{
		"zz-token-tiered-visible-model":      true,
		"zz-token-tiered-empty-expr-model":   true,
		"zz-token-tiered-missing-expr-model": true,
		"zz-token-unpriced-model":            true,
	})

	ListModels(ctx, constant.ChannelTypeOpenAI)

	ids := decodeListModelsResponse(t, recorder)
	require.Contains(t, ids, "zz-token-tiered-visible-model")
	require.NotContains(t, ids, "zz-token-tiered-empty-expr-model")
	require.NotContains(t, ids, "zz-token-tiered-missing-expr-model")
	require.NotContains(t, ids, "zz-token-unpriced-model")
}

func TestListModelsTokenLimitOnlyIncludesEnabledModels(t *testing.T) {
	db := setupDiscoveryCatalog(t)
	original := operation_setting.SelfUseModeEnabled
	operation_setting.SelfUseModeEnabled = true
	t.Cleanup(func() { operation_setting.SelfUseModeEnabled = original })

	originalGroups := setting.UserUsableGroups2JSONString()
	originalAutoGroups := setting.AutoGroups2JsonString()
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(originalGroups))
		require.NoError(t, setting.UpdateAutoGroupsByJsonString(originalAutoGroups))
	})
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","agent":"Agent"}`))
	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["default","agent","private"]`))

	user := model.User{Username: "restricted-list-user", Group: "default", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Group: "default", Model: "gemini-visible-fixture", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "gemini-retired-fixture", ChannelId: 2, Enabled: false},
		{Group: "default", Model: "text-visible-fixture", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "gpt-4o-gizmo-list-fixture", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "not-allowed-fixture", ChannelId: 1, Enabled: true},
		{Group: "agent", Model: "gemini-visible-fixture", ChannelId: 1, Enabled: true},
		{Group: "agent", Model: "agent-only-fixture", ChannelId: 1, Enabled: true},
		{Group: "private", Model: "private-only-fixture", ChannelId: 1, Enabled: true},
	}).Error)

	cases := []struct {
		name      string
		group     string
		modelType int
		allowlist map[string]bool
		want      []string
	}{
		{
			name: "effective user group", modelType: constant.ChannelTypeOpenAI,
			allowlist: map[string]bool{
				"gemini-visible-fixture": true, "gemini-retired-fixture": true, "text-visible-fixture": true,
				"text-retired-fixture": true, "agent-only-fixture": true, "gpt-4o-gizmo-*": true,
			},
			want: []string{"gemini-visible-fixture", "text-visible-fixture", "gpt-4o-gizmo-list-fixture"},
		},
		{
			name: "token group override", group: "agent", modelType: constant.ChannelTypeGemini,
			allowlist: map[string]bool{"text-visible-fixture": true, "text-retired-fixture": true, "agent-only-fixture": true},
			want:      []string{"agent-only-fixture"},
		},
		{
			name: "authorized auto groups", group: "auto", modelType: constant.ChannelTypeGemini,
			allowlist: map[string]bool{
				"gemini-visible-fixture": true, "agent-only-fixture": true, "private-only-fixture": true, "text-retired-fixture": true,
			},
			want: []string{"gemini-visible-fixture", "agent-only-fixture"},
		},
		{
			name: "only withdrawn models", modelType: constant.ChannelTypeAnthropic,
			allowlist: map[string]bool{"gemini-retired-fixture": true, "text-retired-fixture": true},
		},
		{
			name: "empty allowlist", modelType: constant.ChannelTypeOpenAI,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
			ctx.Set("id", user.Id)
			common.SetContextKey(ctx, constant.ContextKeyTokenGroup, tc.group)
			common.SetContextKey(ctx, constant.ContextKeyTokenModelLimitEnabled, true)
			common.SetContextKey(ctx, constant.ContextKeyTokenModelLimit, tc.allowlist)

			ListModels(ctx, tc.modelType)

			require.Equal(t, http.StatusOK, recorder.Code)
			if tc.group == "auto" {
				for _, name := range []string{"agent-only-fixture", "private-only-fixture"} {
					detail := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(detail)
					c.Request = httptest.NewRequest(http.MethodGet, "/v1/models/"+name, nil)
					c.Set("id", user.Id)
					common.SetContextKey(c, constant.ContextKeyUserGroup, user.Group)
					common.SetContextKey(c, constant.ContextKeyUsingGroup, tc.group)
					common.SetContextKey(c, constant.ContextKeyTokenModelLimitEnabled, true)
					common.SetContextKey(c, constant.ContextKeyTokenModelLimit, tc.allowlist)
					c.Params = gin.Params{{Key: "model", Value: "/" + name}}
					RetrieveModel(c, tc.modelType)
					if name == "agent-only-fixture" {
						require.Equal(t, http.StatusOK, detail.Code)
					} else {
						require.Equal(t, http.StatusNotFound, detail.Code)
					}
				}
			}
			switch tc.modelType {
			case constant.ChannelTypeGemini:
				var reply struct {
					Models []struct {
						Name string `json:"name"`
					} `json:"models"`
				}
				require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &reply))
				var names []string
				for _, entry := range reply.Models {
					names = append(names, entry.Name)
				}
				require.ElementsMatch(t, tc.want, names)
			case constant.ChannelTypeAnthropic:
				var reply struct {
					Data    []dto.AnthropicModel `json:"data"`
					FirstID *string              `json:"first_id"`
					LastID  *string              `json:"last_id"`
				}
				require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &reply))
				require.NotNil(t, reply.Data)
				require.Empty(t, reply.Data)
				require.Nil(t, reply.FirstID)
				require.Nil(t, reply.LastID)
			default:
				names := decodeListModelsResponse(t, recorder)
				require.Len(t, names, len(tc.want))
				for _, name := range tc.want {
					require.Contains(t, names, name)
				}
			}
		})
	}
}

func TestRetrieveModelUsesListVisibility(t *testing.T) {
	db := setupDiscoveryCatalog(t)
	previous := operation_setting.SelfUseModeEnabled
	operation_setting.SelfUseModeEnabled = true
	t.Cleanup(func() { operation_setting.SelfUseModeEnabled = previous })
	user := model.User{Username: "discovery-user", Group: "default", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&model.Channel{Id: 2, Status: common.ChannelStatusManuallyDisabled}).Error)
	require.NoError(t, db.Create(&[]model.Ability{
		{Group: "default", Model: "gpt-4o", ChannelId: 1, Enabled: false},
		{Group: "agent", Model: "gpt-4o", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "new-model", ChannelId: 1, Enabled: true},
		{Group: "default", Model: " ", ChannelId: 1, Enabled: true},
		{Group: "default", Model: "gpt-4o-mini", ChannelId: 2, Enabled: true},
		{Group: "default", Model: "gpt-4", ChannelId: 3, Enabled: true},
	}).Error)
	for _, tc := range []struct {
		name, id, group string
		limit           map[string]bool
		format          int
		visible         bool
	}{
		{"blank id", " ", "", nil, constant.ChannelTypeOpenAI, false},
		{"static disabled", "gpt-4o", "", nil, constant.ChannelTypeOpenAI, false},
		{"allowlist does not grant withdrawn", "gpt-4o", "", map[string]bool{"gpt-4o": true}, constant.ChannelTypeAnthropic, false},
		{"disabled channel", "gpt-4o-mini", "", nil, constant.ChannelTypeOpenAI, false},
		{"missing channel", "gpt-4", "", nil, constant.ChannelTypeOpenAI, false},
		{"other group", "gpt-4o", "agent", nil, constant.ChannelTypeOpenAI, true},
		{"denied by token", "gpt-4o", "agent", map[string]bool{"new-model": true}, constant.ChannelTypeOpenAI, false},
		{"custom", "new-model", "", nil, constant.ChannelTypeOpenAI, true},
		{"custom anthropic", "new-model", "", map[string]bool{"new-model": true}, constant.ChannelTypeAnthropic, true},
		{"custom gemini", "new-model", "", nil, constant.ChannelTypeGemini, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			get := func(detail bool) *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
				c.Set("id", user.Id)
				if tc.format == constant.ChannelTypeAnthropic {
					c.Request.Header.Set("x-api-key", "fixture")
					c.Request.Header.Set("anthropic-version", "2023-06-01")
				}
				common.SetContextKey(c, constant.ContextKeyTokenGroup, tc.group)
				if tc.limit != nil {
					common.SetContextKey(c, constant.ContextKeyTokenModelLimitEnabled, true)
					common.SetContextKey(c, constant.ContextKeyTokenModelLimit, tc.limit)
				}
				if detail {
					c.Request.URL.Path += "/" + tc.id
					c.Params = gin.Params{{Key: "model", Value: "/" + tc.id}}
					RetrieveModel(c, tc.format)
				} else {
					ListModels(c, tc.format)
				}
				return rec
			}
			var list struct {
				Data   []map[string]any `json:"data"`
				Models []map[string]any `json:"models"`
			}
			rec := get(false)
			require.Equal(t, http.StatusOK, rec.Code)
			require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &list))
			var found map[string]any
			for _, item := range append(list.Data, list.Models...) {
				if item["id"] == tc.id || item["name"] == tc.id {
					found = item
				}
			}
			require.Equal(t, tc.visible, found != nil)
			rec = get(true)
			var body map[string]any
			require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &body))
			if tc.visible {
				require.Equal(t, http.StatusOK, rec.Code)
				require.Equal(t, found, body)
				return
			}
			require.Equal(t, http.StatusNotFound, rec.Code)
			require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			require.Equal(t, "false", rec.Header().Get("X-Should-Retry"))
			require.Equal(t, "model_not_found", body["error"].(map[string]any)["code"])
			if tc.format == constant.ChannelTypeAnthropic {
				require.Equal(t, "error", body["type"])
				require.Equal(t, "not_found_error", body["error"].(map[string]any)["type"])
			} else {
				require.Equal(t, "model", body["error"].(map[string]any)["param"])
			}
		})
	}
}

func TestModelDiscoveryDoesNotMaskDatabaseErrorsAsMissing(t *testing.T) {
	db := setupDiscoveryCatalog(t)
	require.NoError(t, db.Migrator().DropTable(&model.Ability{}))
	for _, detail := range []bool{false, true} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
		c.Set("id", 1)
		common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
		common.SetContextKey(c, constant.ContextKeyUserSetting, dto.UserSetting{})
		if detail {
			c.Request.URL.Path += "/gpt-4o"
			c.Params = gin.Params{{Key: "model", Value: "/gpt-4o"}}
			RetrieveModel(c, constant.ChannelTypeOpenAI)
		} else {
			ListModels(c, constant.ChannelTypeOpenAI)
		}
		require.GreaterOrEqual(t, rec.Code, 500)
		require.NotContains(t, rec.Body.String(), "model_not_found")
		require.NotContains(t, rec.Body.String(), "abilities")
		require.Empty(t, rec.Header().Get("X-Should-Retry"))
	}
}
