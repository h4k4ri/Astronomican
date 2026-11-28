-- Create sync_executions table
CREATE TABLE IF NOT EXISTS sync_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    connection_id UUID NOT NULL REFERENCES proxmox_connections(id) ON DELETE CASCADE,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    started_at TIMESTAMP NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMP NULL,
    nodes_synced INTEGER NOT NULL DEFAULT 0,
    error_message TEXT NULL,
    CONSTRAINT chk_status CHECK (status IN ('pending', 'running', 'success', 'failed'))
);

-- Create index on connection_id for filtering by connection
CREATE INDEX IF NOT EXISTS idx_sync_executions_connection_id ON sync_executions(connection_id);

-- Create index on started_at for ordering
CREATE INDEX IF NOT EXISTS idx_sync_executions_started_at ON sync_executions(started_at DESC);

-- Create index on status for filtering by status
CREATE INDEX IF NOT EXISTS idx_sync_executions_status ON sync_executions(status);