-- SSH host key pinning (trust on first use). The first successful connection
-- records the server key; later connections must present the same key.
ALTER TABLE node_ssh_credentials ADD COLUMN IF NOT EXISTS host_key TEXT NULL;
ALTER TABLE node_ssh_credentials ADD COLUMN IF NOT EXISTS host_key_fingerprint VARCHAR(128) NULL;
ALTER TABLE node_ssh_credentials ADD COLUMN IF NOT EXISTS host_key_pinned_at TIMESTAMP NULL;
