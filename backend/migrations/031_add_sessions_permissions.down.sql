DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE name LIKE 'auth.sessions.%');

DELETE FROM permissions WHERE name LIKE 'auth.sessions.%';
