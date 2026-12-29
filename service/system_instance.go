package service

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"

	"github.com/bytedance/gopkg/util/gopool"
)

const systemInstanceReportInterval = 30 * time.Second

var systemInstanceReporterOnce sync.Once

type SystemInstanceInfo struct {
	SchemaVersion int                       `json:"schema_version"`
	Node          common.NodeIdentity       `json:"node"`
	Role          SystemInstanceRoleInfo    `json:"role"`
	Runtime       SystemInstanceRuntimeInfo `json:"runtime"`
	Host          SystemInstanceHostInfo    `json:"host"`
	Resources     SystemInstanceResources   `json:"resources,omitempty"`
	Health        InstanceHealth            `json:"health"`
	Extra         map[string]any            `json:"extra,omitempty"`
}

type SystemInstanceRoleInfo struct {
	IsMaster bool `json:"is_master"`
}

type SystemInstanceRuntimeInfo struct {
	Version   string `json:"version"`
	GOOS      string `json:"goos"`
	GOARCH    string `json:"goarch"`
	StartedAt int64  `json:"started_at"`
}

type SystemInstanceHostInfo struct {
	Hostname string `json:"hostname"`
}

type SystemInstanceResources struct {
	CPU     SystemInstanceCPUMetrics     `json:"cpu"`
	Memory  SystemInstanceMemoryMetrics  `json:"memory"`
	Storage SystemInstanceStorageMetrics `json:"storage"`
	Network *common.NetworkUsage         `json:"network,omitempty"`
}

type SystemInstanceCPUMetrics struct {
	UsagePercent float64 `json:"usage_percent"`
	TotalCores   int     `json:"total_cores"`
}

type SystemInstanceMemoryMetrics struct {
	UsagePercent   float64 `json:"usage_percent"`
	UsedBytes      uint64  `json:"used_bytes"`
	AvailableBytes uint64  `json:"available_bytes"`
	TotalBytes     uint64  `json:"total_bytes"`
}

type SystemInstanceStorageMetrics struct {
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	FreeBytes   uint64  `json:"free_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

var instanceLimits atomic.Pointer[model.SystemInstanceLimits]

func StartSystemInstanceReporter() {
	systemInstanceReporterOnce.Do(func() {
		// Keep sampling independent from the database writer. A blocked heartbeat
		// must not prevent the local readiness check from detecting an outage.
		reports := make(chan *instanceSnapshot, 1)
		gopool.Go(func() {
			for snapshot := range reports {
				if err := reportSystemInstance(snapshot); err != nil {
					logger.LogWarn(context.Background(), fmt.Sprintf("system instance report failed: %v", err))
				}
			}
		})
		gopool.Go(func() {
			var policy healthPolicy
			at := time.Now()
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			nextReport := at
			for ; ; at = <-ticker.C {
				snapshot := collectInstanceHealth(&policy, at)
				latestInstance.Store(snapshot)
				if !at.Before(nextReport) {
					select {
					case reports <- snapshot:
					default:
						logger.LogWarn(context.Background(), "system instance heartbeat still pending")
					}
					nextReport = nextReport.Add(systemInstanceReportInterval)
				}
			}
		})
	})
}

func reportSystemInstance(snapshot *instanceSnapshot) error {
	identity := common.GetNodeIdentity()
	hostname, hostnameErr := os.Hostname()
	if strings.TrimSpace(identity.Name) == "" {
		if hostnameErr != nil || strings.TrimSpace(hostname) == "" {
			return fmt.Errorf("system instance node name is empty")
		}
		identity.Name = hostname
		identity.Source = common.NodeNameSourceHostname
		identity.ManuallyConfigured = false
		identity.ShouldConfigureManually = true
	}
	systemStatus := snapshot.resources
	diskInfo := systemStatus.Disk
	info := SystemInstanceInfo{
		SchemaVersion: 1,
		Health:        snapshot.health,
		Node:          identity,
		Role: SystemInstanceRoleInfo{
			IsMaster: common.IsMasterNode,
		},
		Runtime: SystemInstanceRuntimeInfo{
			Version:   common.Version,
			GOOS:      runtime.GOOS,
			GOARCH:    runtime.GOARCH,
			StartedAt: common.StartTime,
		},
		Host: SystemInstanceHostInfo{
			Hostname: hostname,
		},
		Resources: SystemInstanceResources{
			Network: systemStatus.Network,
			CPU: SystemInstanceCPUMetrics{
				UsagePercent: systemStatus.CPUUsage,
				TotalCores:   systemStatus.CPUCores,
			},
			Memory: SystemInstanceMemoryMetrics{
				UsagePercent:   systemStatus.MemoryUsage,
				UsedBytes:      systemStatus.MemoryUsedBytes,
				AvailableBytes: systemStatus.MemoryAvailableBytes,
				TotalBytes:     systemStatus.MemoryTotalBytes,
			},
			Storage: SystemInstanceStorageMetrics{
				TotalBytes:  diskInfo.Total,
				UsedBytes:   diskInfo.Used,
				FreeBytes:   diskInfo.Free,
				UsedPercent: diskInfo.UsedPercent,
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	limits, err := model.UpsertSystemInstance(ctx, identity.Name, info, common.StartTime, snapshot.health.SampledAt)
	if err == nil {
		instanceLimits.Store(&limits)
	}
	return err
}
