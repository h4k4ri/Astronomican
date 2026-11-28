ALTER TABLE cloudinit_deployments
    ADD COLUMN IF NOT EXISTS bridge VARCHAR(100) NOT NULL DEFAULT 'vmbr0';

UPDATE cloudinit_deployments
SET bridge = 'vmbr0'
WHERE bridge IS NULL OR bridge = '';
