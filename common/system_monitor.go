package common

import (
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/shirou/gopsutil/cpu"
	"github.com/shirou/gopsutil/mem"
	"github.com/shirou/gopsutil/net"
)

// DiskSpaceInfo 磁盘空间信息
type DiskSpaceInfo struct {
	// 总空间（字节）
	Total uint64 `json:"total"`
	// 可用空间（字节）
	Free uint64 `json:"free"`
	// 已用空间（字节）
	Used uint64 `json:"used"`
	// 使用百分比
	UsedPercent float64 `json:"used_percent"`
}

// SystemStatus 系统状态信息
type SystemStatus struct {
	CPUUsage             float64
	CPUCores             int
	MemoryUsage          float64
	MemoryUsedBytes      uint64
	MemoryAvailableBytes uint64
	MemoryTotalBytes     uint64
	DiskUsage            float64
	Disk                 DiskSpaceInfo
	Network              *NetworkUsage
	sampledAt            time.Time
	counters             []net.IOCountersStat
}

type NetworkUsage struct {
	UploadMbps   float64 `json:"upload_mbps"`
	DownloadMbps float64 `json:"download_mbps"`
}

var latestSystemStatus atomic.Value

func init() {
	latestSystemStatus.Store(SystemStatus{})
}

// RefreshSystemStatus is called by the instance sampler. All other consumers
// use the same cached window, including when relay load shedding is disabled.
func RefreshSystemStatus() SystemStatus {
	previous := GetSystemStatus()
	var status SystemStatus

	// CPU
	// 注意：cpu.Percent(0, false) 返回自上次调用以来的 CPU 使用率
	// 如果是第一次调用，可能会返回错误或不准确的值，但在循环中会逐渐正常
	percents, err := cpu.Percent(0, false)
	if err == nil && len(percents) > 0 {
		status.CPUUsage = percents[0]
		status.CPUCores = runtime.NumCPU()
	}

	// Memory
	memInfo, err := mem.VirtualMemory()
	if err == nil && memInfo.Total > 0 && memInfo.Available <= memInfo.Total {
		status.MemoryUsedBytes = memInfo.Total - memInfo.Available
		status.MemoryUsage = float64(status.MemoryUsedBytes) * 100 / float64(memInfo.Total)
		status.MemoryAvailableBytes = memInfo.Available
		status.MemoryTotalBytes = memInfo.Total
	}

	status.Disk = GetDiskSpaceInfo()
	status.DiskUsage = status.Disk.UsedPercent
	// A bridged container sees internal traffic on eth0. Mount just the
	// host's /proc/1/net/dev read-only here to sample its uplink instead.
	const hostNetDev = "/run/new-api-host-net-dev"
	var counters []net.IOCountersStat
	if _, statErr := os.Stat(hostNetDev); os.IsNotExist(statErr) {
		counters, err = net.IOCounters(true)
	} else {
		counters, err = net.IOCountersByFile(true, hostNetDev)
	}
	status.sampledAt = time.Now()
	if err == nil {
		status.counters = counters
		status.Network = networkUsage(previous.counters, counters, status.sampledAt.Sub(previous.sampledAt))
	}

	latestSystemStatus.Store(status)
	return status
}

// GetSystemStatus 获取当前系统状态
func GetSystemStatus() SystemStatus {
	return latestSystemStatus.Load().(SystemStatus)
}

func networkUsage(previous, current []net.IOCountersStat, elapsed time.Duration) *NetworkUsage {
	if len(previous) == 0 || elapsed <= 0 {
		return nil
	}
	before := make(map[string]net.IOCountersStat, len(previous))
	for _, nic := range previous {
		before[nic.Name] = nic
	}
	var sent, received uint64
	found := false
	for _, nic := range current {
		// Count Ethernet and Wi-Fi interfaces once, excluding loopback,
		// host-side container bridges, veth pairs and tunnel devices.
		if !strings.HasPrefix(nic.Name, "en") && !strings.HasPrefix(nic.Name, "eth") &&
			!strings.HasPrefix(nic.Name, "wl") && !strings.HasPrefix(nic.Name, "Ethernet") && nic.Name != "Wi-Fi" {
			continue
		}
		old, ok := before[nic.Name]
		if !ok || nic.BytesSent < old.BytesSent || nic.BytesRecv < old.BytesRecv {
			return nil
		}
		sent += nic.BytesSent - old.BytesSent
		received += nic.BytesRecv - old.BytesRecv
		found = true
	}
	if !found {
		return nil
	}
	return &NetworkUsage{
		UploadMbps:   float64(sent) * 8 / elapsed.Seconds() / 1e6,
		DownloadMbps: float64(received) * 8 / elapsed.Seconds() / 1e6,
	}
}
