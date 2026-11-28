package nodes

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNode_Fields(t *testing.T) {
	now := time.Now()
	node := Node{
		ID:                  "test-id",
		ProxmoxConnectionID: "conn-123",
		NodeName:            "pve01",
		Status:              "online",
		CPUUsage:            0.45,
		MemoryTotal:         67108864000,
		MemoryUsed:          30000000000,
		DiskTotal:           500107862016,
		DiskUsed:            200107862016,
		UptimeSeconds:       86400,
		PVEVersion:          "pve-manager/8.x",
		LastSeenAt:          now,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	assert.Equal(t, "test-id", node.ID)
	assert.Equal(t, "conn-123", node.ProxmoxConnectionID)
	assert.Equal(t, "pve01", node.NodeName)
	assert.Equal(t, "online", node.Status)
	assert.Equal(t, 0.45, node.CPUUsage)
	assert.Equal(t, int64(67108864000), node.MemoryTotal)
	assert.Equal(t, int64(30000000000), node.MemoryUsed)
	assert.Equal(t, int64(500107862016), node.DiskTotal)
	assert.Equal(t, int64(200107862016), node.DiskUsed)
	assert.Equal(t, int64(86400), node.UptimeSeconds)
	assert.Equal(t, "pve-manager/8.x", node.PVEVersion)
}

func TestNode_StatusValues(t *testing.T) {
	tests := []struct {
		status   string
		expected string
	}{
		{"online", "online"},
		{"offline", "offline"},
		{"unknown", "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			node := Node{Status: tt.status}
			assert.Equal(t, tt.expected, node.Status)
		})
	}
}

func TestNode_MemoryFormatting(t *testing.T) {
	node := Node{
		MemoryTotal: 67108864000,
		MemoryUsed:  21474836480,
	}

	gbTotal := node.MemoryTotal / (1024 * 1024 * 1024)
	gbUsed := node.MemoryUsed / (1024 * 1024 * 1024)

	assert.Equal(t, int64(62), gbTotal)
	assert.Equal(t, int64(20), gbUsed)
}

func TestNode_UptimeFormatting(t *testing.T) {
	node := Node{UptimeSeconds: 86400}

	days := node.UptimeSeconds / 86400
	hours := (node.UptimeSeconds % 86400) / 3600

	assert.Equal(t, int64(1), days)
	assert.Equal(t, int64(0), hours)
}

func TestNode_CPUUsage(t *testing.T) {
	tests := []struct {
		name     string
		usage    float64
		expected float64
	}{
		{"zero", 0.0, 0.0},
		{"half", 0.5, 0.5},
		{"full", 1.0, 1.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := Node{CPUUsage: tt.usage}
			assert.Equal(t, tt.expected, node.CPUUsage)
		})
	}
}
