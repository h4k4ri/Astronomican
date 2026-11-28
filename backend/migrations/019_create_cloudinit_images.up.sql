CREATE TABLE IF NOT EXISTS cloudinit_images (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(120) NOT NULL,
    os_type VARCHAR(50) NOT NULL,
    os_version VARCHAR(50),

    connection_id UUID NOT NULL REFERENCES proxmox_connections(id),
    node_name VARCHAR(100) NOT NULL,

    source_storage_id VARCHAR(100) NOT NULL,
    source_volume_id VARCHAR(255) NOT NULL,

    default_username VARCHAR(50) DEFAULT 'ubuntu',
    checksum_sha256 VARCHAR(128),

    status VARCHAR(20) NOT NULL DEFAULT 'active',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_cloudinit_images_connection_id ON cloudinit_images(connection_id);
CREATE INDEX IF NOT EXISTS idx_cloudinit_images_node_name ON cloudinit_images(node_name);
