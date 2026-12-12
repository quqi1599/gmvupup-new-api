package model

import (
	"errors"
	"math"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

var (
	ErrInvalidUserQuotaAdjustment = errors.New("invalid user quota adjustment")
	ErrUserQuotaPermission        = errors.New("cannot adjust quota for this user role")
)

type UserQuotaAdjustment struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

// AdjustUserQuota records the authoritative wallet balances at the write,
// independent of pending usage. Preserve the existing signed adjustment modes.
func AdjustUserQuota(userID, operatorRole int, mode string, value int) (*UserQuotaAdjustment, error) {
	if userID <= 0 || (mode != "override" && value <= 0) {
		return nil, ErrInvalidUserQuotaAdjustment
	}
	var adjustment UserQuotaAdjustment
	err := DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).Select("id", "role", "quota", "saas_gift_account_id", "saas_gift_frozen").First(&user, userID).Error; err != nil {
			return err
		}
		if operatorRole < common.RoleAdminUser || (operatorRole != common.RoleRootUser && operatorRole <= user.Role) {
			return ErrUserQuotaPermission
		}
		if user.SaaSGiftAccountID != "" || user.SaaSGiftFrozen {
			return ErrSaaSGiftRestricted
		}
		after := value
		switch mode {
		case "add":
			if user.Quota > math.MaxInt-value {
				return ErrInvalidUserQuotaAdjustment
			}
			after = user.Quota + value
		case "subtract":
			if user.Quota < math.MinInt+value {
				return ErrInvalidUserQuotaAdjustment
			}
			after = user.Quota - value
		case "override":
		default:
			return ErrInvalidUserQuotaAdjustment
		}
		adjustment = UserQuotaAdjustment{Before: user.Quota, After: after}
		if after == user.Quota {
			return nil
		}
		result := tx.Model(&User{}).Where("id = ? AND quota = ?", userID, user.Quota).UpdateColumn("quota", after)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Invalidate instead of replaying a delta against a cache that may already
	// have been hydrated after the commit. Never retry a committed adjustment.
	if adjustment.After != adjustment.Before && common.RedisEnabled {
		if err := InvalidateUserCache(userID); err != nil {
			common.SysError("failed to invalidate adjusted wallet cache")
		}
	}
	return &adjustment, nil
}
