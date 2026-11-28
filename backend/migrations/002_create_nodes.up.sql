-- Create nodes table
CREATE TABLE IF NOT EXISTS nodes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    proxmox_connection_id UUID NOT NULL REFERENCES proxmox_connections(id) ON DELETE CASCADE,
    node_name VARCHAR(120) NOT NULL,
    status VARCHAR(50),
    cpu_usage DOUBLE PRECISION,
    memory_total BIGINT,
    memory_used BIGINT,
    disk_total BIGINT,
    disk_used BIGINT,
    uptime_seconds BIGINT,
    pve_version VARCHAR(120),
    last_seen_at TIMESTAMP NOT NULL DEFAULT NOW(),
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),

    CONSTRAINT unique_node_per_connection UNIQUE (proxmox_connection_id, node_name)
);

-- Create index on proxmox_connection_id for faster joins
CREATE INDEX IF NOT EXISTS idx_nodes_proxmox_connection_id ON nodes(proxmox_connection_id);

-- Create index on node_name for faster lookups
CREATE INDEX IF NOT EXISTS idx_nodes_node_name ON nodes(node_name);

-- Create index on status for filtering
CREATE INDEX IF NOT EXISTS idx_nodes_status ON nodes(status);
