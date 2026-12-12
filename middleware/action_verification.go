package middleware

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

const (
	actionNonce         = "action_nonce"
	actionScope         = "action_scope"
	actionActor         = "action_actor"
	actionIssued        = "action_issued"
	actionAllowPassword = "action_allow_password"
)

func ClearPendingAction(c *gin.Context) {
	session := sessions.Default(c)
	for _, key := range []string{actionNonce, actionScope, actionActor, actionIssued, actionAllowPassword, "secure_passkey_ready_at", SecureVerificationSessionKey, secureVerificationMethodSessionKey} {
		session.Delete(key)
	}
}

// PendingAction validates the signed session before any factor is checked.
func PendingAction(c *gin.Context, challenge string) (allowPassword, valid bool) {
	s := sessions.Default(c)
	id := c.GetInt("id")
	issued, ok := s.Get(actionIssued).(int64)
	age := time.Now().Unix() - issued
	if !ok || age < 0 || age >= SecureVerificationTimeout || id <= 0 || s.Get("id") != id ||
		s.Get(actionActor) != id || challenge == "" || s.Get(actionNonce) != challenge {
		return false, false
	}
	return s.Get(actionAllowPassword) == true, true
}

// A spent marker prevents replay of both a signed cookie and a previous verify
// request. Only successful verifications allocate state, bounded by the cookie TTL.
var localActionGrants sync.Map

func GrantAction(c *gin.Context, challenge string) error {
	if _, ok := PendingAction(c, challenge); !ok {
		return errors.New("验证请求已失效")
	}
	scope, _ := sessions.Default(c).Get(actionScope).(string)
	if scope == "" {
		return errors.New("验证请求无效")
	}
	key := "auth:action:" + challenge
	const ttl = SecureVerificationTimeout * time.Second
	if common.RedisEnabled {
		if common.RDB == nil {
			return errors.New("验证服务不可用")
		}
		ok, err := common.RDB.SetNX(c.Request.Context(), key, scope, ttl).Result()
		if err != nil || !ok {
			return errors.New("验证请求已使用或服务不可用")
		}
	} else {
		if _, loaded := localActionGrants.LoadOrStore(key, scope); loaded {
			return errors.New("验证请求已使用")
		}
		time.AfterFunc(ttl, func() { localActionGrants.Delete(key) })
	}
	return nil
}

func consumeAction(c *gin.Context, challenge, scope string) (bool, error) {
	key := "auth:action:" + challenge
	if !common.RedisEnabled {
		return localActionGrants.CompareAndSwap(key, scope, "spent"), nil
	}
	if common.RDB == nil {
		return false, errors.New("验证服务不可用")
	}
	const consume = `if redis.call('GET', KEYS[1]) == ARGV[1] then
		redis.call('SETEX', KEYS[1], ARGV[2], 'spent')
		return 1
	end
	return 0`
	n, err := common.RDB.Eval(c.Request.Context(), consume, []string{key}, scope, SecureVerificationTimeout).Int()
	return n == 1, err
}

func AdminUserVerification() gin.HandlerFunc {
	return actionVerification(true)
}

func needsAdminVerification(c *gin.Context, body []byte) bool {
	// Only the management token issued to admins can be used for admin automation.
	if c.Request.Method == http.MethodGet && c.FullPath() == "/api/user/token" {
		// A browser may still have a pre-promotion session. The generated
		// credential takes its role from the database, not from that cookie.
		user, err := model.GetUserById(c.GetInt("id"), false)
		return err != nil || user.Role >= common.RoleAdminUser || c.GetInt("role") >= common.RoleAdminUser
	}
	if c.Request.Method == http.MethodPost {
		var req struct {
			Role   int    `json:"role"`
			Action string `json:"action"`
		}
		if common.Unmarshal(body, &req) == nil {
			switch c.FullPath() {
			case "/api/user/":
				return req.Role >= common.RoleAdminUser
			case "/api/user/manage":
				return req.Action != "add_quota"
			}
		}
	}
	return true
}

func actionVerification(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		// authHelper sets this only after authenticating the actual management
		// credential. Sending an Authorization header alongside a cookie never suffices.
		if admin && c.GetBool("use_access_token") {
			c.Next()
			return
		}
		s := sessions.Default(c)
		id := c.GetInt("id")
		if id <= 0 || s.Get("id") != id || c.GetBool("use_access_token") {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "message": "需要使用登录会话验证"})
			return
		}
		const limit = 1 << 20
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, limit+1))
		_ = c.Request.Body.Close()
		if err != nil || len(body) > limit {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"success": false, "message": "请求体无效"})
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		if admin && !needsAdminVerification(c, body) {
			c.Next()
			return
		}
		scopeFor := func(nonce string) string {
			// The cookie is signed, not encrypted. Do not expose a plain digest of a password.
			return common.GenerateHMAC(fmt.Sprintf("stepup:%s:%d:%t:%s:%s:%x", nonce, id, admin, c.Request.Method, c.Request.URL.RequestURI(), sha256.Sum256(body)))
		}
		nonce, _ := s.Get(actionNonce).(string)
		if _, ok := PendingAction(c, nonce); ok && s.Get(actionScope) == scopeFor(nonce) {
			consumed, err := consumeAction(c, nonce, scopeFor(nonce))
			if err != nil {
				c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "验证服务不可用"})
				return
			}
			if consumed {
				c.Next()
				return
			}
		}
		nonce = common.GetUUID()
		s.Delete("secure_passkey_ready_at")
		s.Set(actionNonce, nonce)
		s.Set(actionActor, id)
		s.Set(actionIssued, time.Now().Unix())
		s.Set(actionScope, scopeFor(nonce))
		s.Set(actionAllowPassword, admin)
		if s.Save() != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"success": false, "message": "无法保存验证请求"})
			return
		}
		code := "VERIFICATION_REQUIRED"
		if admin {
			code = "USER_ACTION_VERIFICATION_REQUIRED"
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "code": code, "message": "需要安全验证", "challenge": nonce})
	}
}
