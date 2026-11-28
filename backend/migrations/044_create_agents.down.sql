-- Migration: 044_create_agents (down)
DELETE FROM permissions WHERE name IN ('agents.read', 'agents.write', 'agents.delete');
ALTER TABLE cloudinit_templates DROP COLUMN IF EXISTS checksum;
DROP TABLE IF EXISTS agent_jobs;
DROP TABLE IF EXISTS agent_enrollment_tokens;
DROP TABLE IF EXISTS agents;
DROP TABLE IF EXISTS agent_ca;
