package common

import (
	"os"
	"testing"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerificationCodeStoresAndDeletesInMemory(t *testing.T) {
	previousRedisEnabled, previousRedis := RedisEnabled, RDB
	RedisEnabled = false
	RDB = nil
	t.Cleanup(func() {
		RedisEnabled, RDB = previousRedisEnabled, previousRedis
	})

	require.NoError(t, RegisterVerificationCodeWithKey("user@example.com", "123456", EmailVerificationPurpose))
	valid, err := VerifyCodeWithKey("user@example.com", "123456", EmailVerificationPurpose)
	require.NoError(t, err)
	assert.True(t, valid)
	valid, err = VerifyCodeWithKey("user@example.com", "000000", EmailVerificationPurpose)
	require.NoError(t, err)
	assert.False(t, valid)
	valid, err = VerifyCodeWithKey("user@example.com", "123456", PasswordResetPurpose)
	require.NoError(t, err)
	assert.False(t, valid)

	DeleteKey("user@example.com", EmailVerificationPurpose)
	valid, err = VerifyCodeWithKey("user@example.com", "123456", EmailVerificationPurpose)
	require.NoError(t, err)
	assert.False(t, valid)
}

func TestVerificationCodeUsesSharedRedisWhenEnabled(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run the shared Redis verification test")
	}
	clientA := redis.NewClient(&redis.Options{Addr: addr, DB: 14})
	clientB := redis.NewClient(&redis.Options{Addr: addr, DB: 14})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})
	require.NoError(t, clientA.Ping(t.Context()).Err())
	require.NoError(t, clientB.Ping(t.Context()).Err())

	previousRedisEnabled, previousRedis := RedisEnabled, RDB
	RedisEnabled = true
	RDB = clientA
	t.Cleanup(func() {
		RedisEnabled, RDB = previousRedisEnabled, previousRedis
	})

	key := "shared-redis-verification@example.com"
	require.NoError(t, RegisterVerificationCodeWithKey(key, "123456", EmailVerificationPurpose))
	redisKey := verificationRedisKey(key, EmailVerificationPurpose)
	assert.NotContains(t, redisKey, key)

	RDB = clientB
	valid, err := VerifyCodeWithKey(key, "123456", EmailVerificationPurpose)
	require.NoError(t, err)
	assert.True(t, valid)
	valid, err = VerifyCodeWithKey(key, "wrong", EmailVerificationPurpose)
	require.NoError(t, err)
	assert.False(t, valid)

	DeleteKey(key, EmailVerificationPurpose)
	valid, err = VerifyCodeWithKey(key, "123456", EmailVerificationPurpose)
	require.NoError(t, err)
	assert.False(t, valid)
	assert.NoError(t, clientA.Del(t.Context(), redisKey).Err())
}

func TestVerificationCodeExpiresFromLocalStorage(t *testing.T) {
	previousRedisEnabled, previousRedis := RedisEnabled, RDB
	previousValidMinutes := VerificationValidMinutes
	RedisEnabled = false
	RDB = nil
	VerificationValidMinutes = 1
	t.Cleanup(func() {
		RedisEnabled, RDB = previousRedisEnabled, previousRedis
		VerificationValidMinutes = previousValidMinutes
	})

	require.NoError(t, RegisterVerificationCodeWithKey("expired@example.com", "123456", EmailVerificationPurpose))
	verificationMutex.Lock()
	value := verificationMap[EmailVerificationPurpose+"expired@example.com"]
	value.time = time.Now().Add(-time.Minute)
	verificationMap[EmailVerificationPurpose+"expired@example.com"] = value
	verificationMutex.Unlock()

	valid, err := VerifyCodeWithKey("expired@example.com", "123456", EmailVerificationPurpose)
	require.NoError(t, err)
	assert.False(t, valid)
}
