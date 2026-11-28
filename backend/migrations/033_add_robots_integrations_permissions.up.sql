-- Permissions required now that RBAC is enforced on the API.
-- Robots (schedule/execute) and integrations (write/delete/test) had no
-- permission of their own; reads keep using executions.read / integrations.read.
INSERT INTO permissions (name, resource, action, created_at) VALUES
    ('robots.write', 'robots', 'write', NOW()),
    ('robots.execute', 'robots', 'execute', NOW()),
    ('integrations.write', 'integrations', 'write', NOW()),
    ('integrations.delete', 'integrations', 'delete', NOW()),
    ('integrations.execute', 'integrations', 'execute', NOW())
ON CONFLICT (name) DO NOTHING;

-- admin: everything
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id
FROM permissions
WHERE name IN ('robots.write', 'robots.execute', 'integrations.write', 'integrations.delete', 'integrations.execute')
ON CONFLICT DO NOTHING;

-- operator: robots (operational), not integrations (admin config)
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id
FROM permissions
WHERE name IN ('robots.write', 'robots.execute')
ON CONFLICT DO NOTHING;
