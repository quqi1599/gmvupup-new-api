package model

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm/clause"
)

// WanOrder reserves the public task ID before the one allowed submission.
// A missing Task after an ambiguous upstream timeout must never unlock the
// key. Keep only a digest of the body, never prompts or signed media URLs.
type WanOrder struct {
	ID             string `gorm:"primaryKey;size:64"`
	UserID         int    `gorm:"not null"`
	TokenID        int    `gorm:"not null"`
	ClientKey      string `gorm:"size:128;not null"`
	BodyHash       string `gorm:"size:64;not null"`
	TaskID         string `gorm:"size:191;not null;index"`
	CreatedAt      int64
	RejectedStatus int
}

// A fixed digest preserves case-sensitive keys even on MySQL's default
// case-insensitive collation. Switching tokens may not reserve a second job.
func NewWanOrder(userID, tokenID int, key string) WanOrder {
	id := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", userID, key)))
	return WanOrder{ID: fmt.Sprintf("%x", id), UserID: userID, TokenID: tokenID, ClientKey: key}
}

func (o *WanOrder) Existing(ctx context.Context) (*WanOrder, error) {
	var row WanOrder
	result := DB.WithContext(ctx).Where("id = ? AND user_id = ?", o.ID, o.UserID).Limit(1).Find(&row)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &row, nil
}

func (o *WanOrder) Reserve(ctx context.Context) (*WanOrder, bool, error) {
	o.TaskID = GenerateTaskID()
	if len(o.TaskID) <= len("task_") {
		return nil, false, fmt.Errorf("could not allocate a video task ID")
	}
	if err := DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(o).Error; err != nil {
		return nil, false, err
	}
	// MySQL's affected-row count for a duplicate depends on clientFoundRows.
	// Compare the randomly allocated ID instead of inferring ownership from it.
	row, err := o.Existing(ctx)
	if err != nil {
		return nil, false, err
	}
	if row == nil {
		return nil, false, fmt.Errorf("missing video reservation")
	}
	return row, row.TaskID == o.TaskID, nil
}

// Reject keeps the key consumed but lets a disconnected observer distinguish
// a confirmed rejection from an order still waiting for an upstream response.
func (o *WanOrder) Reject(ctx context.Context, status int) error {
	return DB.WithContext(ctx).Model(&WanOrder{}).
		Where("id = ? AND user_id = ? AND token_id = ? AND task_id = ?", o.ID, o.UserID, o.TokenID, o.TaskID).
		Update("rejected_status", status).Error
}

// WanTasks also covers historical tasks created without an idempotency key.
// Authorize before pagination. Never return the private task payload.
func WanTasks(ctx context.Context, userID, tokenID int, taskID string, offset, limit int) ([]Task, map[string]string, error) {
	db := DB.WithContext(ctx)
	q := db.Select("id", "task_id", "status", "progress", "submit_time", "finish_time", "quota", "action").Where("user_id = ?", userID)
	switch {
	case common.UsingMainDatabase(common.DatabaseTypePostgreSQL):
		q = q.Where("properties->>'origin_model_name' = ? AND private_data->>'token_id' = ?", "happywan", fmt.Sprint(tokenID))
	case common.UsingMainDatabase(common.DatabaseTypeMySQL):
		q = q.Where("JSON_UNQUOTE(JSON_EXTRACT(properties, '$.origin_model_name')) = ? AND JSON_UNQUOTE(JSON_EXTRACT(private_data, '$.token_id')) = ?", "happywan", fmt.Sprint(tokenID))
	default:
		q = q.Where("json_extract(properties, '$.origin_model_name') = ? AND json_extract(private_data, '$.token_id') = ?", "happywan", tokenID)
	}
	if taskID != "" {
		q = q.Where("task_id = ?", taskID)
	}
	var rows []Task
	if err := q.Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, nil
	}
	ids := make([]string, len(rows))
	for i := range rows {
		ids[i] = rows[i].TaskID
	}
	var orders []WanOrder
	if err := db.Select("task_id", "client_key").Where("user_id = ? AND token_id = ? AND task_id IN ?", userID, tokenID, ids).Find(&orders).Error; err != nil {
		return nil, nil, err
	}
	keys := make(map[string]string, len(orders))
	for _, order := range orders {
		keys[order.TaskID] = order.ClientKey
	}
	return rows, keys, nil
}
