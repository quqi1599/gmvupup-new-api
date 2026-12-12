package model

import (
	"math"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestAdjustUserQuotaPreservesRoleAndWalletRestrictions(t *testing.T) {
	const userID = 27021
	setupUserQuotaReservationTest(t, userID, 50, true)
	_, err := AdjustUserQuota(userID, common.RoleCommonUser, "add", 5)
	require.ErrorIs(t, err, ErrUserQuotaPermission)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", userID).UpdateColumn("role", common.RoleAdminUser).Error)
	_, err = AdjustUserQuota(userID, common.RoleAdminUser, "add", 5)
	require.ErrorIs(t, err, ErrUserQuotaPermission)
	_, err = AdjustUserQuota(userID, common.RoleRootUser, "add", math.MaxInt)
	require.ErrorIs(t, err, ErrInvalidUserQuotaAdjustment)
	for _, metadata := range []map[string]any{{"saas_gift_frozen": true}, {"saas_gift_frozen": false, "saas_gift_account_id": "gift"}} {
		require.NoError(t, DB.Model(&User{}).Where("id = ?", userID).UpdateColumns(metadata).Error)
		_, err = AdjustUserQuota(userID, common.RoleRootUser, "override", 0)
		require.ErrorIs(t, err, ErrSaaSGiftRestricted)
	}
	require.Equal(t, 50, getPersistedUserQuota(t, userID))
}

func TestAdjustUserQuotaConcurrentBalancePairs(t *testing.T) {
	const userID = 27022
	setupUserQuotaReservationTest(t, userID, 50, true)
	const n = 20
	var wg sync.WaitGroup
	results := make([]*UserQuotaAdjustment, n)
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() { results[i], errs[i] = AdjustUserQuota(userID, common.RoleAdminUser, "add", 1) })
	}
	wg.Wait()
	seen := make(map[int]bool)
	for i, result := range results {
		require.NoError(t, errs[i])
		require.Equal(t, result.Before+1, result.After)
		require.False(t, seen[result.Before])
		seen[result.Before] = true
	}
	require.Equal(t, 50+n, getPersistedUserQuota(t, userID))
	change, err := AdjustUserQuota(userID, common.RoleAdminUser, "subtract", 10)
	require.NoError(t, err)
	require.Equal(t, &UserQuotaAdjustment{Before: 70, After: 60}, change)
	change, err = AdjustUserQuota(userID, common.RoleAdminUser, "override", 0)
	require.NoError(t, err)
	require.Equal(t, &UserQuotaAdjustment{Before: 60, After: 0}, change)
}

func TestAdjustUserQuotaFencesStaleCacheAfterCommit(t *testing.T) {
	user := newUserCacheConsistencyUser(28174, common.UserStatusEnabled, 100)
	server := setupUserCacheConsistencyTest(t, user)
	require.NoError(t, populateUserCache(user))
	require.NoError(t, ReserveUserQuota(user.Id, 15))
	generation, err := getUserCacheGeneration(user.Id)
	require.NoError(t, err)
	_, err = AdjustUserQuota(user.Id, common.RoleCommonUser, "add", 10)
	require.ErrorIs(t, err, ErrUserQuotaPermission)
	requireCompleteUserCache(t, user)

	change, err := AdjustUserQuota(user.Id, common.RoleAdminUser, "add", 10)
	require.NoError(t, err)
	require.Equal(t, &UserQuotaAdjustment{Before: 85, After: 95}, change)
	require.False(t, server.Exists(getUserCacheKey(user.Id)))
	filled, err := populateUserCacheAtGeneration(user, generation)
	require.NoError(t, err)
	require.False(t, filled)
	current, err := GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, 95, current.Quota)
}
