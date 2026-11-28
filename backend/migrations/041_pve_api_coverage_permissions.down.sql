-- Migration: 041_pve_api_coverage_permissions (down)
DELETE FROM permissions WHERE name IN (
    'pve.access.write', 'pve.access.delete', 'pools.write', 'pools.delete',
    'cluster.write', 'cluster.delete', 'cluster.execute',
    'nodes.disks.write', 'nodes.disks.delete', 'nodes.apt.write'
);
