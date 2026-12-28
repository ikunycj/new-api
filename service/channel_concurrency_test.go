/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
package service

import (
	"os"
	"testing"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelConcurrencyTracksOverlappingAttemptsLocally(t *testing.T) {
	const id = 987654321
	finishFirst := BeginChannelRequest(id)
	finishSecond := BeginChannelRequest(id)
	assert.Equal(t, 2, CurrentChannelConcurrency(id))
	finishFirst()
	assert.Equal(t, 1, CurrentChannelConcurrency(id))
	finishSecond()
	assert.Zero(t, CurrentChannelConcurrency(id))
}

func TestChannelConcurrencySyncFailureKeepsSnapshotThenUsesLocalCounts(t *testing.T) {
	previous := channelConcurrency
	t.Cleanup(func() { channelConcurrency = previous })
	channelConcurrency = &channelConcurrencyTracker{
		active:   make(map[int]int),
		totals:   map[int]int{1: 9},
		syncedAt: time.Now(),
	}
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	require.NoError(t, client.Close())

	defer BeginChannelRequest(1)()
	defer BeginChannelRequest(2)()
	require.Error(t, channelConcurrency.sync(t.Context(), client, "test", "a"))
	assert.Equal(t, 9, CurrentChannelConcurrency(1))
	assert.Zero(t, CurrentChannelConcurrency(2), "a missing channel in a fresh snapshot has zero load")

	channelConcurrency.syncedAt = time.Now().Add(-2 * time.Minute)
	require.Error(t, channelConcurrency.sync(t.Context(), client, "test", "a"))
	assert.Equal(t, 1, CurrentChannelConcurrency(1))
	assert.Equal(t, 1, CurrentChannelConcurrency(2))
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

	previous := channelConcurrency
	t.Cleanup(func() { channelConcurrency = previous })
	channelConcurrency = &channelConcurrencyTracker{active: make(map[int]int)}
	peer := &channelConcurrencyTracker{active: map[int]int{1: 3, 2: 5}}
	scope := uuid.NewString()
	ctx := t.Context()
	finish := BeginChannelRequest(1)
	require.NoError(t, peer.sync(ctx, clientB, scope, "b"))
	require.NoError(t, channelConcurrency.sync(ctx, clientA, scope, "a"))
	assert.Equal(t, 4, CurrentChannelConcurrency(1))
	assert.Equal(t, 5, CurrentChannelConcurrency(2))

	// Between refreshes, neither an attempt ending nor a peer publishing a
	// replacement report changes the snapshot used by this node.
	finish()
	peer.active = map[int]int{1: 7}
	require.NoError(t, peer.sync(ctx, clientB, scope, "b"))
	assert.Equal(t, 4, CurrentChannelConcurrency(1))
	require.NoError(t, channelConcurrency.sync(ctx, clientA, scope, "a"))
	assert.Equal(t, 7, CurrentChannelConcurrency(1))
	assert.Zero(t, CurrentChannelConcurrency(2))

	// Simulate a stopped peer without sleeping through the expiry window.
	updated := "new-api:channel-concurrency:{" + scope + "}:updated"
	require.NoError(t, clientA.ZAdd(ctx, updated, &redis.Z{Member: "b", Score: 0}).Err())
	require.NoError(t, channelConcurrency.sync(ctx, clientA, scope, "a"))
	assert.Zero(t, CurrentChannelConcurrency(1))
}
