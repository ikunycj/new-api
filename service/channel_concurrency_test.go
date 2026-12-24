/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package service

import (
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func releaseTestChannelConcurrencyLeases(leases []*ChannelConcurrencyLease) {
	for _, lease := range leases {
		lease.Release()
	}
}

func TestChannelConcurrencyAcquireAndRelease(t *testing.T) {
	previousRedisEnabled, previousRedis := common.RedisEnabled, common.RDB
	common.RedisEnabled = false
	common.RDB = nil
	t.Cleanup(func() {
		common.RedisEnabled, common.RDB = previousRedisEnabled, previousRedis
	})

	channelID := 987654321
	lease1, acquired := TryAcquireChannelConcurrency(channelID, 2)
	require.True(t, acquired)
	lease2, acquired := TryAcquireChannelConcurrency(channelID, 2)
	require.True(t, acquired)
	lease3, acquired := TryAcquireChannelConcurrency(channelID, 2)
	assert.False(t, acquired)
	assert.Nil(t, lease3)
	assert.Equal(t, 2, CurrentChannelConcurrency(channelID))

	lease1.Release()
	assert.Equal(t, 1, CurrentChannelConcurrency(channelID))
	lease3, acquired = TryAcquireChannelConcurrency(channelID, 2)
	require.True(t, acquired)
	lease2.Release()
	lease3.Release()
	lease1.Release()
	assert.Equal(t, 0, CurrentChannelConcurrency(channelID))
}

func TestChannelConcurrencyRejectsInvalidInputs(t *testing.T) {
	assert.Nil(t, func() *ChannelConcurrencyLease {
		lease, acquired := TryAcquireChannelConcurrency(0, 100)
		assert.False(t, acquired)
		return lease
	}())
	assert.Nil(t, func() *ChannelConcurrencyLease {
		lease, acquired := TryAcquireChannelConcurrency(1, 0)
		assert.False(t, acquired)
		return lease
	}())
	assert.Equal(t, 0, CurrentChannelConcurrency(1))
}

func TestSharedChannelConcurrencyAcrossRedisClients(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run the shared Redis channel concurrency test")
	}
	clientA := redis.NewClient(&redis.Options{Addr: addr, DB: 15})
	clientB := redis.NewClient(&redis.Options{Addr: addr, DB: 15})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})
	require.NoError(t, clientA.Ping(t.Context()).Err())
	require.NoError(t, clientB.Ping(t.Context()).Err())

	previousRedisEnabled, previousRedis := common.RedisEnabled, common.RDB
	common.RedisEnabled = true
	common.RDB = clientA
	t.Cleanup(func() {
		common.RedisEnabled, common.RDB = previousRedisEnabled, previousRedis
	})

	channelID := int(time.Now().UnixNano() % 1000000000)
	channelConcurrencyStates.Delete(channelID)
	t.Cleanup(func() { channelConcurrencyStates.Delete(channelID) })

	leaseA, acquired := TryAcquireChannelConcurrency(channelID, 1)
	require.True(t, acquired)
	assert.Equal(t, 1, CurrentChannelConcurrency(channelID))

	common.RDB = clientB
	leaseB, acquired := TryAcquireChannelConcurrency(channelID, 1)
	assert.False(t, acquired)
	assert.Nil(t, leaseB)
	assert.Equal(t, 1, CurrentChannelConcurrency(channelID))

	leaseA.Release()
	assert.Equal(t, 0, CurrentChannelConcurrency(channelID))
	leaseB, acquired = TryAcquireChannelConcurrency(channelID, 1)
	require.True(t, acquired)
	leaseB.Release()
}

func TestSharedChannelConcurrencyFailsClosedWhenRedisIsUnavailable(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 25 * time.Millisecond, ReadTimeout: 25 * time.Millisecond, WriteTimeout: 25 * time.Millisecond})
	t.Cleanup(func() { _ = client.Close() })

	previousRedisEnabled, previousRedis := common.RedisEnabled, common.RDB
	common.RedisEnabled = true
	common.RDB = client
	t.Cleanup(func() {
		common.RedisEnabled, common.RDB = previousRedisEnabled, previousRedis
	})

	lease, acquired := TryAcquireChannelConcurrency(999001, 1)
	assert.False(t, acquired)
	assert.Nil(t, lease)
}
