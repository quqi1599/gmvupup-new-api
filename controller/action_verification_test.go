package controller

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"
)

func TestScopedAdminActionVerification(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			previousRedis, previousEnabled := common.RDB, common.RedisEnabled
			t.Cleanup(func() { common.RDB, common.RedisEnabled = previousRedis, previousEnabled })
			db := setupInternalTokenControllerTestDB(t)
			require.NoError(t, db.AutoMigrate(&model.TwoFA{}, &model.PasskeyCredential{}))
			const token = "local-test-manager"
			user := seedInternalUser(t, db, 1, common.RoleRootUser, "default", token)
			const password = " example user password "
			hash, err := common.Password2Hash(password)
			require.NoError(t, err)
			require.NoError(t, db.Model(user).Update("password", hash).Error)
			if backend == "redis" {
				local := miniredis.RunT(t)
				client := redis.NewClient(&redis.Options{Addr: local.Addr()})
				t.Cleanup(func() { _ = client.Close() })
				common.RDB, common.RedisEnabled = client, true
			}
			router := gin.New()
			router.Use(sessions.Sessions("auth", cookie.NewStore([]byte("local-signature-for-signed-session"))))
			router.GET("/session", func(c *gin.Context) {
				s := sessions.Default(c)
				s.Set("id", user.Id)
				s.Set("role", user.Role)
				s.Set("status", user.Status)
				s.Set("username", user.Username)
				s.Set(SecureVerificationSessionKey, time.Now().Unix()) // legacy stamp is insufficient
				require.NoError(t, s.Save())
				c.Status(http.StatusOK)
			})
			// Echo the protected payload to verify the middleware restores it.
			protected := func(c *gin.Context) {
				data, _ := io.ReadAll(c.Request.Body)
				c.Data(http.StatusOK, "application/json", data)
			}
			const manage = "/api/user/manage"
			const reset = "/api/user/token"
			const channel = "/api/channel/17/key"
			router.POST("/api/verify", middleware.UserAuth(), UniversalVerify)
			router.POST(manage, middleware.AdminAuth(), middleware.AdminUserVerification(), protected)
			router.POST("/api/user/", middleware.AdminAuth(), middleware.AdminUserVerification(), protected)
			router.PUT("/api/user/", middleware.AdminAuth(), middleware.AdminUserVerification(), protected)
			router.GET(reset, middleware.UserAuth(), middleware.AdminUserVerification(), protected)
			router.DELETE("/api/user/:id/2fa", middleware.AdminAuth(), middleware.AdminUserVerification(), protected)
			router.POST("/api/channel/:id/key", middleware.RootAuth(), middleware.SecureVerificationRequired(), protected)
			request := func(verb, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
				req := httptest.NewRequest(verb, path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("New-API-User", "1")
				req.Header.Set("Authorization", "Bearer "+token)
				if cookie != nil {
					req.AddCookie(cookie)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				return rec
			}
			challenge := func(rec *httptest.ResponseRecorder) (*http.Cookie, string) {
				t.Helper()
				require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
				var data struct {
					Challenge string `json:"challenge"`
				}
				require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &data))
				require.NotEmpty(t, data.Challenge)
				require.Len(t, rec.Result().Cookies(), 1)
				return rec.Result().Cookies()[0], data.Challenge
			}
			verify := func(cookie *http.Cookie, nonce, method, code string) bool {
				t.Helper()
				body, err := common.Marshal(UniversalVerifyRequest{Method: method, Code: code, Challenge: nonce})
				require.NoError(t, err)
				return decodeAPIResponse(t, request(http.MethodPost, "/api/verify", string(body), cookie)).Success
			}
			before := request(http.MethodGet, "/session", "", nil).Result().Cookies()[0]
			const promote = `{"id":42,"action":"promote"}`
			const quota = `{"id":42,"action":"add_quota","quota":10}`
			// In real authentication only the validated management credential, in
			// the absence of a browser session, can use the automation branch.
			require.Equal(t, 200, request(http.MethodPost, manage, promote, nil).Code)
			require.Equal(t, 200, request(http.MethodPut, "/api/user/", `{"id":42}`, nil).Code)
			require.Equal(t, 200, request(http.MethodPost, manage, quota, before).Code)
			require.Equal(t, 200, request(http.MethodPost, "/api/user/", `{"role":1}`, before).Code)
			require.Equal(t, 403, request(http.MethodPost, channel, "{}", nil).Code)
			challenge(request(http.MethodPost, "/api/user/", `{"role":10}`, before))
			challenge(request(http.MethodPut, "/api/user/", `{"id":42,"password":"replacement"}`, before))
			challenge(request(http.MethodDelete, "/api/user/42/2fa", "", before))
			challenge(request(http.MethodGet, reset, "", before))
			signed, nonce := challenge(request(http.MethodPost, manage, promote, before))
			require.False(t, verify(before, nonce, "password", password))
			require.False(t, verify(signed, "", "password", password))
			require.False(t, verify(signed, nonce, "password", "wrong"))
			require.True(t, verify(signed, nonce, "password", password))
			challenge(request(http.MethodPost, manage, `{"id":43,"action":"promote"}`, signed))
			challenge(request(http.MethodPost, manage+"?other=1", promote, signed))
			challenge(request(http.MethodGet, reset, "", signed))
			challenge(request(http.MethodPost, channel, "{}", signed))
			const attempts = 8
			results := make(chan *httptest.ResponseRecorder, attempts)
			var wg sync.WaitGroup
			for i := 0; i < attempts; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					results <- request(http.MethodPost, manage, promote, signed)
				}()
			}
			wg.Wait()
			close(results)
			successes := 0
			for result := range results {
				if result.Code == 200 {
					require.Equal(t, promote, result.Body.String())
					successes++
				} else {
					require.Equal(t, 403, result.Code)
				}
			}
			require.Equal(t, 1, successes)
			require.False(t, verify(signed, nonce, "password", password))
			challenge(request(http.MethodPost, manage, promote, signed))

			keyCookie, keyNonce := challenge(request(http.MethodPost, channel, "{}", before))
			require.False(t, verify(keyCookie, keyNonce, "password", password))
			const secret = "JBSWY3DPEHPK3PXP"
			require.NoError(t, db.Create(&model.TwoFA{UserId: user.Id, IsEnabled: true, Secret: secret}).Error)
			adminCookie, adminNonce := challenge(request(http.MethodPost, manage, promote, before))
			require.False(t, verify(adminCookie, adminNonce, "password", password))
			code, err := totp.GenerateCode(secret, time.Now())
			require.NoError(t, err)
			require.True(t, verify(keyCookie, keyNonce, "2fa", code))
			challenge(request(http.MethodPost, "/api/channel/18/key", "{}", keyCookie))
			require.Equal(t, 200, request(http.MethodPost, channel, "{}", keyCookie).Code)
			challenge(request(http.MethodPost, channel, "{}", keyCookie))
		})
	}
}
