package nodes

import (
	"testing"

	"github.com/h4k4ri/astronomican/backend/internal/modules/proxmox"
	"github.com/stretchr/testify/assert"
)

func TestBuildSyncedNode_UsesFallbackWhenDetailMissing(t *testing.T) {
	pn := proxmox.NodeStatus{
		NodeName: "pve02",
		Status:   "offline",
		Uptime:   1234,
	}

	node := buildSyncedNode("conn-1", pn, nil)

	assert.Equal(t, "conn-1", node.ProxmoxConnectionID)
	assert.Equal(t, "pve02", node.NodeName)
	assert.Equal(t, "offline", node.Status)
	assert.Equal(t, int64(1234), node.UptimeSeconds)
	assert.NotZero(t, node.LastSeenAt)
	assert.Equal(t, float64(0), node.CPUUsage)
	assert.Equal(t, int64(0), node.MemoryTotal)
}

func TestBuildSyncedNode_UsesDetailedStatusWhenAvailable(t *testing.T) {
	pn := proxmox.NodeStatus{
		NodeName: "pve01",
		Status:   "offline",
		Uptime:   10,
	}
	detailed := &proxmox.NodeStatus{
		Status:      "online",
		CPU:         42,
		MemoryTotal: 64,
		MemoryUsed:  32,
		DiskTotal:   100,
		DiskUsed:    70,
		Uptime:      20,
		PVEVersion:  "pve-manager/8.2",
	}

	node := buildSyncedNode("conn-1", pn, detailed)

	assert.Equal(t, "online", node.Status)
	assert.Equal(t, float64(42), node.CPUUsage)
	assert.Equal(t, int64(64), node.MemoryTotal)
	assert.Equal(t, int64(32), node.MemoryUsed)
	assert.Equal(t, int64(100), node.DiskTotal)
	assert.Equal(t, int64(70), node.DiskUsed)
	assert.Equal(t, int64(20), node.UptimeSeconds)
	assert.Equal(t, "pve-manager/8.2", node.PVEVersion)
}
