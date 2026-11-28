-- Migration 012 deliberately keeps these node permissions away from the
-- operator role, but the old runner re-executed 011 on every boot, and 011
-- grants operator every nodes.* permission, silently undoing 012 from the
-- second boot on. Now that each migration runs exactly once, apply 012's
-- intent so fresh installs and upgraded installs end up identical.
-- Admins can grant these back to operator; the change will persist.
DELETE FROM role_permissions
WHERE role_id = '00000000-0000-0000-0000-000000000002'
  AND permission_id IN (
      SELECT id FROM permissions
      WHERE name IN ('nodes.execute', 'nodes.services.write', 'nodes.dns.write',
                     'nodes.time.write', 'nodes.network.write')
  );
