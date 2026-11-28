-- Read-only MCP server.
--
-- A connection is exposed to MCP only when mcp_enabled is true AND it has its
-- own dedicated API token (mcp_token_id / mcp_token_secret_encrypted), which
-- must be a PVEAuditor-only token. The MCP never uses the main token_id, which
-- the API uses for writes.
ALTER TABLE proxmox_connections ADD COLUMN IF NOT EXISTS mcp_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE proxmox_connections ADD COLUMN IF NOT EXISTS mcp_token_id TEXT NULL;
ALTER TABLE proxmox_connections ADD COLUMN IF NOT EXISTS mcp_token_secret_encrypted TEXT NULL;

-- Bearer tokens for MCP clients. Only the SHA-256 of the token is stored.
CREATE TABLE IF NOT EXISTS mcp_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(120) NOT NULL,
    token_hash CHAR(64) NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL,
    last_used_at TIMESTAMPTZ NULL
);
CREATE INDEX IF NOT EXISTS idx_mcp_tokens_user_id ON mcp_tokens(user_id);

-- One row per tool call, successful or not.
CREATE TABLE IF NOT EXISTS mcp_audit_log (
    id BIGSERIAL PRIMARY KEY,
    token_id UUID NULL REFERENCES mcp_tokens(id) ON DELETE SET NULL,
    user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    tool VARCHAR(80) NOT NULL,
    connection_id UUID NULL,
    arguments JSONB NULL,
    success BOOLEAN NOT NULL,
    error TEXT NULL,
    duration_ms INTEGER NOT NULL,
    client_ip VARCHAR(64) NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_mcp_audit_log_created_at ON mcp_audit_log(created_at);
CREATE INDEX IF NOT EXISTS idx_mcp_audit_log_user_id ON mcp_audit_log(user_id);

INSERT INTO permissions (name, resource, action, created_at) VALUES
    ('mcp.read', 'mcp', 'read', NOW())
ON CONFLICT (name) DO NOTHING;

-- 011 re-grants every action='read' permission to viewer and everything to
-- admin on each boot, but runs before this file, so grant explicitly too.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r, permissions p
WHERE p.name = 'mcp.read'
  AND r.id IN ('00000000-0000-0000-0000-000000000001',
               '00000000-0000-0000-0000-000000000002',
               '00000000-0000-0000-0000-000000000003')
ON CONFLICT DO NOTHING;
