package middleware

import (
	"container/list"
	"context"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

// Use the Redis server clock for all replicas. Each member represents a failed
// or in-flight password check. A blocked retry must not extend the window.
var reserveLoginWindow = redis.NewScript(`
redis.replicate_commands()
local tm = redis.call('TIME')
local now = tm[1] * 1000 + math.floor(tm[2] / 1000)
local limit, span = tonumber(ARGV[1]), tonumber(ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - span)
if redis.call('ZCARD', KEYS[1]) >= limit then
  local oldest = redis.call('ZRANGE', KEYS[1], -limit, -limit, 'WITHSCORES')
  return tonumber(oldest[2]) + span - now
end
redis.call('ZADD', KEYS[1], now, ARGV[3])
redis.call('PEXPIRE', KEYS[1], span)
return 0
`)

type loginReservation struct {
	ip      string
	expires time.Time
}

// Keep a single expiry queue so inactive addresses are reclaimed on the next
// request without a goroutine or a full scan of all client addresses.
type memoryLoginWindow struct {
	sync.Mutex
	expiry list.List
	byIP   map[string][]*list.Element
}

func (w *memoryLoginWindow) removeLocked(slot *list.Element) {
	ip := slot.Value.(loginReservation).ip
	slots := w.byIP[ip]
	i := slices.Index(slots, slot)
	if i < 0 { // The reservation expired before its verification finished.
		return
	}
	w.expiry.Remove(slot)
	if len(slots) == 1 {
		delete(w.byIP, ip)
	} else {
		w.byIP[ip] = slices.Delete(slots, i, i+1)
	}
}

func (w *memoryLoginWindow) reserve(ip string, limit int, window time.Duration) (time.Duration, func()) {
	w.Lock()
	defer w.Unlock()
	now := time.Now()
	for first := w.expiry.Front(); first != nil && !first.Value.(loginReservation).expires.After(now); first = w.expiry.Front() {
		w.removeLocked(first)
	}
	slots := w.byIP[ip]
	if len(slots) >= limit {
		return slots[0].Value.(loginReservation).expires.Sub(now), nil
	}
	slot := w.expiry.PushBack(loginReservation{ip: ip, expires: now.Add(window)})
	w.byIP[ip] = append(slots, slot)
	return 0, func() {
		w.Lock()
		defer w.Unlock()
		w.removeLocked(slot)
	}
}

func newLoginWindowLimit(limit int, window time.Duration, resolve func(*http.Request) (string, bool)) gin.HandlerFunc {
	memory := memoryLoginWindow{byIP: make(map[string][]*list.Element)}
	return func(c *gin.Context) {
		ip, internal := resolve(c.Request)
		if internal {
			c.Next()
			return
		}

		var retry time.Duration
		var release func()
		if common.RedisEnabled {
			client := common.RDB
			if client == nil {
				c.AbortWithStatus(http.StatusServiceUnavailable)
				return
			}
			key := "rateLimit:auth:login:rolling:" + ip
			id := common.GetUUID()
			ms, err := reserveLoginWindow.Run(c.Request.Context(), client, []string{key}, limit, window.Milliseconds(), id).Int64()
			if err != nil {
				common.SysLog("login attempt limit unavailable")
				c.AbortWithStatus(http.StatusServiceUnavailable)
				return
			}
			retry = time.Duration(ms) * time.Millisecond
			release = func() {
				// Client disconnects must not strand a verified attempt for days.
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				if err := client.ZRem(ctx, key, id).Err(); err != nil {
					common.SysLog("failed to release login attempt")
				}
			}
		} else {
			retry, release = memory.reserve(ip, limit, window)
		}
		if retry > 0 {
			c.Header("Retry-After", strconv.FormatInt(int64((retry-1)/time.Second+1), 10))
			c.AbortWithStatus(http.StatusTooManyRequests)
			return
		}

		// Login errors can return HTTP 200. Only the password verifier marks
		// success. Unrelated rate limits and server failures are not attempts.
		finished := false
		defer func() {
			status := c.Writer.Status()
			if !finished || common.GetContextKeyBool(c, constant.ContextKeyLoginVerified) ||
				status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
				release()
			}
		}()
		c.Next()
		finished = true
	}
}
