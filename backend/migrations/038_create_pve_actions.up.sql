-- Audit trail of every state-changing API call: Proxmox actions (kind=action,
-- with the resolved PVE path and redacted params) and any other mutating
-- request (kind=http, route pattern + status, never the body).
CREATE TABLE IF NOT EXISTS api_audit_log (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    kind VARCHAR(16) NOT NULL,
    action VARCHAR(200) NOT NULL,
    connection_id UUID NULL,
    target TEXT NULL,
    params JSONB NULL,
    success BOOLEAN NOT NULL,
    status INTEGER NULL,
    error TEXT NULL,
    upid TEXT NULL,
    duration_ms INTEGER NOT NULL,
    client_ip VARCHAR(64) NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_api_audit_log_created_at ON api_audit_log(created_at);
CREATE INDEX IF NOT EXISTS idx_api_audit_log_user_id ON api_audit_log(user_id);
CREATE INDEX IF NOT EXISTS idx_api_audit_log_action ON api_audit_log(action);

INSERT INTO permissions (name, resource, action, created_at) VALUES
    ('vms.read', 'vms', 'read', NOW()),
    ('vms.write', 'vms', 'write', NOW()),
    ('vms.delete', 'vms', 'delete', NOW()),
    ('vms.execute', 'vms', 'execute', NOW()),
    ('vms.agent.exec', 'vms', 'agent.exec', NOW()),
    ('containers.read', 'containers', 'read', NOW()),
    ('containers.write', 'containers', 'write', NOW()),
    ('containers.delete', 'containers', 'delete', NOW()),
    ('containers.execute', 'containers', 'execute', NOW()),
    ('storage.read', 'storage', 'read', NOW()),
    ('storage.write', 'storage', 'write', NOW()),
    ('storage.delete', 'storage', 'delete', NOW()),
    ('backup.read', 'backup', 'read', NOW()),
    ('backup.write', 'backup', 'write', NOW()),
    ('backup.delete', 'backup', 'delete', NOW()),
    ('backup.execute', 'backup', 'execute', NOW()),
    ('firewall.read', 'firewall', 'read', NOW()),
    ('firewall.write', 'firewall', 'write', NOW()),
    ('firewall.delete', 'firewall', 'delete', NOW()),
    ('ha.read', 'ha', 'read', NOW()),
    ('ha.write', 'ha', 'write', NOW()),
    ('ha.delete', 'ha', 'delete', NOW()),
    ('ha.execute', 'ha', 'execute', NOW()),
    ('sdn.read', 'sdn', 'read', NOW()),
    ('sdn.write', 'sdn', 'write', NOW()),
    ('sdn.delete', 'sdn', 'delete', NOW()),
    ('sdn.execute', 'sdn', 'execute', NOW()),
    ('ceph.read', 'ceph', 'read', NOW()),
    ('ceph.write', 'ceph', 'write', NOW()),
    ('ceph.delete', 'ceph', 'delete', NOW()),
    ('ceph.execute', 'ceph', 'execute', NOW()),
    ('replication.read', 'replication', 'read', NOW()),
    ('replication.write', 'replication', 'write', NOW()),
    ('replication.delete', 'replication', 'delete', NOW()),
    ('replication.execute', 'replication', 'execute', NOW()),
    ('acme.read', 'acme', 'read', NOW()),
    ('acme.write', 'acme', 'write', NOW()),
    ('acme.delete', 'acme', 'delete', NOW()),
    ('acme.execute', 'acme', 'execute', NOW()),
    ('pve.access.read', 'pve', 'access.read', NOW()),
    ('audit.read', 'audit', 'read', NOW()),
    ('mcp.write', 'mcp', 'write', NOW())
ON CONFLICT (name) DO NOTHING;

-- admin: everything defined so far.
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id FROM permissions
ON CONFLICT DO NOTHING;

-- operator: day-to-day guest/backup/replication operations, storage
-- provisioning; infrastructure-wide config (firewall, SDN, Ceph, ACME) is
-- read-only and nothing can be deleted.
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id FROM permissions
WHERE name IN (
    'vms.read', 'vms.write', 'vms.execute',
    'containers.read', 'containers.write', 'containers.execute',
    'storage.read', 'storage.write',
    'backup.read', 'backup.write', 'backup.execute',
    'replication.read', 'replication.write', 'replication.execute',
    'ha.read', 'ha.execute',
    'firewall.read', 'sdn.read', 'ceph.read', 'acme.read'
)
ON CONFLICT DO NOTHING;

-- viewer: domain reads only.
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000003', id FROM permissions
WHERE name IN (
    'vms.read', 'containers.read', 'storage.read', 'backup.read', 'firewall.read',
    'ha.read', 'sdn.read', 'ceph.read', 'replication.read', 'acme.read'
)
ON CONFLICT DO NOTHING;
