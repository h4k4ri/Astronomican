-- Migration: 045_agent_tokens (up)
-- Per-agent bearer token, required on every agent connection in addition to
-- the mTLS client certificate. Only an HMAC-SHA256 of the token is stored
-- (key derived from ENCRYPTION_KEY).
ALTER TABLE agents ADD COLUMN IF NOT EXISTS token_hash CHAR(64);
ALTER TABLE agents ADD COLUMN IF NOT EXISTS token_created_at TIMESTAMP;
ALTER TABLE agents ADD COLUMN IF NOT EXISTS token_rotated_at TIMESTAMP;
ALTER TABLE agents ADD COLUMN IF NOT EXISTS token_rotated_by UUID REFERENCES users(id) ON DELETE SET NULL;
-- Previous token, accepted until prev_token_expires_at (grace period).
ALTER TABLE agents ADD COLUMN IF NOT EXISTS prev_token_hash CHAR(64);
ALTER TABLE agents ADD COLUMN IF NOT EXISTS prev_token_expires_at TIMESTAMP;
-- How the current token reached the agent: enroll | manual | stream_pending | stream_acked.
ALTER TABLE agents ADD COLUMN IF NOT EXISTS token_delivery VARCHAR(20);
ALTER TABLE agents ADD COLUMN IF NOT EXISTS token_rotation_id UUID;
