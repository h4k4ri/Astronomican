INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id FROM permissions
WHERE name IN ('nodes.execute', 'nodes.services.write', 'nodes.dns.write',
               'nodes.time.write', 'nodes.network.write')
ON CONFLICT DO NOTHING;
