-- Create node SSH credentials table
CREATE TABLE IF NOT EXISTS node_ssh_credentials (
    node_id UUID PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
    host VARCHAR(255) NOT NULL,
    port INTEGER NOT NULL DEFAULT 22,
    username VARCHAR(120) NOT NULL,
    auth_type VARCHAR(20) NOT NULL,
    password_encrypted TEXT,
    private_key_encrypted TEXT,
    passphrase_encrypted TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),

    CONSTRAINT node_ssh_auth_type_check CHECK (auth_type IN ('password', 'key'))
);

CREATE INDEX IF NOT EXISTS idx_node_ssh_credentials_node_id ON node_ssh_credentials(node_id);
