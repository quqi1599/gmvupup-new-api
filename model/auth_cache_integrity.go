package model

import (
	"crypto/hmac"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// authCacheMAC binds cache metadata to its purpose and Redis key. Only
// database snapshots or server-created session states may be signed.
func authCacheMAC(key string, metadata any) (string, error) {
	payload, err := common.Marshal(metadata)
	if err != nil {
		return "", err
	}
	return common.GenerateHMACWithKey([]byte("auth-cache-v1:"+common.CryptoSecret), key+"\x00"+string(payload)), nil
}

func validAuthCacheMAC(expected, actual string, expiresAt int64) bool {
	return expiresAt > time.Now().UnixMilli() && hmac.Equal([]byte(expected), []byte(actual))
}

// A signed snapshot expires independently of the Redis key TTL. Keep live
// counters out of the signature: quota reservations, credits and refunds may
// change them without replacing the authentication metadata.
func authSnapshotTTL() int {
	if ttl := common.RedisKeyCacheSeconds(); ttl > 0 {
		return ttl
	}
	return 60
}

func (user UserBase) authMAC(epoch string, expires int64) (string, error) {
	user.Quota = 0
	return authCacheMAC(getUserCacheKey(user.Id), struct {
		User    UserBase
		Schema  int
		Epoch   string
		Expires int64
	}{user, user.CacheSchema, epoch, expires})
}

func (token Token) authMAC(cacheKey string, expires int64) (string, error) {
	token.Clean()
	token.RemainQuota, token.UsedQuota, token.AccessedTime = 0, 0, 0
	if token.AllowIps != nil && *token.AllowIps == "" {
		token.AllowIps = nil
	}
	// SaaS ownership and effective group are deliberately absent from the
	// public Token JSON. Include them explicitly in the private signature.
	return authCacheMAC(cacheKey, struct {
		Token     Token
		GiftOwner string
		UserGroup string
		Expires   int64
	}{token, token.SaaSGiftAccountID, token.UserGroup, expires})
}

// Take a private copy before returning the row to mutable callers. A later
// caller edit (including clearing the key) must never be signed by a worker.
func (token Token) authSnapshot() Token {
	if token.AllowIps != nil {
		ips := *token.AllowIps
		token.AllowIps = &ips
	}
	if token.RPMRateLimit != nil {
		limit := *token.RPMRateLimit
		token.RPMRateLimit = &limit
	}
	return token
}
