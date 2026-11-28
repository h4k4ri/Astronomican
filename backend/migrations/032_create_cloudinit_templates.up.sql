CREATE TABLE IF NOT EXISTS cloudinit_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(120) NOT NULL,
    connection_id UUID NOT NULL REFERENCES proxmox_connections(id),
    node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    node_name VARCHAR(100) NOT NULL,

    vmid INTEGER NOT NULL,
    source_url TEXT NOT NULL,
    download_path TEXT NOT NULL,
    target_storage_id VARCHAR(100) NOT NULL,

    bridge VARCHAR(100) NOT NULL DEFAULT 'vmbr0',
    cpu_cores INTEGER NOT NULL DEFAULT 2,
    memory_mb INTEGER NOT NULL DEFAULT 2048,

    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    proxmox_task_upid TEXT,
    error_message TEXT,

    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_cloudinit_templates_node_vmid_unique ON cloudinit_templates(node_name, vmid);
CREATE INDEX IF NOT EXISTS idx_cloudinit_templates_connection_id ON cloudinit_templates(connection_id);
CREATE INDEX IF NOT EXISTS idx_cloudinit_templates_node_id ON cloudinit_templates(node_id);
CREATE INDEX IF NOT EXISTS idx_cloudinit_templates_status ON cloudinit_templates(status);
