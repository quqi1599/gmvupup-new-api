package middleware

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
)

func SessionCookies() gin.HandlerFunc {
	handler := func(secure bool) gin.HandlerFunc {
		store := cookie.NewStore([]byte(common.SessionSecret))
		store.Options(sessions.Options{
			Path: "/", MaxAge: 2592000, HttpOnly: true, Secure: secure,
			SameSite: http.SameSiteStrictMode,
		})
		return sessions.Sessions("session", store)
	}
	secure, plain := handler(true), handler(false)
	return func(c *gin.Context) {
		if common.SecureCookieForRequest(c.Request) {
			secure(c)
		} else {
			plain(c)
		}
	}
}
