ALTER TABLE cloudinit_deployments
    ADD COLUMN IF NOT EXISTS resource_pool VARCHAR(100) NOT NULL DEFAULT '';

UPDATE cloudinit_deployments
SET resource_pool = ''
WHERE resource_pool IS NULL;
