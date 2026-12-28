/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
package service

import (
	"context"
	"maps"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
)

const (
	channelConcurrencyInterval = time.Minute
	channelConcurrencyTTL      = 2 * time.Minute
)

// Replace the entire instance report, including when the instance is idle.
// Use Redis time for all reporters. The expiry index lets us evict individual
// reports on Redis versions without hash-field expiration.
const syncChannelConcurrencyScript = `
local reports, updated = KEYS[1], KEYS[2]
local instance, counts, ttl = ARGV[1], ARGV[2], tonumber(ARGV[3])
local now = tonumber(redis.call('TIME')[1])
redis.call('HSET', reports, instance, counts)
redis.call('ZADD', updated, now, instance)
for _, id in ipairs(redis.call('ZRANGEBYSCORE', updated, '-inf', now - ttl)) do
  redis.call('HDEL', reports, id)
  redis.call('ZREM', updated, id)
end
redis.call('EXPIRE', reports, ttl)
redis.call('EXPIRE', updated, ttl)
return redis.call('HVALS', reports)
`

type channelConcurrencyTracker struct {
	mu       sync.RWMutex
	active   map[int]int
	totals   map[int]int
	syncedAt time.Time
}

var channelConcurrency = &channelConcurrencyTracker{active: make(map[int]int)}

// BeginChannelRequest counts one local upstream attempt. Defer the returned
// function at the attempt boundary so retries and streams are counted once.
func BeginChannelRequest(channelID int) func() {
	tracker := channelConcurrency
	tracker.mu.Lock()
	tracker.active[channelID]++
	tracker.mu.Unlock()
	return func() {
		tracker.mu.Lock()
		tracker.active[channelID]--
		if tracker.active[channelID] == 0 {
			delete(tracker.active, channelID)
		}
		tracker.mu.Unlock()
	}
}

// CurrentChannelConcurrency returns the same advisory count for routing and
// the admin UI. The last successful sum already includes this instance.
func CurrentChannelConcurrency(channelID int) int {
	tracker := channelConcurrency
	tracker.mu.RLock()
	defer tracker.mu.RUnlock()
	if time.Since(tracker.syncedAt) < channelConcurrencyTTL {
		return tracker.totals[channelID]
	}
	return tracker.active[channelID]
}

func (tracker *channelConcurrencyTracker) sync(ctx context.Context, client *redis.Client, scope, instance string) error {
	tracker.mu.RLock()
	active := maps.Clone(tracker.active)
	tracker.mu.RUnlock()

	payload, err := common.Marshal(active)
	if err != nil {
		return err
	}
	key := "new-api:channel-concurrency:{" + scope + "}"
	reports, err := client.Eval(ctx, syncChannelConcurrencyScript, []string{key + ":reports", key + ":updated"},
		instance, payload, int(channelConcurrencyTTL/time.Second)).StringSlice()
	if err != nil {
		return err
	}

	totals := make(map[int]int)
	for _, report := range reports {
		var counts map[int]int
		if err := common.UnmarshalJsonStr(report, &counts); err != nil {
			return err
		}
		for id, count := range counts {
			totals[id] += count
		}
	}
	tracker.mu.Lock()
	tracker.totals = totals
	tracker.syncedAt = time.Now()
	tracker.mu.Unlock()
	return nil
}

// SyncChannelConcurrency runs once per process on both master and slave nodes.
func SyncChannelConcurrency() {
	scope, instance := model.CacheDatabaseScope(), uuid.NewString()
	ticker := time.NewTicker(channelConcurrencyInterval)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := channelConcurrency.sync(ctx, common.RDB, scope, instance)
		cancel()
		if err != nil {
			common.SysError("failed to sync channel concurrency: " + err.Error())
		}
		<-ticker.C
	}
}
