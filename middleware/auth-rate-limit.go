package middleware

import (
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

// Reserve a slot before the password check. A successful login releases only
// its own slot in the same window, so server-to-server logins sharing an IP
// do not gradually use up the failure budget.
var reserveAuthAttempt = redis.NewScript(`
local count = tonumber(redis.call('GET', KEYS[1]) or '0')
if count >= tonumber(ARGV[1]) then return 0 end
if redis.call('INCR', KEYS[1]) == 1 then
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end
return 1
`)

var releaseAuthAttempt = redis.NewScript(`
if tonumber(redis.call('GET', KEYS[1]) or '0') > 0 then
  redis.call('DECR', KEYS[1])
end
return 1
`)

type authWindow struct {
	sync.Mutex
	bucket int64
	counts map[string]int
}

func (w *authWindow) reserve(bucket int64, ip string, limit int) bool {
	w.Lock()
	defer w.Unlock()
	if w.counts == nil || bucket > w.bucket {
		w.bucket = bucket
		w.counts = make(map[string]int)
	}
	if bucket != w.bucket || w.counts[ip] >= limit {
		return false
	}
	w.counts[ip]++
	return true
}

func (w *authWindow) release(bucket int64, ip string) {
	w.Lock()
	defer w.Unlock()
	if bucket == w.bucket && w.counts[ip] > 0 {
		w.counts[ip]--
	}
}

func authAttemptLimit(scope string, limit int, duration int64) gin.HandlerFunc {
	var memory authWindow
	return func(c *gin.Context) {
		ip := common.AuthClientIP(c.Request)
		now := time.Now().Unix()
		bucket := now / duration
		retryAfter := duration - now%duration
		key := fmt.Sprintf("rateLimit:auth:%s:%d:%s", scope, bucket, ip)
		ctx := c.Request.Context()
		var allowed bool
		if common.RedisEnabled {
			result, err := reserveAuthAttempt.Run(ctx, common.RDB, []string{key}, limit, duration+1).Int()
			if err != nil {
				common.SysLog(fmt.Sprintf("auth limit unavailable (%s): %v", scope, err))
				c.AbortWithStatus(http.StatusServiceUnavailable)
				return
			}
			allowed = result == 1
		} else {
			allowed = memory.reserve(bucket, ip, limit)
		}
		if !allowed {
			c.Header("Retry-After", strconv.FormatInt(retryAfter, 10))
			c.AbortWithStatus(http.StatusTooManyRequests)
			return
		}

		c.Next()
		if common.GetContextKeyBool(c, constant.ContextKeyLoginVerified) {
			if common.RedisEnabled {
				if err := releaseAuthAttempt.Run(ctx, common.RDB, []string{key}).Err(); err != nil {
					common.SysLog(fmt.Sprintf("auth limit release failed (%s): %v", scope, err))
				}
			} else {
				memory.release(bucket, ip)
			}
		}
	}
}

func LoginAttemptLimit() gin.HandlerFunc {
	if limiter, err := configuredLoginWindow(); err != nil {
		panic(err)
	} else if limiter != nil {
		return limiter
	}
	if !common.GetEnvOrDefaultBool("AUTH_ATTEMPT_LIMIT_ENABLED", false) {
		return func(*gin.Context) {}
	}
	return authAttemptLimit("login", 10, 15*60)
}

func RegistrationAttemptLimit() gin.HandlerFunc {
	if !common.GetEnvOrDefaultBool("AUTH_ATTEMPT_LIMIT_ENABLED", false) {
		return func(*gin.Context) {}
	}
	return authAttemptLimit("register", 5, 15*60)
}
