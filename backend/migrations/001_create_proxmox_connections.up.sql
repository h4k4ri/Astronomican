-- Create proxmox_connections table
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS proxmox_connections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(120) NOT NULL,
    api_url TEXT NOT NULL,
    fingerprint TEXT,
    token_id TEXT NOT NULL,
    token_secret_encrypted TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_checked_at TIMESTAMP NULL,
    last_error TEXT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Create index on name for faster lookups
CREATE INDEX IF NOT EXISTS idx_proxmox_connections_name ON proxmox_connections(name);

-- Create index on is_active for filtering active connections
CREATE INDEX IF NOT EXISTS idx_proxmox_connections_is_active ON proxmox_connections(is_active);
