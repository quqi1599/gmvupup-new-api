package middleware

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
	"strings"
)

// Only a signed-in user may choose one of their own keys. Administrative
// rights and scoped personal access tokens do not grant this delegation.
func WanSession(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	identity, ok := GetSessionAuthIdentity(c)
	if !ok || c.GetBool("use_access_token") || identity.UserID != c.GetInt("id") {
		abortWithOpenAiMessage(c, http.StatusUnauthorized, "Sign in to access your video workspace")
		return
	}
	if site := c.GetHeader("Sec-Fetch-Site"); site != "" && site != "none" && site != "same-origin" {
		abortWithOpenAiMessage(c, http.StatusForbidden, "Open the video workspace on this site")
		return
	}
	// Dashboard authorization is already complete. Never forward a login
	// credential, even if an upstream request plugin examines headers.
	c.Request.Header.Del("Authorization")
	c.Request.Header.Del("Cookie")
}

func wanTokenAllowed(t *model.Token, read bool) bool {
	if t.Status != common.TokenStatusEnabled && !(read && t.Status == common.TokenStatusExhausted) {
		return false
	}
	if t.ExpiredTime != -1 && t.ExpiredTime <= common.GetTimestamp() {
		return false
	}
	if !read && !t.UnlimitedQuota && t.RemainQuota <= 0 {
		return false
	}
	return !t.ModelLimitsEnabled || TokenModelLimitAllows(t.GetModelLimitsMap(), "happywan")
}

func WanKeys(c *gin.Context) {
	var rows []model.Token
	err := model.DB.WithContext(c.Request.Context()).Select("id", "name", "model_limits", "model_limits_enabled", "status", "expired_time", "remain_quota", "unlimited_quota").Where("user_id = ?", c.GetInt("id")).Order("id DESC").Find(&rows).Error
	if err != nil {
		abortWithOpenAiMessage(c, 503, "Could not list video keys")
		return
	}
	keys := make([]gin.H, 0, len(rows))
	for _, t := range rows {
		if wanTokenAllowed(&t, true) {
			keys = append(keys, gin.H{"id": t.Id, "name": t.Name, "read_only": !wanTokenAllowed(&t, false)})
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": keys})
}

// Look up a key by both IDs on every request. Reads remain available
// after the last paid generation exhausts the selected key's quota.
func WanSelectedKey(c *gin.Context) {
	id, err := strconv.Atoi(c.GetHeader("X-Wan-Token-Id"))
	if err != nil || id <= 0 || len(c.Request.Header.Values("X-Wan-Token-Id")) != 1 {
		abortWithOpenAiMessage(c, 400, "Select a video key")
		return
	}
	t, err := model.GetTokenByIds(id, c.GetInt("id"))
	if err != nil || t == nil || t.UserId != c.GetInt("id") || !wanTokenAllowed(t, c.Request.Method == http.MethodGet) {
		abortWithOpenAiMessage(c, 403, "Select an available HappyWan key")
		return
	}
	c.Request.Header.Del("X-Wan-Token-Id")
	continueWithToken(c, t)
}

func WanSubmitOnly(c *gin.Context) {
	if c.ContentType() != gin.MIMEJSON || strings.TrimSpace(c.GetHeader("Idempotency-Key")) == "" {
		abortWithOpenAiMessage(c, 400, "A JSON body and Idempotency-Key are required")
		return
	}
	var b struct {
		Model string `json:"model"`
	}
	if err := common.UnmarshalBodyReusable(c, &b); err != nil || b.Model != "happywan" {
		abortWithOpenAiMessage(c, 400, "Select the happywan model")
		return
	}
	// Use the exact same model selection, plugin preparation, charging,
	// and task submission path as the public OpenAI video endpoint.
	c.Request.URL.Path = "/v1/videos"
	c.Request.URL.RawPath = ""
	c.Request.URL.RawQuery = ""
	c.Request.RequestURI = "/v1/videos"
}
