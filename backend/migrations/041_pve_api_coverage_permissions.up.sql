-- Migration: 041_pve_api_coverage_permissions (up)
-- Permissions for the Proxmox API areas added to the action engine: PVE
-- access control, resource pools, datacenter settings, node disks and APT
-- repositories.
INSERT INTO permissions (name, resource, action, created_at) VALUES
    ('pve.access.write', 'pve', 'access.write', NOW()),
    ('pve.access.delete', 'pve', 'access.delete', NOW()),
    ('pools.write', 'pools', 'write', NOW()),
    ('pools.delete', 'pools', 'delete', NOW()),
    ('cluster.write', 'cluster', 'write', NOW()),
    ('cluster.delete', 'cluster', 'delete', NOW()),
    ('cluster.execute', 'cluster', 'execute', NOW()),
    ('nodes.disks.write', 'nodes', 'disks.write', NOW()),
    ('nodes.disks.delete', 'nodes', 'disks.delete', NOW()),
    ('nodes.apt.write', 'nodes', 'apt.write', NOW())
ON CONFLICT (name) DO NOTHING;

-- admin only: these change who can access the cluster, datacenter-wide
-- settings or wipe disks. Operators keep their day-to-day guest operations.
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id FROM permissions
WHERE name IN (
    'pve.access.write', 'pve.access.delete', 'pools.write', 'pools.delete',
    'cluster.write', 'cluster.delete', 'cluster.execute',
    'nodes.disks.write', 'nodes.disks.delete', 'nodes.apt.write'
)
ON CONFLICT DO NOTHING;
