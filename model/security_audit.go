package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

// SecurityEvent is an allowlist. Never add a request/response, token name,
// download URL, raw error, or user-provided operation string to this record.
type SecurityEvent struct {
	Skip        bool                 `json:"-"`
	ChannelID   int                  `json:"target_channel_id,omitempty"`
	Action      string               `json:"action"`
	Success     bool                 `json:"success"`
	HTTPStatus  int                  `json:"http_status"`
	ActorID     int                  `json:"actor_id,omitempty"`
	ActorRole   int                  `json:"actor_role,omitempty"`
	AuthMethod  string               `json:"auth_method,omitempty"`
	Source      string               `json:"source_hash,omitempty"`
	TargetID    int                  `json:"target_user_id,omitempty"`
	TokenID     int                  `json:"target_token_id,omitempty"`
	TokenIDs    []int                `json:"target_token_ids,omitempty"`
	Requested   int                  `json:"requested_count,omitempty"`
	Affected    int                  `json:"affected_count,omitempty"`
	JobRef      string               `json:"job_ref,omitempty"`
	FileBytes   int64                `json:"file_bytes,omitempty"`
	Bytes       *int64               `json:"bytes_written,omitempty"`
	Rows        *int                 `json:"rows,omitempty"`
	AttemptID   string               `json:"attempt_id,omitempty"`
	QuotaChange *UserQuotaAdjustment `json:"quota_change,omitempty"`
}

// Keep audit events out of customer usage, token lookups and CSV exports.
// The authenticated operations dashboard already displays system log rows.
func RecordSecurityEvent(event SecurityEvent) {
	if LOG_DB == nil {
		return
	}
	outcome := "失败"
	if event.Success {
		outcome = "成功"
	}
	content := fmt.Sprintf("安全审计 %s %s", event.Action, outcome)
	if event.ActorID > 0 {
		content += fmt.Sprintf(" 操作者 #%d", event.ActorID)
	}
	if event.TargetID > 0 {
		content += fmt.Sprintf(" 用户 #%d", event.TargetID)
	}
	if event.TokenID > 0 {
		content += fmt.Sprintf(" 令牌 #%d", event.TokenID)
	}
	if event.ChannelID > 0 {
		content += fmt.Sprintf(" 渠道 #%d", event.ChannelID)
	}
	if event.Bytes != nil {
		content += fmt.Sprintf(" 写出 %d 字节", *event.Bytes)
	}
	if event.QuotaChange != nil {
		content += fmt.Sprintf(" 额度 %d → %d", event.QuotaChange.Before, event.QuotaChange.After)
	}
	entry := &Log{
		CreatedAt: common.GetTimestamp(), Type: LogTypeSystem, Content: content,
		AttemptId: event.AttemptID, Other: common.MapToJsonStr(map[string]any{"admin_info": event}),
	}
	if err := createLog(entry); err != nil {
		// Report the operational failure without serializing driver diagnostics.
		common.SysError("security audit persistence failed: " + event.Action + " attempt=" + event.AttemptID)
	}
}
