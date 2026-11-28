-- Rollback: Remove granular node permissions

DELETE FROM role_permissions WHERE permission_id IN (
    SELECT id FROM permissions WHERE name LIKE 'nodes.%'
);

DELETE FROM permissions WHERE name LIKE 'nodes.%';
