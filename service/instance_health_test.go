package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstanceReadyUsesOnlyFreshLocalHealth(t *testing.T) {
	previous := latestInstance.Swap(nil)
	t.Cleanup(func() { latestInstance.Store(previous) })
	assert.False(t, InstanceReady())
	now := time.Now()
	for _, status := range []string{"healthy", "warning", "degraded", "recovering"} {
		snapshot := &instanceSnapshot{at: now, health: InstanceHealth{Status: status}}
		latestInstance.Store(snapshot)
		assert.Equal(t, status == "healthy" || status == "warning", InstanceReady(), status)
		assert.False(t, snapshot.ready(now.Add(31*time.Second)), status)
	}
}

func TestInstanceDependencyChecks(t *testing.T) {
	failed := func(ctx context.Context) bool {
		_, bounded := ctx.Deadline()
		assert.True(t, bounded)
		return false
	}
	first := checkDependency(0, failed)
	assert.False(t, first.OK)
	assert.Equal(t, 1, first.ConsecutiveFailures)
	second := checkDependency(first.ConsecutiveFailures, failed)
	assert.Equal(t, 2, second.ConsecutiveFailures)
	recovered := checkDependency(second.ConsecutiveFailures, func(context.Context) bool { return true })
	assert.True(t, recovered.OK)
	assert.Zero(t, recovered.ConsecutiveFailures)
}

func TestInstanceBandwidthPerNode(t *testing.T) {
	assert.Nil(t, bandwidthPercent(80, nil))
	for _, limit := range []float64{25, 100} {
		for _, pct := range []float64{65, 85, 110} {
			usage := bandwidthPercent(pct*limit/100, &limit)
			require.NotNil(t, usage)
			assert.Equal(t, pct, *usage)
		}
	}
}
