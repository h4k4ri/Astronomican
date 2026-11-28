package nodes

import "time"

type Node struct {
	ID                  string    `json:"id"`
	ProxmoxConnectionID string    `json:"proxmox_connection_id"`
	NodeName            string    `json:"node_name"`
	Status              string    `json:"status"`
	CPUUsage            float64   `json:"cpu_usage"`
	MemoryTotal         int64     `json:"memory_total"`
	MemoryUsed          int64     `json:"memory_used"`
	DiskTotal           int64     `json:"disk_total"`
	DiskUsed            int64     `json:"disk_used"`
	UptimeSeconds       int64     `json:"uptime_seconds"`
	PVEVersion          string    `json:"pve_version"`
	LastSeenAt          time.Time `json:"last_seen_at"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	// Live-only fields filled by the metrics poll (not stored).
	LoadAvg   []string `json:"loadavg,omitempty"`
	IOWait    float64  `json:"iowait,omitempty"`
	SwapTotal int64    `json:"swap_total,omitempty"`
	SwapUsed  int64    `json:"swap_used,omitempty"`
	// MetricsStale is set by the metrics poll when Proxmox could not be read
	// and the values are the last ones stored (see LastSeenAt), not live.
	MetricsStale bool `json:"metrics_stale,omitempty"`
}

type SSHAccess struct {
	NodeID              string     `json:"node_id"`
	Host                string     `json:"host,omitempty"`
	Port                int        `json:"port"`
	Username            string     `json:"username,omitempty"`
	AuthType            string     `json:"auth_type,omitempty"`
	HasPassword         bool       `json:"has_password"`
	HasPrivateKey       bool       `json:"has_private_key"`
	HasPassphrase       bool       `json:"has_passphrase"`
	PasswordEncrypted   string     `json:"-"`
	PrivateKeyEncrypted string     `json:"-"`
	PassphraseEncrypted string     `json:"-"`
	HostKey             string     `json:"-"`
	HostKeyFingerprint  string     `json:"host_key_fingerprint,omitempty"`
	HostKeyPinnedAt     *time.Time `json:"host_key_pinned_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type UpdateSSHAccessRequest struct {
	Host       string `json:"host" validate:"required"`
	Port       int    `json:"port"`
	Username   string `json:"username" validate:"required"`
	AuthType   string `json:"auth_type" validate:"required"`
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"private_key,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

type VMConsoleSession struct {
	WebSocketPath string `json:"websocket_path"`
	// Ticket is a one-time credential sent in the Sec-WebSocket-Protocol header.
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expires_at"`
	Username  string    `json:"username,omitempty"`
	Password  string    `json:"password,omitempty"`
}

type NodeShellSession struct {
	WebSocketPath string `json:"websocket_path"`
	// Ticket is a one-time credential sent in the Sec-WebSocket-Protocol header.
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expires_at"`
}
