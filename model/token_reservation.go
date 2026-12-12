package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TryReserveTokenQuota authorizes provider work only after a finite token's
// conditional debit commits. A cache miss or timeout must never reissue it.
func TryReserveTokenQuota(id int, key string, quota int, unlimited bool) (bool, error) {
	if quota < 0 {
		return false, errors.New("quota 不能为负数！")
	}
	if quota == 0 {
		return true, nil
	}
	if unlimited {
		err := DecreaseTokenQuota(id, key, quota)
		return err == nil, err
	}
	return adjustLimitedTokenQuota(id, quota, true)
}

// SettleTokenQuota records already delivered usage (+) or a refund (-).
// Finite tokens must not queue these deltas behind the next reservation. Only
// unlimited tokens retain the original asynchronous batch accounting path.
func SettleTokenQuota(id int, key string, delta int, unlimited bool) error {
	if delta == 0 {
		return nil
	}
	if unlimited {
		if delta > 0 {
			return DecreaseTokenQuota(id, key, delta)
		}
		return IncreaseTokenQuota(id, key, -delta)
	}
	ok, err := adjustLimitedTokenQuota(id, delta, false)
	if err == nil && !ok {
		return errors.New("token quota adjustment did not match an active record")
	}
	return err
}

func adjustLimitedTokenQuota(id, delta int, reserve bool) (bool, error) {
	var token Token
	query := DB.Model(&token).Where("id = ? AND saas_quota_revision < ?", id, MaxSaaSCreditQuota)
	if reserve {
		query = query.Where("remain_quota >= ? AND status = ?", delta, common.TokenStatusEnabled)
	}
	// The quota revision orders both debits and explicit edits against delayed
	// cache fills. Never change the separate cumulative SaaS credit watermark.
	returning := common.RedisEnabled && (DB.Dialector.Name() == "sqlite" || DB.Dialector.Name() == "postgres")
	if returning {
		query = query.Clauses(clause.Returning{})
	}
	result := query.Updates(map[string]interface{}{
		"remain_quota":        gorm.Expr("remain_quota - ?", delta),
		"used_quota":          gorm.Expr("used_quota + ?", delta),
		"accessed_time":       common.GetTimestamp(),
		"saas_quota_revision": gorm.Expr("saas_quota_revision + 1"),
	})
	if result.Error != nil || result.RowsAffected != 1 {
		return false, result.Error
	}
	if common.RedisEnabled {
		// MySQL has no UPDATE ... RETURNING. A later DB revision is also a
		// valid snapshot. Cache failures do not reverse a successful debit.
		if !returning {
			if err := DB.First(&token, id).Error; err != nil {
				common.SysLog("failed to read committed token quota: " + err.Error())
				return true, nil
			}
		}
		if err := cacheSetToken(token); err != nil {
			common.SysLog("failed to publish committed token quota: " + err.Error())
		}
	}
	return true, nil
}
