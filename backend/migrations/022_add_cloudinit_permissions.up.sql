INSERT INTO permissions (name, resource, action, created_at)
VALUES
    ('cloudinit.read', 'cloudinit', 'read', NOW()),
    ('cloudinit.write', 'cloudinit', 'write', NOW()),
    ('cloudinit.delete', 'cloudinit', 'delete', NOW()),
    ('cloudinit.execute', 'cloudinit', 'execute', NOW())
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id FROM permissions WHERE resource = 'cloudinit'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id FROM permissions WHERE resource = 'cloudinit'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000003', id FROM permissions WHERE resource = 'cloudinit' AND action = 'read'
ON CONFLICT DO NOTHING;
