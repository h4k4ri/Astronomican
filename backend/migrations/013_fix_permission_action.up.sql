-- Migration: Fix permission action constraint to allow granular actions like 'services.read', 'dns.write', etc.
-- This is needed because migration 007 created the table with a restrictive constraint
-- that only allowed 'read', 'write', 'delete', 'execute'

ALTER TABLE permissions DROP CONSTRAINT IF EXISTS chk_permission_action;

ALTER TABLE permissions ADD CONSTRAINT chk_permission_action
    CHECK (action IN ('read', 'write', 'delete', 'execute') OR action ~ '^[a-z]+\.[a-z]+$');
