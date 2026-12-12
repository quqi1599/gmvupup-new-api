package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

func abortWithOpenAiMessage(c *gin.Context, statusCode int, message string, code ...types.ErrorCode) {
	codeStr := ""
	if len(code) > 0 {
		codeStr = string(code[0])
	}
	userId := c.GetInt("id")
	c.JSON(statusCode, gin.H{
		"error": gin.H{
			"message": common.MessageWithRequestId(message, c.GetString(common.RequestIdKey)),
			"type":    "new_api_error",
			"code":    codeStr,
		},
	})
	c.Abort()
	logger.LogError(c.Request.Context(), fmt.Sprintf("user %d | %s", userId, message))
}

func abortWithMidjourneyMessage(c *gin.Context, statusCode int, code int, description string) {
	c.JSON(statusCode, gin.H{
		"description": description,
		"type":        "new_api_error",
		"code":        code,
	})
	c.Abort()
	logger.LogError(c.Request.Context(), description)
}

// AbortModelNotOffered is shared by model discovery and initial routing.
// Do not expose another group's catalog, cache a key-specific miss, or
// encourage a retry of the same request against a withdrawn model.
func AbortModelNotOffered(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Should-Retry", "false")
	message := common.MessageWithRequestId(i18n.T(c, i18n.MsgDistributorModelNotOffered), c.GetString(common.RequestIdKey))
	path := c.Request.URL.Path
	anthropic := path == "/v1/messages" || strings.HasPrefix(path, "/v1/messages/") ||
		(c.Request.Method == http.MethodGet && c.GetHeader("x-api-key") != "" && c.GetHeader("anthropic-version") != "")
	if anthropic {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"type": "error", "error": types.ClaudeError{
			Type: "not_found_error", Code: types.ErrorCodeModelNotFound, Message: message,
		}})
	} else {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": types.OpenAIError{
			Type: "invalid_request_error", Code: types.ErrorCodeModelNotFound, Param: "model", Message: message,
		}})
	}
}
