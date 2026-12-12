package model

import (
	"context"
	"fmt"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
)

func cacheSetToken(token Token) error {
	return cachePopulateTokenForCredit(token)
}

func cacheDeleteToken(key string) error {
	key = common.GenerateHMAC(key)
	err := common.RedisDelKey(fmt.Sprintf("token:%s", key))
	if err != nil {
		return err
	}
	return nil
}

func cacheIncrTokenQuota(key string, increment int64) error {
	key = common.GenerateHMAC(key)
	err := common.RedisHIncrBy(fmt.Sprintf("token:%s", key), constant.TokenFiledRemainQuota, increment)
	if err != nil {
		return err
	}
	return nil
}

func cacheDecrTokenQuota(key string, decrement int64) error {
	return cacheIncrTokenQuota(key, -decrement)
}

func cacheSetTokenField(key string, field string, value string) error {
	key = common.GenerateHMAC(key)
	err := common.RedisHSetField(fmt.Sprintf("token:%s", key), field, value)
	if err != nil {
		return err
	}
	return nil
}

// CacheGetTokenByKey 从缓存中获取 token，如果缓存中不存在，则从数据库中获取
func cacheGetTokenByKey(key string) (*Token, error) {
	hmacKey := common.GenerateHMAC(key)
	if !common.RedisEnabled {
		return nil, fmt.Errorf("redis is not enabled")
	}
	if _, dirty := dirtySaaSTokenCaches.Load(fmt.Sprintf("token:%s", hmacKey)); dirty {
		return nil, fmt.Errorf("token cache credit refresh is pending")
	}
	if common.RDB == nil {
		return nil, fmt.Errorf("redis client is not initialized")
	}
	cacheKey := "token:" + hmacKey
	fields, err := common.RDB.HGetAll(context.Background(), cacheKey).Result()
	if err != nil {
		return nil, err
	}
	expiry, err := strconv.ParseInt(fields["CacheExpiresAt"], 10, 64)
	if err != nil || fields["DeletedAt"] != "" || fields["RemainQuota"] == "" || fields["UsedQuota"] == "" {
		return nil, fmt.Errorf("incomplete token cache")
	}
	var token Token
	if err := common.DecodeRedisHash(fields, &token); err != nil {
		return nil, err
	}
	mac, err := token.authMAC(cacheKey, expiry)
	if err != nil || token.Id <= 0 || token.UserId <= 0 || !validAuthCacheMAC(mac, fields["CacheMAC"], expiry) {
		return nil, fmt.Errorf("unverified token cache")
	}
	token.Key = key
	return &token, nil
}
