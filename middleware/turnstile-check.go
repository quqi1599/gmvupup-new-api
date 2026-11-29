package middleware

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

type turnstileCheckResponse struct {
	Success bool `json:"success"`
}

var turnstileHTTPClient = &http.Client{Timeout: 8 * time.Second}

func turnstileSettings(registration bool) (enabled bool, secret string) {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return common.TurnstileCheckEnabled || (registration && common.RegistrationTurnstileEnabled), common.TurnstileSecretKey
}

func verifyTurnstile(c *gin.Context, secret string) bool {
	token := c.Query("turnstile")
	if token == "" {
		c.AbortWithStatusJSON(http.StatusOK, gin.H{"success": false, "message": "Turnstile token 为空"})
		return false
	}
	form := url.Values{
		"secret":   {secret},
		"response": {token},
		"remoteip": {common.AuthClientIP(c.Request)},
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost,
		"https://challenges.cloudflare.com/turnstile/v0/siteverify", strings.NewReader(form.Encode()))
	if err == nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		var res *http.Response
		res, err = turnstileHTTPClient.Do(req)
		if err == nil {
			defer res.Body.Close()
			var result turnstileCheckResponse
			err = common.DecodeJson(res.Body, &result)
			if err == nil && res.StatusCode == http.StatusOK && result.Success {
				return true
			}
		}
	}
	if err != nil {
		common.SysLog(err.Error())
	}
	c.AbortWithStatusJSON(http.StatusOK, gin.H{"success": false, "message": "Turnstile 校验失败，请刷新重试！"})
	return false
}

func LoginTurnstileCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		if enabled, secret := turnstileSettings(false); enabled {
			verifyTurnstile(c, secret)
		}
	}
}

func RegistrationTurnstileCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		if enabled, secret := turnstileSettings(true); enabled {
			verifyTurnstile(c, secret)
		}
	}
}

// Other dashboard operations retain the existing session challenge contract.
func TurnstileCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		enabled, secret := turnstileSettings(false)
		if !enabled {
			return
		}
		session := sessions.Default(c)
		if session.Get("turnstile") != nil || !verifyTurnstile(c, secret) {
			return
		}
		session.Set("turnstile", true)
		if err := session.Save(); err != nil {
			c.AbortWithStatusJSON(http.StatusOK, gin.H{"success": false, "message": "无法保存会话信息，请重试"})
		}
	}
}
