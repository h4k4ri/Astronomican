ALTER TABLE node_ssh_credentials DROP COLUMN IF EXISTS host_key_pinned_at;
ALTER TABLE node_ssh_credentials DROP COLUMN IF EXISTS host_key_fingerprint;
ALTER TABLE node_ssh_credentials DROP COLUMN IF EXISTS host_key;
