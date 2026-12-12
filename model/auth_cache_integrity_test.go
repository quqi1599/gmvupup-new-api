package model

import (
	"context"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestAuthCacheUserRejectsUnverifiedOrExpiredMetadata(t *testing.T) {
	user := newUserCacheConsistencyUser(28771, common.UserStatusEnabled, 810)
	setupUserCacheConsistencyTest(t, user)
	ctx := context.Background()
	key := getUserCacheKey(user.Id)
	require.NoError(t, populateUserCache(user))
	require.NoError(t, cacheDecrUserQuota(user.Id, 10))
	cached, err := readUserCacheHash(user.Id)
	require.NoError(t, err)
	require.Equal(t, 800, cached.Quota)
	for field, value := range map[string]any{"CacheEpoch": "987654321", "Status": common.UserStatusDisabled, "Group": "other", "CacheMAC": "", "CacheExpiresAt": time.Now().Add(time.Hour).UnixMilli()} {
		require.NoError(t, common.RDB.HSet(ctx, key, field, value).Err())
		_, err = readUserCacheHash(user.Id)
		require.Error(t, err, field)
		cached, err = GetUserCache(user.Id)
		require.NoError(t, err)
		require.Equal(t, user.Group, cached.Group)
		require.Equal(t, user.Status, cached.Status)
		requireCompleteUserCache(t, user)
	}
	epoch, err := common.RDB.Get(ctx, getUserCacheEpochKey()).Result()
	require.NoError(t, err)
	exp := time.Now().Add(-time.Minute).UnixMilli()
	mac, err := user.ToBaseUser().authMAC(epoch, exp)
	require.NoError(t, err)
	require.NoError(t, common.RDB.HSet(ctx, key, "CacheMAC", mac, "CacheExpiresAt", exp).Err())
	_, err = readUserCacheHash(user.Id)
	require.Error(t, err)
}

func TestAuthCacheTokenBindsKeyAndPermissions(t *testing.T) {
	_, token, client := setupCreditCacheTest(t)
	key := tokenCacheKey(token.Key)
	ctx := context.Background()
	require.NoError(t, cacheDecrTokenQuota(token.Key, 5))
	cached, err := cacheGetTokenByKey(token.Key)
	require.NoError(t, err)
	require.Equal(t, token.RemainQuota-5, cached.RemainQuota)
	fields, err := client.HGetAll(ctx, key).Result()
	require.NoError(t, err)
	require.Empty(t, fields["Key"])
	for k, v := range fields {
		require.NoError(t, client.HSet(ctx, tokenCacheKey("different"), k, v).Err())
	}
	_, err = cacheGetTokenByKey("different")
	require.Error(t, err)
	for field, value := range map[string]any{"UnlimitedQuota": true, "Group": "other", "Status": common.TokenStatusExhausted, "SaaSGiftAccountID": "other", "RPMRateLimit": 12, "DeletedAt": "unexpected", "CacheMAC": ""} {
		require.NoError(t, client.HSet(ctx, key, field, value).Err())
		_, err = cacheGetTokenByKey(token.Key)
		require.Error(t, err, field)
		db, err := GetTokenByKey(token.Key, false)
		require.NoError(t, err)
		require.Equal(t, token.Status, db.Status)
		require.Equal(t, token.UnlimitedQuota, db.UnlimitedQuota)
		db.Clean()
		drainCreditCacheWorkers(t)
		_, err = cacheGetTokenByKey(token.Key)
		require.NoError(t, err, field)
	}
	exp := time.Now().Add(-time.Minute).UnixMilli()
	mac, err := token.authMAC(key, exp)
	require.NoError(t, err)
	require.NoError(t, client.HSet(ctx, key, "CacheMAC", mac, "CacheExpiresAt", exp).Err())
	_, err = cacheGetTokenByKey(token.Key)
	require.Error(t, err)
}

func TestAuthCacheClusterUsesOriginalBalanceSlots(t *testing.T) {
	require.Equal(t, "user:auth-generation:{user:21}", getUserCacheGenerationKey(21))
	key := tokenCacheKey("test-credit")
	require.Equal(t, []string{key, "token:saas-credit:{" + key + "}", "token:saas-quota-revision:{" + key + "}"}, tokenCreditSlotKeys([]string{key, tokenCreditWatermarkKey("test-credit"), tokenQuotaRevisionKey("test-credit")}))
}
