package common

import (
	"testing"
	"time"

	"github.com/shirou/gopsutil/net"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemInstanceNetworkUsage(t *testing.T) {
	previous := []net.IOCountersStat{
		{Name: "ens17", BytesSent: 100, BytesRecv: 200},
		{Name: "lo"}, {Name: "wg0"}, {Name: "veth123"}, {Name: "docker0"},
	}
	current := []net.IOCountersStat{
		{Name: "lo", BytesSent: 5000000}, {Name: "wg0", BytesRecv: 8000000},
		{Name: "ens17", BytesSent: 2500100, BytesRecv: 5000200},
		{Name: "veth123", BytesRecv: 5000000}, {Name: "docker0", BytesSent: 5000000},
	}
	interval := 2500 * time.Millisecond
	usage := networkUsage(previous, current, interval)
	require.NotNil(t, usage)
	assert.Equal(t, 8.0, usage.UploadMbps)
	assert.Equal(t, 16.0, usage.DownloadMbps)
	assert.Equal(t, &NetworkUsage{}, networkUsage(current, current, interval))
	assert.Nil(t, networkUsage(nil, current, interval))
	assert.Nil(t, networkUsage(current, previous, interval))
	assert.Nil(t, networkUsage(previous, current[:2], interval))
}
