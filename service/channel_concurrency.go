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
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/google/uuid"
)

const (
	channelConcurrencyLeaseDuration = 90 * time.Second
	channelConcurrencyReadCache     = 100 * time.Millisecond
	channelConcurrencyReadCooldown  = time.Second
)

const acquireChannelConcurrencyScript = `
local key = KEYS[1]
local now_parts = redis.call('TIME')
local now = tonumber(now_parts[1]) * 1000 + math.floor(tonumber(now_parts[2]) / 1000)
redis.call('ZREMRANGEBYSCORE', key, '-inf', now)
local count = redis.call('ZCARD', key)
if count >= tonumber(ARGV[1]) then
  return -count - 1
end
redis.call('ZADD', key, now + tonumber(ARGV[2]), ARGV[3])
redis.call('PEXPIRE', key, tonumber(ARGV[2]) * 2)
return count + 1
`

const renewChannelConcurrencyScript = `
local key = KEYS[1]
local now_parts = redis.call('TIME')
local now = tonumber(now_parts[1]) * 1000 + math.floor(tonumber(now_parts[2]) / 1000)
redis.call('ZREMRANGEBYSCORE', key, '-inf', now)
if redis.call('ZSCORE', key, ARGV[1]) == false then
  return 0
end
redis.call('ZADD', key, now + tonumber(ARGV[2]), ARGV[1])
redis.call('PEXPIRE', key, tonumber(ARGV[2]) * 2)
return 1
`

const releaseChannelConcurrencyScript = `
local key = KEYS[1]
local now_parts = redis.call('TIME')
local now = tonumber(now_parts[1]) * 1000 + math.floor(tonumber(now_parts[2]) / 1000)
redis.call('ZREMRANGEBYSCORE', key, '-inf', now)
redis.call('ZREM', key, ARGV[1])
local count = redis.call('ZCARD', key)
if count == 0 then
  redis.call('DEL', key)
end
return count
`

const currentChannelConcurrencyScript = `
local key = KEYS[1]
local now_parts = redis.call('TIME')
local now = tonumber(now_parts[1]) * 1000 + math.floor(tonumber(now_parts[2]) / 1000)
redis.call('ZREMRANGEBYSCORE', key, '-inf', now)
return redis.call('ZCARD', key)
`

type channelConcurrencyState struct {
	current atomic.Int64

	sharedMu sync.Mutex
	nextRead time.Time
	reading  chan struct{}
}

func (s *channelConcurrencyState) recordSharedCount(count int64) {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	s.current.Store(count)
	s.nextRead = time.Now().Add(channelConcurrencyReadCache)
	// A reservation or release supersedes a pending read. Wake its waiters
	// immediately and discard the old response when it arrives.
	if s.reading != nil {
		close(s.reading)
		s.reading = nil
	}
}

func (s *channelConcurrencyState) sharedCount(read func() (int64, error)) int {
	s.sharedMu.Lock()
	if time.Now().Before(s.nextRead) {
		s.sharedMu.Unlock()
		return int(s.current.Load())
	}
	if done := s.reading; done != nil {
		s.sharedMu.Unlock()
		<-done
		return int(s.current.Load())
	}
	done := make(chan struct{})
	s.reading = done
	s.sharedMu.Unlock()

	count, err := read()
	if err != nil {
		common.SysError("failed to read shared channel concurrency: " + err.Error())
	}
	s.sharedMu.Lock()
	if s.reading == done {
		if err != nil {
			s.nextRead = time.Now().Add(channelConcurrencyReadCooldown)
		} else {
			s.current.Store(count)
			s.nextRead = time.Now().Add(channelConcurrencyReadCache)
		}
		close(done)
		s.reading = nil
	}
	s.sharedMu.Unlock()
	return int(s.current.Load())
}

var channelConcurrencyStates sync.Map // map[int]*channelConcurrencyState

func channelConcurrencyStateFor(channelID int) *channelConcurrencyState {
	if state, ok := channelConcurrencyStates.Load(channelID); ok {
		return state.(*channelConcurrencyState)
	}
	state := &channelConcurrencyState{}
	actual, _ := channelConcurrencyStates.LoadOrStore(channelID, state)
	return actual.(*channelConcurrencyState)
}

func sharedChannelConcurrencyKey(channelID int) string {
	return "new-api:channel-concurrency:" + model.CacheDatabaseScope() + ":" + strconv.Itoa(channelID)
}

// ChannelConcurrencyLease represents one process-safe reservation. In
// multi-node deployments, Redis owns the reservation and its expiry. A
// heartbeat keeps long streaming requests reserved until they finish.
type ChannelConcurrencyLease struct {
	channelID int
	token     string
	local     bool
	stop      chan struct{}
	once      sync.Once
}

// TryAcquireChannelConcurrency atomically reserves one active upstream request.
// Redis errors fail closed when Redis is configured, so a cache outage cannot
// cause multiple New API instances to overrun the same channel limit.
func TryAcquireChannelConcurrency(channelID, limit int) (*ChannelConcurrencyLease, bool) {
	if channelID <= 0 || limit <= 0 {
		return nil, false
	}

	state := channelConcurrencyStateFor(channelID)
	if !common.RedisEnabled || common.RDB == nil {
		for {
			current := state.current.Load()
			if current >= int64(limit) {
				return nil, false
			}
			if state.current.CompareAndSwap(current, current+1) {
				return &ChannelConcurrencyLease{channelID: channelID, local: true}, true
			}
		}
	}

	token := uuid.NewString()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	result, err := common.RDB.Eval(
		ctx,
		acquireChannelConcurrencyScript,
		[]string{sharedChannelConcurrencyKey(channelID)},
		limit,
		channelConcurrencyLeaseDuration.Milliseconds(),
		token,
	).Int64()
	if err != nil {
		common.SysError("failed to acquire shared channel concurrency: " + err.Error())
		return nil, false
	}
	if result <= 0 {
		state.recordSharedCount(-result - 1)
		return nil, false
	}

	state.recordSharedCount(result)
	lease := &ChannelConcurrencyLease{
		channelID: channelID,
		token:     token,
		stop:      make(chan struct{}),
	}
	go lease.renew()
	return lease, true
}

func (lease *ChannelConcurrencyLease) renew() {
	interval := channelConcurrencyLeaseDuration / 3
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-lease.stop:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			result, err := common.RDB.Eval(
				ctx,
				renewChannelConcurrencyScript,
				[]string{sharedChannelConcurrencyKey(lease.channelID)},
				lease.token,
				channelConcurrencyLeaseDuration.Milliseconds(),
			).Int()
			cancel()
			if err != nil {
				common.SysError("failed to renew shared channel concurrency: " + err.Error())
				continue
			}
			if result != 1 {
				common.SysError("shared channel concurrency lease expired before request completion")
				return
			}
		}
	}
}

// Release relinquishes this request's reservation. Token-based deletion keeps
// delayed cleanup from reducing a different request's active reservation.
func (lease *ChannelConcurrencyLease) Release() {
	if lease == nil {
		return
	}
	lease.once.Do(func() {
		if lease.local {
			releaseLocalChannelConcurrency(lease.channelID)
			return
		}
		close(lease.stop)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		result, err := common.RDB.Eval(
			ctx,
			releaseChannelConcurrencyScript,
			[]string{sharedChannelConcurrencyKey(lease.channelID)},
			lease.token,
		).Int64()
		if err != nil {
			common.SysError("failed to release shared channel concurrency: " + err.Error())
			return
		}
		channelConcurrencyStateFor(lease.channelID).recordSharedCount(result)
	})
}

func releaseLocalChannelConcurrency(channelID int) {
	stateValue, ok := channelConcurrencyStates.Load(channelID)
	if !ok {
		return
	}
	state := stateValue.(*channelConcurrencyState)
	for {
		current := state.current.Load()
		if current <= 0 {
			return
		}
		if state.current.CompareAndSwap(current, current-1) {
			return
		}
	}
}

func CurrentChannelConcurrency(channelID int) int {
	if channelID <= 0 {
		return 0
	}
	state := channelConcurrencyStateFor(channelID)
	if !common.RedisEnabled || common.RDB == nil {
		return int(state.current.Load())
	}
	return state.sharedCount(func() (int64, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return common.RDB.Eval(
			ctx,
			currentChannelConcurrencyScript,
			[]string{sharedChannelConcurrencyKey(channelID)},
		).Int64()
	})
}
