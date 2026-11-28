-- Add auth.sessions permissions
INSERT INTO permissions (name, resource, action, created_at) VALUES
    ('auth.sessions.read', 'auth', 'sessions.read', NOW()),
    ('auth.sessions.write', 'auth', 'sessions.write', NOW())
ON CONFLICT (name) DO NOTHING;

-- Assign read to admin and operator
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id
FROM permissions
WHERE name IN ('auth.sessions.read', 'auth.sessions.write')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id
FROM permissions
WHERE name = 'auth.sessions.read'
ON CONFLICT DO NOTHING;
