package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

func TestAuthAttemptLimitRequiresExplicitOptIn(t *testing.T) {
	t.Setenv("AUTH_ATTEMPT_LIMIT_ENABLED", "false")
	engine := gin.New()
	ok := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	engine.POST("/login", LoginAttemptLimit(), ok)
	engine.POST("/register", RegistrationAttemptLimit(), ok)
	for _, path := range []string{"/login", "/register"} {
		for range 12 {
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, nil))
			require.Equal(t, http.StatusNoContent, response.Code)
		}
	}
}

func TestAuthAttemptReservations(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			oldEnabled, oldClient := common.RedisEnabled, common.RDB
			t.Cleanup(func() { common.RedisEnabled, common.RDB = oldEnabled, oldClient })
			common.RedisEnabled = backend == "redis"
			if common.RedisEnabled {
				server := miniredis.RunT(t)
				client := redis.NewClient(&redis.Options{Addr: server.Addr()})
				common.RDB = client
				t.Cleanup(func() { _ = client.Close() })
			}
			engine := gin.New()
			login := authAttemptLimit("login", 3, 86400)
			engine.POST("/verified", login, func(c *gin.Context) {
				common.SetContextKey(c, constant.ContextKeyLoginVerified, true)
				c.Status(http.StatusNoContent)
			})
			ordinary := func(c *gin.Context) { c.Status(http.StatusNoContent) }
			engine.POST("/attempt", login, ordinary)
			engine.POST("/registration", authAttemptLimit("register", 1, 86400), ordinary)
			post := func(path string) *httptest.ResponseRecorder {
				req := httptest.NewRequest("POST", path, nil)
				writer := httptest.NewRecorder()
				engine.ServeHTTP(writer, req)
				return writer
			}
			for range 8 {
				require.Equal(t, http.StatusNoContent, post("/verified").Code)
			}
			var admitted atomic.Int32
			var group sync.WaitGroup
			for range 12 {
				group.Add(1)
				go func() {
					defer group.Done()
					if post("/attempt").Code == http.StatusNoContent {
						admitted.Add(1)
					}
				}()
			}
			group.Wait()
			require.EqualValues(t, 3, admitted.Load())
			limited := post("/attempt")
			require.Equal(t, http.StatusTooManyRequests, limited.Code)
			require.NotEmpty(t, limited.Header().Get("Retry-After"))
			require.Equal(t, http.StatusNoContent, post("/registration").Code)
			require.Equal(t, http.StatusTooManyRequests, post("/registration").Code)
		})
	}
}

type testSiteVerify func(*http.Request) (*http.Response, error)

func (fn testSiteVerify) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestPublicRegistrationTurnstileIsIndependent(t *testing.T) {
	global, signup, oldClient := common.TurnstileCheckEnabled, common.RegistrationTurnstileEnabled, turnstileHTTPClient
	t.Cleanup(func() {
		common.TurnstileCheckEnabled, common.RegistrationTurnstileEnabled, turnstileHTTPClient = global, signup, oldClient
	})
	common.TurnstileCheckEnabled, common.RegistrationTurnstileEnabled = false, true
	verifications := 0
	turnstileHTTPClient = &http.Client{Transport: testSiteVerify(func(r *http.Request) (*http.Response, error) {
		verifications++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"success":true}`))}, nil
	})}
	engine := gin.New()
	ok := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	engine.POST("/signup", RegistrationTurnstileCheck(), ok)
	engine.POST("/signin", LoginTurnstileCheck(), ok)
	call := func(path string) *httptest.ResponseRecorder {
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, httptest.NewRequest("POST", path, nil))
		return out
	}
	require.Equal(t, http.StatusNoContent, call("/signin").Code)
	require.Contains(t, call("/signup").Body.String(), `"success":false`)
	require.Equal(t, http.StatusNoContent, call("/signup?turnstile=first").Code)
	require.Equal(t, http.StatusNoContent, call("/signup?turnstile=second").Code)
	require.Equal(t, 2, verifications)
}

func TestSessionCookiesFollowTrustedTransport(t *testing.T) {
	for _, tc := range []struct {
		name, scheme, remote, forwarded, secureMode, trustedURL string
		secure                                                  bool
	}{
		{"direct TLS", "https", "192.0.2.1:1234", "", "", "", true},
		{"direct HTTP", "http", "192.0.2.1:1234", "", "", "", false},
		{"local HTTPS proxy", "http", "127.0.0.1:1234", "https", "", "", true},
		{"header from untrusted peer", "http", "192.0.2.1:1234", "https", "", "", false},
		{"explicit secure", "http", "192.0.2.1:1234", "", "true", "https://example.test", true},
		{"explicit insecure", "https", "192.0.2.1:1234", "", "false", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SESSION_COOKIE_SECURE", tc.secureMode)
			t.Setenv("SESSION_COOKIE_TRUSTED_URL", tc.trustedURL)
			t.Setenv("AUTH_TRUSTED_PROXY_CIDRS", "127.0.0.1/32,::1/128")
			require.NoError(t, common.InitSessionCookieSettings())
			engine := gin.New()
			engine.Use(SessionCookies())
			engine.GET("/", func(c *gin.Context) {
				s := sessions.Default(c)
				s.Set("message", "test")
				require.NoError(t, s.Save())
			})
			out := httptest.NewRecorder()
			req := httptest.NewRequest("GET", tc.scheme+"://example.test/", nil)
			req.RemoteAddr = tc.remote
			req.Header.Set("X-Forwarded-Proto", tc.forwarded)
			engine.ServeHTTP(out, req)
			cookies := out.Result().Cookies()
			require.Len(t, cookies, 1)
			require.Equal(t, tc.secure, cookies[0].Secure)
			require.True(t, cookies[0].HttpOnly)
			require.Equal(t, http.SameSiteStrictMode, cookies[0].SameSite)
		})
	}
	require.NoError(t, common.InitSessionCookieSettings())
}

func TestAuthClientIPUsesTrustedProxyChain(t *testing.T) {
	for _, tc := range []struct{ peer, forwarded, want string }{
		{"127.0.0.1:1234", "198.51.100.2", "198.51.100.2"},
		{"127.0.0.1:1234", "192.0.2.10, 198.51.100.2", "198.51.100.2"},
		{"192.0.2.3:1234", "198.51.100.2", "192.0.2.3"},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = tc.peer
		req.Header.Set("X-Forwarded-For", tc.forwarded)
		require.Equal(t, tc.want, common.AuthClientIP(req))
	}
}
