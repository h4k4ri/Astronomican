-- Migration: 042_pbs_connections_and_permissions (down)
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE name LIKE 'pbs.%');
DELETE FROM permissions WHERE name LIKE 'pbs.%';
DROP TABLE IF EXISTS pbs_connections;
