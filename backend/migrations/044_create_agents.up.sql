-- Migration: 044_create_agents (up)
-- Astronomican node agent: internal CA, enrolled agents, one-time enrollment
-- tokens and the jobs dispatched to agents.

-- Single-row internal CA. The private key is encrypted with ENCRYPTION_KEY.
CREATE TABLE IF NOT EXISTS agent_ca (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    cert_pem TEXT NOT NULL,
    key_encrypted TEXT NOT NULL,
    fingerprint VARCHAR(80) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS agents (
    id UUID PRIMARY KEY,
    node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    hostname VARCHAR(255) NOT NULL DEFAULT '',
    version VARCHAR(64) NOT NULL DEFAULT '',
    -- Current client certificate; the previous one stays valid until the
    -- agent reconnects with the renewed one (or it expires).
    cert_serial VARCHAR(64) NOT NULL,
    cert_not_after TIMESTAMP NOT NULL,
    prev_cert_serial VARCHAR(64),
    prev_cert_not_after TIMESTAMP,
    status VARCHAR(20) NOT NULL DEFAULT 'offline',
    last_seen_at TIMESTAMP,
    last_ip VARCHAR(64),
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    revoked_at TIMESTAMP,
    revoked_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- At most one active (non-revoked) agent per node.
CREATE UNIQUE INDEX IF NOT EXISTS idx_agents_one_active_per_node ON agents(node_id) WHERE NOT revoked;
CREATE INDEX IF NOT EXISTS idx_agents_cert_serial ON agents(cert_serial);

-- Only the SHA-256 of the token is stored.
CREATE TABLE IF NOT EXISTS agent_enrollment_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash CHAR(64) NOT NULL UNIQUE,
    token_prefix VARCHAR(16) NOT NULL,
    node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    expires_at TIMESTAMP NOT NULL,
    used_at TIMESTAMP,
    agent_id UUID REFERENCES agents(id) ON DELETE SET NULL,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS agent_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    type VARCHAR(40) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    stage VARCHAR(40),
    progress INTEGER NOT NULL DEFAULT 0,
    message TEXT,
    error_message TEXT,
    upid TEXT,
    -- The cloud-init job this agent job runs for, when there is one.
    cloudinit_job_id UUID REFERENCES jobs(id) ON DELETE SET NULL,
    -- Job parameters with secrets removed.
    params JSONB,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    started_at TIMESTAMP,
    finished_at TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_agent_jobs_agent_created ON agent_jobs(agent_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_agent_jobs_status ON agent_jobs(status);

-- Optional image checksum for templates (verified by the agent).
ALTER TABLE cloudinit_templates ADD COLUMN IF NOT EXISTS checksum VARCHAR(160);

INSERT INTO permissions (name, resource, action, created_at) VALUES
    ('agents.read', 'agents', 'read', NOW()),
    ('agents.write', 'agents', 'write', NOW()),
    ('agents.delete', 'agents', 'delete', NOW())
ON CONFLICT (name) DO NOTHING;

-- admin only: enrolling an agent hands out root-equivalent access to a node.
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id FROM permissions
WHERE name IN ('agents.read', 'agents.write', 'agents.delete')
ON CONFLICT DO NOTHING;
