package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestLoginSourceBoundaries(t *testing.T) {
	resolve, err := parseLoginProxies("192.0.2.2, 10.1.0.4/32, 2001:db8:feed::/48")
	require.NoError(t, err)
	for _, tc := range []struct {
		name, peer, xff, real, want string
		exempt                      bool
	}{
		{"loopback service", "127.0.0.1:9090", "", "", "127.0.0.1", true},
		{"internal service", "10.1.0.4:9090", "", "", "10.1.0.4", true},
		{"unlisted private", "10.1.0.5:9090", "", "", "10.1.0.5", false},
		{"relay direct", "192.0.2.2:123", "", "", "192.0.2.2", false},
		{"local proxy", "[::1]:345", "203.0.113.10", "", "203.0.113.10", false},
		{"private proxy", "10.1.0.4:234", "", "203.0.113.8", "203.0.113.8", false},
		{"untrusted headers", "203.0.113.4:100", "127.0.0.1", "10.1.0.4", "203.0.113.4", false},
		{"proxy chain", "192.0.2.2:123", "127.0.0.1, 203.0.113.8, 2001:db8:feed::2", "", "203.0.113.8", false},
		{"forwarded private", "192.0.2.2:123", "10.1.0.4", "", "10.1.0.4", false},
		{"mapped peer", "[::ffff:203.0.113.8]:2000", "", "", "203.0.113.8", false},
		{"malformed", "192.0.2.2:234", "203.0.113.4, invalid", "", "192.0.2.2", false},
		{"missing peer", "", "", "", "unknown", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/user/login", nil)
			req.RemoteAddr = tc.peer
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.real != "" {
				req.Header.Set("X-Real-IP", tc.real)
			}
			ip, exempt := resolve.source(req)
			require.Equal(t, tc.want, ip)
			require.Equal(t, tc.exempt, exempt)
		})
	}
}

func TestLoginWindowConfiguration(t *testing.T) {
	for _, tc := range []struct{ limit, minutes, proxies string }{
		{"0", "60", ""}, {"10", "", ""}, {"", "6000", ""}, {"10", "-1", ""},
		{"10", "99999999999999999", ""}, {"10", "60", "not a network"},
		{"10", "60", "0.0.0.0/0"}, {"10", "60", "::/0"},
	} {
		t.Setenv("LOGIN_FAILURE_LIMIT", tc.limit)
		t.Setenv("LOGIN_FAILURE_WINDOW_MINUTES", tc.minutes)
		t.Setenv("LOGIN_TRUSTED_PROXY_CIDRS", tc.proxies)
		_, err := configuredLoginWindow()
		require.Error(t, err)
	}
}

func TestLoginFailureWindowDoesNotLimitQuotaOrInternalTraffic(t *testing.T) {
	t.Setenv("LOGIN_FAILURE_LIMIT", "10")
	t.Setenv("LOGIN_FAILURE_WINDOW_MINUTES", "6000")
	t.Setenv("LOGIN_TRUSTED_PROXY_CIDRS", "192.0.2.2")
	t.Setenv("AUTH_ATTEMPT_LIMIT_ENABLED", "false")
	old := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = old })
	engine := gin.New()
	engine.POST("/api/user/login", LoginAttemptLimit(), func(c *gin.Context) {
		if c.Request.Header.Get("Test-Verified") == "yes" {
			common.SetContextKey(c, constant.ContextKeyLoginVerified, true)
		}
		c.Status(http.StatusOK)
	})
	normal := func(c *gin.Context) { c.Status(http.StatusOK) }
	engine.POST("/api/user/register", RegistrationAttemptLimit(), normal)
	engine.GET("/api/usage/token/", normal)
	engine.GET("/api/log/token", normal)
	do := func(method, path, peer, forwarded string, ok bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = peer
		if forwarded != "" {
			r.Header.Add("X-Forwarded-For", forwarded)
		}
		if ok {
			r.Header.Set("Test-Verified", "yes")
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		return w
	}
	const login, src, proxy = "/api/user/login", "203.0.113.10", "192.0.2.2:123"
	for range 12 {
		require.Equal(t, 200, do("POST", login, proxy, src, true).Code)
	}
	for range 10 {
		require.Equal(t, 200, do("POST", login, proxy, src, false).Code)
	}
	blocked := do("POST", login, "127.0.0.1:456", src, false)
	require.Equal(t, 429, blocked.Code)
	require.Equal(t, "360000", blocked.Header().Get("Retry-After"))
	require.Equal(t, 429, do("POST", login, src+":987", "127.0.0.1", false).Code)
	require.Equal(t, 200, do("POST", login, proxy, "203.0.113.11", false).Code)
	for range 12 {
		require.Equal(t, 200, do("POST", login, "127.0.0.1:456", "", false).Code)
		require.Equal(t, 200, do("POST", "/api/user/register", proxy, src, false).Code)
		require.Equal(t, 200, do("GET", "/api/usage/token/", proxy, src, false).Code)
		require.Equal(t, 200, do("GET", "/api/log/token", proxy, src, false).Code)
	}
}
