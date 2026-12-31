package service

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

type dependencyHealth struct {
	OK                  bool  `json:"ok"`
	LatencyMS           int64 `json:"latency_ms"`
	ConsecutiveFailures int   `json:"consecutive_failures"`
}

type healthIssue struct {
	Metric          string `json:"metric"`
	Status          string `json:"status"`
	Since           int64  `json:"since"`
	RecoverySeconds int64  `json:"recovery_seconds"`
	HealthySeconds  int64  `json:"healthy_seconds"`
}

type InstanceHealth struct {
	Status     string            `json:"status"`
	SampledAt  int64             `json:"sampled_at"`
	PostgreSQL dependencyHealth  `json:"postgresql"`
	Redis      *dependencyHealth `json:"redis,omitempty"`
	Issues     []healthIssue     `json:"issues"`
}

type healthSample struct {
	at               time.Time
	cpu, memory      float64
	upload, download *float64
	samplingOK       bool
	postgresql       dependencyHealth
	redis            *dependencyHealth
}

type instanceSnapshot struct {
	resources common.SystemStatus
	health    InstanceHealth
	at        time.Time
}

var latestInstance atomic.Pointer[instanceSnapshot]

func InstanceReady() bool {
	snapshot := latestInstance.Load()
	return snapshot != nil && snapshot.ready(time.Now())
}

func (s *instanceSnapshot) ready(now time.Time) bool {
	return now.Sub(s.at) <= healthSampleMaxAge && (s.health.Status == "healthy" || s.health.Status == "warning")
}

// A single timed SELECT and PING per sampling interval, independent of the
// number of dashboard readers and external checkers.
func collectInstanceHealth(policy *healthPolicy, at time.Time) *instanceSnapshot {
	resources := common.RefreshSystemStatus()
	s := healthSample{
		at: at, cpu: resources.CPUUsage, memory: resources.MemoryUsage,
		samplingOK: resources.CPUCores > 0 && resources.MemoryTotalBytes > 0,
	}
	limits := instanceLimits.Load()
	if limits != nil && (limits.UploadMbps != nil || limits.DownloadMbps != nil) {
		if resources.Network == nil {
			s.samplingOK = false
		} else {
			s.upload = bandwidthPercent(resources.Network.UploadMbps, limits.UploadMbps)
			s.download = bandwidthPercent(resources.Network.DownloadMbps, limits.DownloadMbps)
		}
	}

	var lastPG, lastRedis int
	if previous := latestInstance.Load(); previous != nil {
		lastPG = previous.health.PostgreSQL.ConsecutiveFailures
		if previous.health.Redis != nil {
			lastRedis = previous.health.Redis.ConsecutiveFailures
		}
	}
	pg := make(chan dependencyHealth, 1)
	go func() {
		pg <- checkDependency(lastPG, func(ctx context.Context) bool {
			db, err := model.DB.DB()
			if err != nil {
				return false
			}
			var one int
			return db.QueryRowContext(ctx, "SELECT 1").Scan(&one) == nil && one == 1
		})
	}()
	if common.RedisEnabled {
		result := checkDependency(lastRedis, func(ctx context.Context) bool {
			pong, err := common.RDB.Ping(ctx).Result()
			return err == nil && pong == "PONG"
		})
		s.redis = &result
	}
	s.postgresql = <-pg
	return &instanceSnapshot{resources: resources, health: policy.evaluate(s), at: at}
}

func checkDependency(failures int, check func(context.Context) bool) dependencyHealth {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ok := check(ctx)
	elapsed := time.Since(start)
	result := dependencyHealth{OK: ok && elapsed < 3*time.Second, LatencyMS: elapsed.Milliseconds()}
	if !result.OK {
		result.ConsecutiveFailures = failures + 1
	}
	return result
}

func bandwidthPercent(mbps float64, limit *float64) *float64 {
	if limit == nil {
		return nil
	}
	percent := mbps * 100 / *limit
	return &percent
}
