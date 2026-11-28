-- The viewer role is read-only by definition. Migration 012 granted it every
-- nodes.* permission not ending in ".write", which included nodes.delete and
-- nodes.execute (node shell / VM console). Strip anything that is not a read.
-- Runs after 011/012 on every boot, so the invariant always holds.
DELETE FROM role_permissions
WHERE role_id = '00000000-0000-0000-0000-000000000003'
  AND permission_id IN (
      SELECT id FROM permissions WHERE name !~ '\.read$'
  );
