package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Supply uninterrupted 10-second samples using a deterministic clock.
func sampleFor(p *healthPolicy, s *healthSample, seconds int) InstanceHealth {
	var h InstanceHealth
	for elapsed := 0; elapsed < seconds; elapsed += 10 {
		s.at = s.at.Add(10 * time.Second)
		h = p.evaluate(*s)
	}
	return h
}

func healthyNode(t *testing.T) (healthPolicy, healthSample) {
	t.Helper()
	p := healthPolicy{}
	s := healthSample{at: time.Unix(1000, 0), samplingOK: true, postgresql: dependencyHealth{OK: true}}
	p.evaluate(s)
	require.Equal(t, "healthy", sampleFor(&p, &s, 180).Status)
	return p, s
}

func TestHealthPolicyStartupAndLostSamples(t *testing.T) {
	var p healthPolicy
	s := healthSample{at: time.Unix(1000, 0), samplingOK: true, postgresql: dependencyHealth{OK: true}}
	h := p.evaluate(s)
	assert.Equal(t, "recovering", h.Status)
	require.Len(t, h.Issues, 1)
	assert.Equal(t, "service", h.Issues[0].Metric)
	h = sampleFor(&p, &s, 170)
	require.Len(t, h.Issues, 1)
	assert.Equal(t, int64(170), h.Issues[0].HealthySeconds)
	assert.Equal(t, "healthy", sampleFor(&p, &s, 10).Status)
	s.samplingOK = false
	assert.Equal(t, "warning", sampleFor(&p, &s, 30).Status)
	assert.Equal(t, "degraded", sampleFor(&p, &s, 10).Status)
	s.samplingOK = true
	assert.Equal(t, "recovering", sampleFor(&p, &s, 10).Status)
	assert.Equal(t, "healthy", sampleFor(&p, &s, 180).Status)
}

func TestHealthPolicyResourceWindows(t *testing.T) {
	for _, tc := range []struct {
		metric         string
		high, low      float64
		hold, recovery int
	}{
		{"cpu", 90, 70, 60, 300},
		{"memory", 90, 80, 30, 300},
		{"upload", 85, 65, 30, 900},
		{"download", 85, 65, 30, 900},
	} {
		t.Run(tc.metric, func(t *testing.T) {
			p, s := healthyNode(t)
			s.upload, s.download = new(float64), new(float64)
			value := map[string]*float64{"cpu": &s.cpu, "memory": &s.memory, "upload": s.upload, "download": s.download}[tc.metric]
			*value = tc.high
			assert.Equal(t, "warning", sampleFor(&p, &s, tc.hold).Status)
			*value = tc.high - 1
			assert.Equal(t, "healthy", sampleFor(&p, &s, 10).Status)
			*value = tc.high
			assert.Equal(t, "warning", sampleFor(&p, &s, tc.hold).Status)
			h := sampleFor(&p, &s, 10)
			require.Equal(t, "degraded", h.Status)
			require.Len(t, h.Issues, 1)
			assert.Equal(t, tc.metric, h.Issues[0].Metric)
			assert.Equal(t, s.at.Unix()-int64(tc.hold), h.Issues[0].Since)
			*value = tc.low
			assert.Equal(t, "recovering", sampleFor(&p, &s, 20).Status)
			*value = tc.low + 1
			assert.Equal(t, "degraded", sampleFor(&p, &s, 10).Status)
			*value = tc.low
			assert.Equal(t, "recovering", sampleFor(&p, &s, tc.recovery).Status)
			assert.Equal(t, "healthy", sampleFor(&p, &s, 10).Status)
		})
	}
}

func TestHealthPolicyDependencyFailures(t *testing.T) {
	for _, metric := range []string{"postgresql", "redis"} {
		t.Run(metric, func(t *testing.T) {
			p, s := healthyNode(t)
			s.redis = &dependencyHealth{OK: true}
			probe := &s.postgresql
			if metric == "redis" {
				probe = s.redis
			}
			*probe = dependencyHealth{ConsecutiveFailures: 1}
			assert.Equal(t, "warning", sampleFor(&p, &s, 10).Status)
			*probe = dependencyHealth{OK: true}
			assert.Equal(t, "healthy", sampleFor(&p, &s, 10).Status)
			*probe = dependencyHealth{ConsecutiveFailures: 1}
			assert.Equal(t, "warning", sampleFor(&p, &s, 10).Status)
			probe.ConsecutiveFailures = 2
			h := sampleFor(&p, &s, 10)
			assert.Equal(t, "degraded", h.Status)
			require.Len(t, h.Issues, 1)
			assert.Equal(t, metric, h.Issues[0].Metric)
			*probe = dependencyHealth{OK: true}
			assert.Equal(t, "recovering", sampleFor(&p, &s, 180).Status)
			assert.Equal(t, "healthy", sampleFor(&p, &s, 10).Status)
		})
	}
}

func TestHealthPolicyIndependentRecoveryAndSamplingGap(t *testing.T) {
	p, s := healthyNode(t)
	rate := 86.0
	s.upload = &rate
	s.redis = &dependencyHealth{ConsecutiveFailures: 2}
	h := sampleFor(&p, &s, 40)
	require.Len(t, h.Issues, 2)
	assert.Equal(t, "degraded", h.Status)
	rate = 50
	s.redis = &dependencyHealth{OK: true}
	h = sampleFor(&p, &s, 190)
	require.Len(t, h.Issues, 1)
	assert.Equal(t, "upload", h.Issues[0].Metric)
	assert.Equal(t, int64(180), h.Issues[0].HealthySeconds)
	s.at = s.at.Add(16 * time.Minute)
	h = p.evaluate(s)
	require.Len(t, h.Issues, 2)
	assert.Equal(t, "recovering", h.Status)
	for _, issue := range h.Issues {
		assert.Zero(t, issue.HealthySeconds)
	}
	assert.Equal(t, "recovering", sampleFor(&p, &s, 890).Status)
	assert.Equal(t, "healthy", sampleFor(&p, &s, 10).Status)
}

func TestHealthPolicyMissingBandwidthResetsRecovery(t *testing.T) {
	p, s := healthyNode(t)
	rate := 90.0
	s.download = &rate
	assert.Equal(t, "degraded", sampleFor(&p, &s, 40).Status)
	rate = 50
	assert.Equal(t, "recovering", sampleFor(&p, &s, 890).Status)
	s.download, s.samplingOK = nil, false
	assert.Equal(t, "degraded", sampleFor(&p, &s, 10).Status)
	s.download, s.samplingOK = &rate, true
	h := sampleFor(&p, &s, 10)
	require.Len(t, h.Issues, 1)
	assert.Equal(t, "recovering", h.Status)
	assert.Zero(t, h.Issues[0].HealthySeconds)
}
