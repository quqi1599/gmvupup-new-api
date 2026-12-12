package model

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

var dirtySaaSTokenCaches sync.Map

func tokenCacheKey(key string) string { return "token:" + common.GenerateHMAC(key) }
func tokenCreditWatermarkKey(key string) string {
	return "token:saas-credit:" + common.GenerateHMAC(key)
}

func tokenQuotaRevisionKey(key string) string {
	return "token:saas-quota-revision:" + common.GenerateHMAC(key)
}

const populateTokenCacheLua = `
local snapshot = tonumber(ARGV[1])
local watermark = tonumber(redis.call('GET', KEYS[2]) or '0')
local current = tonumber(redis.call('HGET', KEYS[1], 'SaaSCreditedQuota')) or 0
local revision = tonumber(ARGV[3])
local revisionFloor = tonumber(redis.call('GET', KEYS[3]) or '0')
local currentRevision = tonumber(redis.call('HGET', KEYS[1], 'SaaSQuotaRevision')) or 0
if revision < math.max(revisionFloor, currentRevision) then return 0 end
local warm = redis.call('HEXISTS', KEYS[1], 'Id') == 1
local target = math.max(snapshot, watermark, current)
-- A newer explicit edit may race delivery of a later credit. Its assigned
-- balance needs that credit delta; an ordinary old read must simply be rejected.
if snapshot < target and (not warm or revision <= currentRevision) then return 0 end
local remain = redis.call('HGET', KEYS[1], 'RemainQuota')
if not warm then redis.call('DEL', KEYS[1]) end
redis.call('HDEL', KEYS[1], 'DeletedAt')
redis.call('HSET', KEYS[1], unpack(ARGV, 4))
if warm and target > 0 and revision == currentRevision then
  -- Credit versions do not represent pending consumption. Preserve live quota.
  if remain and string.match(remain, '^%-?%d+$') then
    redis.call('HSET', KEYS[1], 'RemainQuota', remain)
  else
    current = snapshot
  end
  if target > current then
    redis.call('HINCRBY', KEYS[1], 'RemainQuota', string.format('%.0f', target-current))
  end
elseif snapshot < target then
  redis.call('HINCRBY', KEYS[1], 'RemainQuota', string.format('%.0f', target-snapshot))
end
-- UsedQuota follows the database: this fork's consumer only updates cached
-- RemainQuota. Freezing UsedQuota would hide usage even after batch flush.
redis.call('HSET', KEYS[1], 'SaaSCreditedQuota', string.format('%.0f', target))
if target > watermark then redis.call('SET', KEYS[2], string.format('%.0f', target)) end
if revision > revisionFloor then redis.call('SET', KEYS[3], ARGV[3]) end
local ttl = tonumber(ARGV[2])
if ttl > 0 then redis.call('EXPIRE', KEYS[1], ttl) end
return 1`

// This is the credit-specific integration hook, not a new consumption engine.
func cachePopulateTokenForCredit(token Token) error {
	if !common.RedisEnabled {
		return nil
	}
	if common.RDB == nil {
		return fmt.Errorf("redis client is not initialized")
	}
	key := tokenCacheKey(token.Key)
	if pending, dirty := dirtySaaSTokenCaches.Load(key); dirty {
		if token.SaaSCreditedQuota < pending.(int64) {
			return nil
		}
		// A current DB read heals a failed delivery after Redis recovers, without
		// requiring another POST or leaving the token in permanent DB fallback.
		if err := cacheApplySaaSTokenCredit(token.Key, token.SaaSCreditedQuota); err != nil {
			return err
		}
	}
	watermarkKey := tokenCreditWatermarkKey(token.Key)
	revisionKey := tokenQuotaRevisionKey(token.Key)
	token.Clean()
	ttl := authSnapshotTTL()
	expiry := time.Now().Add(time.Duration(ttl) * time.Second).UnixMilli()
	mac, err := token.authMAC(key, expiry)
	if err != nil {
		return err
	}
	args := []interface{}{token.SaaSCreditedQuota, ttl, token.SaaSQuotaRevision, "CacheExpiresAt", expiry, "CacheMAC", mac}
	v, typ := reflect.ValueOf(token), reflect.TypeOf(token)
	for i := 0; i < v.NumField(); i++ {
		field, value := typ.Field(i), v.Field(i)
		if field.Type.String() == "gorm.DeletedAt" {
			continue
		}
		if value.Kind() == reflect.Ptr {
			if value.IsNil() {
				args = append(args, field.Name, "")
				continue
			}
			value = value.Elem()
		}
		args = append(args, field.Name, fmt.Sprint(value.Interface()))
	}
	_, err = evalTokenCreditScript(populateTokenCacheLua, []string{key, watermarkKey, revisionKey}, args...)
	return err
}

// A cumulative database credit watermark makes cache delivery idempotent and
// order-independent, including after a lost Redis acknowledgement. The delta
// is added to the live cached balance, preserving any pending usage deductions.
const applySaaSTokenCreditLua = `
local target = tonumber(ARGV[1])
local floor = tonumber(redis.call('GET', KEYS[2]) or '0')
if target > floor then
  redis.call('SET', KEYS[2], ARGV[1])
else
  target = floor
end
if redis.call('HEXISTS', KEYS[1], 'Id') == 0 then return 0 end
local current = tonumber(redis.call('HGET', KEYS[1], 'SaaSCreditedQuota')) or 0
if target > current then
  redis.call('HINCRBY', KEYS[1], 'RemainQuota', string.format('%.0f', target-current))
  redis.call('HSET', KEYS[1], 'SaaSCreditedQuota', string.format('%.0f', target))
  if redis.call('HGET', KEYS[1], 'Status') == ARGV[2] and tonumber(redis.call('HGET', KEYS[1], 'RemainQuota')) > 0 then
    -- A status transition requires a new signed database snapshot.
    return 2
  end
end
return 1`

func cacheApplySaaSTokenCredit(key string, total int64) error {
	cacheKey := tokenCacheKey(key)
	for {
		pending, loaded := dirtySaaSTokenCaches.LoadOrStore(cacheKey, total)
		if !loaded {
			break
		}
		previous := pending.(int64)
		if previous >= total {
			total = previous
			break
		}
		if dirtySaaSTokenCaches.CompareAndSwap(cacheKey, previous, total) {
			break
		}
	}
	if common.RDB == nil {
		return fmt.Errorf("redis client is not initialized")
	}
	result, err := evalTokenCreditScript(applySaaSTokenCreditLua,
		[]string{cacheKey, tokenCreditWatermarkKey(key)}, total, common.TokenStatusExhausted)
	if err != nil {
		return err
	}
	dirtySaaSTokenCaches.CompareAndDelete(cacheKey, total)
	if result == 2 {
		var fresh Token
		if err := DB.Where(commonKeyCol+" = ?", key).First(&fresh).Error; err != nil {
			return err
		}
		return cacheSetToken(fresh)
	}
	return nil
}

// Keep deployed single-node credit/revision keys intact. A cluster rejecting
// a multi-slot script has not executed it. Only that error can be retried,
// with the original balance key used as the auxiliary keys' hash tag.
func evalTokenCreditScript(script string, keys []string, args ...any) (int, error) {
	ctx := context.Background()
	n, err := common.RDB.Eval(ctx, script, keys, args...).Int()
	if err == nil || !strings.HasPrefix(err.Error(), "CROSSSLOT ") {
		return n, err
	}
	tagged := tokenCreditSlotKeys(keys)
	return common.RDB.Eval(ctx, script, tagged, args...).Int()
}

func tokenCreditSlotKeys(keys []string) []string {
	tagged := []string{keys[0]}
	for _, key := range keys[1:] {
		tagged = append(tagged, key[:strings.LastIndexByte(key, ':')+1]+"{"+keys[0]+"}")
	}
	return tagged
}
