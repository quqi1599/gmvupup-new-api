package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

func TestLoginWindowLimit(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		old := common.RedisEnabled
		t.Cleanup(func() { common.RedisEnabled = old })
		common.RedisEnabled = false
		synctest.Test(t, func(t *testing.T) {
			checkLoginWindow(t, time.Sleep, nil) // Virtual time inside synctest.
		})
	})
	t.Run("redis", func(t *testing.T) {
		oldEnabled, oldClient := common.RedisEnabled, common.RDB
		t.Cleanup(func() { common.RedisEnabled, common.RDB = oldEnabled, oldClient })
		server := miniredis.RunT(t)
		client := redis.NewClient(&redis.Options{Addr: server.Addr()})
		t.Cleanup(func() { _ = client.Close() })
		common.RedisEnabled, common.RDB = true, client
		now := time.Unix(1800000000, 0)
		server.SetTime(now)
		checkLoginWindow(t, func(d time.Duration) {
			server.FastForward(d)
			now = now.Add(d)
			server.SetTime(now)
		}, server)
	})
}

func checkLoginWindow(t *testing.T, advance func(time.Duration), server *miniredis.Miniredis) {
	t.Helper()
	const window = 6000 * time.Minute
	resolve := func(r *http.Request) (string, bool) {
		return r.RemoteAddr, r.RemoteAddr == "internal"
	}
	entered, finish := make(chan struct{}), make(chan struct{})
	engine := gin.New()
	engine.POST("/:outcome", newLoginWindowLimit(10, window, resolve), func(c *gin.Context) {
		switch c.Param("outcome") {
		case "slow":
			close(entered)
			<-finish
			fallthrough
		case "verified":
			common.SetContextKey(c, constant.ContextKeyLoginVerified, true)
		case "throttled":
			c.AbortWithStatus(http.StatusTooManyRequests)
			return
		case "unavailable":
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		// Password mismatch deliberately returns the same status as success.
		c.Status(http.StatusOK)
	})
	post := func(ip, outcome string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/"+outcome, nil)
		r.RemoteAddr = ip
		r.Header.Set("X-Request-Id", "same-client-id")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		return w
	}

	for range 12 {
		require.Equal(t, 200, post("internal", "failure").Code)
		require.Equal(t, 200, post("outside", "verified").Code)
		require.Equal(t, 429, post("outside", "throttled").Code)
		require.Equal(t, 503, post("outside", "unavailable").Code)
	}
	if server != nil {
		require.Empty(t, server.Keys())
	}

	require.Equal(t, 200, post("outside", "failure").Code)
	advance(time.Minute)
	for range 9 {
		require.Equal(t, 200, post("outside", "failure").Code)
	}
	denied := post("outside", "failure")
	require.Equal(t, 429, denied.Code)
	require.Equal(t, "359940", denied.Header().Get("Retry-After"))
	require.Equal(t, 200, post("other", "failure").Code)
	advance(window - time.Minute - time.Millisecond)
	denied = post("outside", "failure")
	require.Equal(t, 429, denied.Code)
	require.Equal(t, "1", denied.Header().Get("Retry-After"))
	if server != nil {
		for _, key := range server.Keys() {
			require.Equal(t, time.Minute+time.Millisecond, server.TTL(key))
		}
	}
	advance(time.Millisecond)
	require.Equal(t, 200, post("outside", "failure").Code)
	require.Equal(t, "60", post("outside", "failure").Header().Get("Retry-After"))

	// Ten concurrent reservations include the unfinished verification.
	done := make(chan int, 1)
	go func() { done <- post("race", "slow").Code }()
	<-entered
	var admitted, blocked atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			switch post("race", "failure").Code {
			case 200:
				admitted.Add(1)
			case 429:
				blocked.Add(1)
			}
		})
	}
	wg.Wait()
	close(finish)
	require.Equal(t, 200, <-done)
	require.EqualValues(t, 9, admitted.Load())
	require.EqualValues(t, 23, blocked.Load())
	require.Equal(t, 200, post("race", "failure").Code)
	require.Equal(t, 429, post("race", "failure").Code)
	// A late verifier must not remove a different attempt after expiration.
	entered, finish = make(chan struct{}), make(chan struct{})
	go func() { done <- post("slow-client", "slow").Code }()
	<-entered
	advance(window)
	for range 10 {
		require.Equal(t, 200, post("slow-client", "failure").Code)
	}
	close(finish)
	require.Equal(t, 200, <-done)
	require.Equal(t, 429, post("slow-client", "failure").Code)
	advance(window)
	require.Equal(t, 200, post("race", "verified").Code)
	if server != nil {
		require.Empty(t, server.Keys())
		server.SetError("ERR temporarily unavailable")
		require.Equal(t, 503, post("outside", "failure").Code)
		require.Equal(t, 200, post("internal", "failure").Code)
	}
}
