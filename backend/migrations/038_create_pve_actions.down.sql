DELETE FROM role_permissions WHERE permission_id IN (
    SELECT id FROM permissions WHERE resource IN ('vms', 'containers', 'storage', 'backup', 'firewall', 'ha', 'sdn', 'ceph', 'replication', 'acme', 'pve', 'audit')
       OR name = 'mcp.write'
);
DELETE FROM permissions
WHERE resource IN ('vms', 'containers', 'storage', 'backup', 'firewall', 'ha', 'sdn', 'ceph', 'replication', 'acme', 'pve', 'audit')
   OR name = 'mcp.write';
DROP TABLE IF EXISTS api_audit_log;
