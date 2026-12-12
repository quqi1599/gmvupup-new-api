package model

import "github.com/QuantumNous/new-api/common"

// UpdateUserUsedQuota adjusts the usage of an already counted task without
// counting another request on settlement or refund.
func UpdateUserUsedQuota(id int, delta int) {
	if common.BatchUpdateEnabled {
		addNewRecord(BatchUpdateTypeUsedQuota, id, delta)
		return
	}
	updateUserUsedQuota(id, delta)
}
