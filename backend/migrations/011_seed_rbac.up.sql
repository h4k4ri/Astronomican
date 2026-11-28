-- Seed Roles (use ON CONFLICT DO NOTHING since 006 already creates them)
INSERT INTO roles (id, name, description, is_system, created_at, updated_at) VALUES
    ('00000000-0000-0000-0000-000000000001', 'admin', 'Administrator with full access', TRUE, NOW(), NOW()),
    ('00000000-0000-0000-0000-000000000002', 'operator', 'Operator with read/write access to connections and nodes', FALSE, NOW(), NOW()),
    ('00000000-0000-0000-0000-000000000003', 'viewer', 'Read-only access', FALSE, NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

-- Seed Permissions (use ON CONFLICT DO NOTHING since 007 already creates them)
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('10000000-0000-0000-0000-000000000001', 'connections.read', 'connections', 'read', NOW()),
    ('10000000-0000-0000-0000-000000000002', 'connections.write', 'connections', 'write', NOW()),
    ('10000000-0000-0000-0000-000000000003', 'connections.delete', 'connections', 'delete', NOW()),
    ('10000000-0000-0000-0000-000000000004', 'connections.execute', 'connections', 'execute', NOW()),
    ('20000000-0000-0000-0000-000000000001', 'nodes.read', 'nodes', 'read', NOW()),
    ('20000000-0000-0000-0000-000000000002', 'nodes.write', 'nodes', 'write', NOW()),
    ('20000000-0000-0000-0000-000000000003', 'nodes.delete', 'nodes', 'delete', NOW()),
    ('30000000-0000-0000-0000-000000000001', 'executions.read', 'executions', 'read', NOW()),
    ('40000000-0000-0000-0000-000000000001', 'dashboard.read', 'dashboard', 'read', NOW()),
    ('50000000-0000-0000-0000-000000000001', 'users.read', 'users', 'read', NOW()),
    ('50000000-0000-0000-0000-000000000002', 'users.write', 'users', 'write', NOW()),
    ('50000000-0000-0000-0000-000000000003', 'users.delete', 'users', 'delete', NOW()),
    ('60000000-0000-0000-0000-000000000001', 'roles.read', 'roles', 'read', NOW()),
    ('60000000-0000-0000-0000-000000000002', 'roles.write', 'roles', 'write', NOW()),
    ('60000000-0000-0000-0000-000000000003', 'roles.delete', 'roles', 'delete', NOW()),
    ('70000000-0000-0000-0000-000000000001', 'permissions.read', 'permissions', 'read', NOW()),
    ('80000000-0000-0000-0000-000000000001', 'integrations.read', 'integrations', 'read', NOW())
ON CONFLICT (id) DO NOTHING;

-- Assign all permissions to admin role (clear first in case re-running)
DELETE FROM role_permissions WHERE role_id = '00000000-0000-0000-0000-000000000001';
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id FROM permissions
ON CONFLICT DO NOTHING;

-- Assign connections, nodes, executions, dashboard permissions to operator role
DELETE FROM role_permissions WHERE role_id = '00000000-0000-0000-0000-000000000002';
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id FROM permissions
WHERE resource IN ('connections', 'nodes', 'executions', 'dashboard')
ON CONFLICT DO NOTHING;

-- Assign read-only permissions to viewer role
DELETE FROM role_permissions WHERE role_id = '00000000-0000-0000-0000-000000000003';
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000003', id FROM permissions
WHERE action = 'read'
ON CONFLICT DO NOTHING;