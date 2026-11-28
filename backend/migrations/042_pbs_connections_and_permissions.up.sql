-- Migration: 042_pbs_connections_and_permissions (up)
-- Proxmox Backup Server support: PBS connections (API token secret encrypted
-- with the same key as PVE connections) and RBAC for the PBS action engine,
-- split per PBS API area (datastore, tape, access, config, node).
CREATE TABLE IF NOT EXISTS pbs_connections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(120) NOT NULL,
    api_url TEXT NOT NULL,
    fingerprint TEXT NULL,
    token_id TEXT NOT NULL,
    token_secret_encrypted TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_checked_at TIMESTAMPTZ NULL,
    last_error TEXT NULL,
    version VARCHAR(64) NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pbs_connections_name ON pbs_connections(name);

INSERT INTO permissions (name, resource, action, created_at) VALUES
    ('pbs.connections.read', 'pbs', 'connections.read', NOW()),
    ('pbs.connections.write', 'pbs', 'connections.write', NOW()),
    ('pbs.connections.delete', 'pbs', 'connections.delete', NOW()),
    ('pbs.connections.execute', 'pbs', 'connections.execute', NOW()),
    ('pbs.datastore.read', 'pbs', 'datastore.read', NOW()),
    ('pbs.datastore.write', 'pbs', 'datastore.write', NOW()),
    ('pbs.datastore.delete', 'pbs', 'datastore.delete', NOW()),
    ('pbs.datastore.execute', 'pbs', 'datastore.execute', NOW()),
    ('pbs.tape.read', 'pbs', 'tape.read', NOW()),
    ('pbs.tape.write', 'pbs', 'tape.write', NOW()),
    ('pbs.tape.delete', 'pbs', 'tape.delete', NOW()),
    ('pbs.tape.execute', 'pbs', 'tape.execute', NOW()),
    ('pbs.access.read', 'pbs', 'access.read', NOW()),
    ('pbs.access.write', 'pbs', 'access.write', NOW()),
    ('pbs.access.delete', 'pbs', 'access.delete', NOW()),
    ('pbs.access.execute', 'pbs', 'access.execute', NOW()),
    ('pbs.config.read', 'pbs', 'config.read', NOW()),
    ('pbs.config.write', 'pbs', 'config.write', NOW()),
    ('pbs.config.delete', 'pbs', 'config.delete', NOW()),
    ('pbs.config.execute', 'pbs', 'config.execute', NOW()),
    ('pbs.node.read', 'pbs', 'node.read', NOW()),
    ('pbs.node.write', 'pbs', 'node.write', NOW()),
    ('pbs.node.delete', 'pbs', 'node.delete', NOW()),
    ('pbs.node.execute', 'pbs', 'node.execute', NOW())
ON CONFLICT (name) DO NOTHING;

-- admin: everything.
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id FROM permissions
WHERE name LIKE 'pbs.%'
ON CONFLICT DO NOTHING;

-- operator: day-to-day backup operations (GC, verify, prune, sync, tape
-- jobs, datastore/job configuration) and connection tests. Nothing can be
-- deleted; PBS users/ACLs, server-wide config and the node stay read-only
-- (access control is admin-only, as for PVE in 038/041).
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id FROM permissions
WHERE name IN (
    'pbs.connections.read', 'pbs.connections.execute',
    'pbs.datastore.read', 'pbs.datastore.write', 'pbs.datastore.execute',
    'pbs.tape.read', 'pbs.tape.write', 'pbs.tape.execute',
    'pbs.config.read', 'pbs.node.read'
)
ON CONFLICT DO NOTHING;

-- viewer: domain reads only (no PBS access control, as for PVE).
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000003', id FROM permissions
WHERE name IN (
    'pbs.connections.read', 'pbs.datastore.read', 'pbs.tape.read', 'pbs.config.read', 'pbs.node.read'
)
ON CONFLICT DO NOTHING;
