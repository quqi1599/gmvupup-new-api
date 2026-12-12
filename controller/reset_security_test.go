package controller

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPasswordResetRegisteredRecipientAndRevocation(t *testing.T) {
	require.NoError(t, i18n.Init())
	db := setupInternalTokenControllerTestDB(t)
	const stored = "Person+Tag@Example.com"
	email := model.NormalizeEmail(stored)
	user := &model.User{Username: "reset", Email: stored, Password: "before", AffCode: "reset-one"}
	require.NoError(t, db.Create(user).Error)
	t.Cleanup(func() { common.DeleteKey(email, common.PasswordResetPurpose) })
	send := func(query string, fail bool, replacement string) string {
		sentToken := ""
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape(query), nil)
		sendPasswordResetEmail(ctx, func(_ string, to, html string) error {
			require.Equal(t, stored, to)
			parts := regexp.MustCompile("reset[?]email=([^&]+)&token=([0-9a-f]+)").FindStringSubmatch(html)
			require.Len(t, parts, 3)
			require.Equal(t, url.QueryEscape(email), parts[1])
			sentToken = parts[2]
			if replacement != "" {
				common.RegisterVerificationCodeWithKey(email, replacement, common.PasswordResetPurpose)
			}
			if fail {
				return errors.New("offline")
			}
			return nil
		})
		require.Contains(t, rec.Body.String(), `"success":true`)
		return sentToken
	}
	require.Empty(t, send("unknown@example.com", false, ""))
	token := send(email, false, "")
	require.NotEmpty(t, token)
	redeem := func() tokenAPIResponse {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		body, err := common.Marshal(PasswordResetRequest{Email: stored, Token: token})
		require.NoError(t, err)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(string(body)))
		ResetPassword(ctx)
		return decodeAPIResponse(t, rec)
	}
	require.True(t, redeem().Success)
	require.False(t, redeem().Success)
	failed := send(email, true, "")
	require.NotEmpty(t, failed)
	require.False(t, common.VerifyCodeWithKey(email, failed, common.PasswordResetPurpose))
	send(email, true, "newer")
	require.True(t, common.ConsumeCodeWithKey(email, "newer", common.PasswordResetPurpose))
}
