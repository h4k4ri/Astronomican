DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE name = 'mcp.read');
DELETE FROM permissions WHERE name = 'mcp.read';
DROP TABLE IF EXISTS mcp_audit_log;
DROP TABLE IF EXISTS mcp_tokens;
ALTER TABLE proxmox_connections DROP COLUMN IF EXISTS mcp_token_secret_encrypted;
ALTER TABLE proxmox_connections DROP COLUMN IF EXISTS mcp_token_id;
ALTER TABLE proxmox_connections DROP COLUMN IF EXISTS mcp_enabled;
