CREATE TABLE IF NOT EXISTS cloudinit_deployments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    image_id UUID NOT NULL REFERENCES cloudinit_images(id),

    name VARCHAR(120) NOT NULL,
    vmid INTEGER NOT NULL,

    connection_id UUID NOT NULL REFERENCES proxmox_connections(id),
    node_name VARCHAR(100) NOT NULL,

    target_storage_id VARCHAR(100) NOT NULL,

    cpu_cores INTEGER NOT NULL DEFAULT 2,
    memory_mb INTEGER NOT NULL DEFAULT 2048,
    disk_gb INTEGER NOT NULL DEFAULT 20,

    username VARCHAR(50) NOT NULL,
    ssh_keys TEXT[],
    password_secret_id UUID,

    ip_config VARCHAR(255) NOT NULL DEFAULT 'ip=dhcp',

    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    proxmox_task_upid TEXT,
    error_message TEXT,

    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_cloudinit_deployments_node_vmid_unique ON cloudinit_deployments(node_name, vmid);
CREATE INDEX IF NOT EXISTS idx_cloudinit_deployments_image_id ON cloudinit_deployments(image_id);
CREATE INDEX IF NOT EXISTS idx_cloudinit_deployments_connection_id ON cloudinit_deployments(connection_id);
