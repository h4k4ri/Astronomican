DELETE FROM role_permissions
WHERE permission_id IN (
    SELECT id FROM permissions
    WHERE name IN ('robots.write', 'robots.execute', 'integrations.write', 'integrations.delete', 'integrations.execute')
);

DELETE FROM permissions
WHERE name IN ('robots.write', 'robots.execute', 'integrations.write', 'integrations.delete', 'integrations.execute');
