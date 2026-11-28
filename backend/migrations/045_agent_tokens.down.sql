-- Migration: 045_agent_tokens (down)
ALTER TABLE agents DROP COLUMN IF EXISTS token_rotation_id;
ALTER TABLE agents DROP COLUMN IF EXISTS token_delivery;
ALTER TABLE agents DROP COLUMN IF EXISTS prev_token_expires_at;
ALTER TABLE agents DROP COLUMN IF EXISTS prev_token_hash;
ALTER TABLE agents DROP COLUMN IF EXISTS token_rotated_by;
ALTER TABLE agents DROP COLUMN IF EXISTS token_rotated_at;
ALTER TABLE agents DROP COLUMN IF EXISTS token_created_at;
ALTER TABLE agents DROP COLUMN IF EXISTS token_hash;
