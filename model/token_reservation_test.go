package model

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestLimitedTokenReservationConcurrentBatchAndCredit(t *testing.T) {
	_, token, _ := setupCreditCacheTest(t)
	require.True(t, common.BatchUpdateEnabled)
	const n = 16
	type result struct {
		ok  bool
		err error
	}
	results := make(chan result, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		go func() {
			<-start
			ok, err := TryReserveTokenQuota(token.Id, token.Key, 30, false)
			results <- result{ok, err}
		}()
	}
	close(start)
	success := 0
	for i := 0; i < n; i++ {
		result := <-results
		require.NoError(t, result.err)
		if result.ok {
			success++
		}
	}
	require.Equal(t, 3, success)
	assertState := func(remain, used int, revision int64) {
		t.Helper()
		var row Token
		require.NoError(t, DB.First(&row, token.Id).Error)
		require.Equal(t, remain, row.RemainQuota)
		require.Equal(t, used, row.UsedQuota)
		require.Equal(t, revision, row.SaaSQuotaRevision)
		cached, err := cacheGetTokenByKey(token.Key)
		require.NoError(t, err)
		require.Equal(t, row.RemainQuota, cached.RemainQuota)
		require.Equal(t, row.UsedQuota, cached.UsedQuota)
		require.Equal(t, row.SaaSQuotaRevision, cached.SaaSQuotaRevision)
		require.Equal(t, row.SaaSCreditedQuota, cached.SaaSCreditedQuota)
	}
	assertState(10, 130, 3)
	req := creditRequest("concurrent-reserve-1", token, 50)
	_, err := ApplySaaSCreditOperation(context.Background(), req)
	require.NoError(t, err)
	require.NoError(t, SettleTokenQuota(token.Id, token.Key, 15, false))
	ok, err := TryReserveTokenQuota(token.Id, token.Key, 46, false)
	require.NoError(t, err)
	require.False(t, ok, "an unflushed post-charge must not authorize further work")
	require.NoError(t, SettleTokenQuota(token.Id, token.Key, -10, false))
	_, err = ApplySaaSCreditOperation(context.Background(), req)
	require.NoError(t, err)
	require.NoError(t, cacheSetToken(*token))
	batchUpdate()
	assertState(55, 135, 5)
}

func TestLimitedTokenReservationNoRedisAndLostCacheWrite(t *testing.T) {
	_, token, client := setupCreditCacheTest(t)
	common.RDB = nil
	ok, err := TryReserveTokenQuota(token.Id, token.Key, 80, false)
	common.RDB = client
	require.NoError(t, err)
	require.True(t, ok)
	// The cache still knows the pre-update value, but is never authoritative.
	ok, err = TryReserveTokenQuota(token.Id, token.Key, 21, false)
	require.NoError(t, err)
	require.False(t, ok)
	common.RedisEnabled = false
	ok, err = TryReserveTokenQuota(token.Id, token.Key, 20, false)
	common.RedisEnabled = true
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, SettleTokenQuota(token.Id, token.Key, -15, false))
	batchUpdate()
	var row Token
	require.NoError(t, DB.First(&row, token.Id).Error)
	require.Equal(t, 15, row.RemainQuota)
	require.Equal(t, 125, row.UsedQuota)
	cached, err := cacheGetTokenByKey(token.Key)
	require.NoError(t, err)
	require.Equal(t, 15, cached.RemainQuota)
}

func TestUnlimitedTokenReservationRetainsBatching(t *testing.T) {
	_, token := setupSaaSCreditOperationTest(t)
	require.NoError(t, DB.Model(token).Update("unlimited_quota", true).Error)
	ok, err := TryReserveTokenQuota(token.Id, token.Key, 200, true)
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, SettleTokenQuota(token.Id, token.Key, -125, true))
	var row Token
	require.NoError(t, DB.First(&row, token.Id).Error)
	require.Equal(t, 100, row.RemainQuota)
	batchUpdate()
	require.NoError(t, DB.First(&row, token.Id).Error)
	require.Equal(t, 25, row.RemainQuota)
	require.Equal(t, 115, row.UsedQuota)
}
