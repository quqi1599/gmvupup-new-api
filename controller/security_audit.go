package controller

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func securityOperation(c *gin.Context) *model.SecurityEvent {
	return middleware.SecurityOperation(c)
}

func auditTokenResult(c *gin.Context, token *model.Token) {
	event := securityOperation(c)
	event.TokenID, event.TargetID, event.Success = token.Id, token.UserId, true
}

func auditTokenBatch(c *gin.Context, ids []int) *model.SecurityEvent {
	event := securityOperation(c)
	event.Requested = len(ids)
	// Deletion batches are not size limited. Store only bounded numeric IDs.
	event.TokenIDs = append([]int(nil), ids[:min(len(ids), 100)]...)
	return event
}

func auditExportJob(c *gin.Context, job *model.LogExportJob) *model.SecurityEvent {
	event := securityOperation(c)
	event.TokenID, event.TargetID = job.TokenId, job.UserId
	event.JobRef = common.GenerateHMAC("log-export:" + job.Id)[:24]
	return event
}

// Count accepted file bytes only, never error JSON. Bytes written by the
// origin do not assert that the client saved the file.
type auditExportWriter struct {
	http.ResponseWriter
	written int64
	failed  bool
}

func (w *auditExportWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.written += int64(n)
	if err != nil || n != len(p) {
		w.failed = true
		if err == nil {
			err = io.ErrShortWrite
		}
	}
	return n, err
}

func manageUserQuota(c *gin.Context, req ManageRequest) {
	event := securityOperation(c)
	event.TargetID = req.Id
	switch req.Mode {
	case "add", "subtract", "override":
		event.Action = "user.quota_" + req.Mode
	default:
		event.Action = "user.quota_invalid"
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	change, err := model.AdjustUserQuota(req.Id, c.GetInt("role"), req.Mode, req.Value)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrInvalidUserQuotaAdjustment):
			if req.Mode != "override" && req.Value <= 0 {
				common.ApiErrorI18n(c, i18n.MsgUserQuotaChangeZero)
			} else {
				common.ApiErrorI18n(c, i18n.MsgInvalidParams)
			}
		case errors.Is(err, model.ErrUserQuotaPermission):
			common.ApiErrorI18n(c, i18n.MsgUserNoPermissionHigherLevel)
		case errors.Is(err, gorm.ErrRecordNotFound):
			common.ApiErrorI18n(c, i18n.MsgUserNotExists)
		default:
			common.ApiError(c, err)
		}
		return
	}
	event.Success, event.QuotaChange = true, change
	var content string
	switch req.Mode {
	case "add":
		content = fmt.Sprintf("管理员增加用户额度 %s", logger.LogQuota(req.Value))
	case "subtract":
		content = fmt.Sprintf("管理员减少用户额度 %s", logger.LogQuota(req.Value))
	case "override":
		content = fmt.Sprintf("管理员覆盖用户额度从 %s 为 %s", logger.LogQuota(change.Before), logger.LogQuota(change.After))
	}
	// Keep the user's existing management notice. All internal data is stripped
	// by formatUserLogs, and the attempt ID correlates it with the audit entry.
	model.RecordLogWithAdminInfo(req.Id, model.LogTypeManage, content, map[string]any{
		"admin_id": c.GetInt("id"), "admin_username": c.GetString("username"),
		"attempt_id": event.AttemptID, "before": change.Before, "after": change.After,
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}
