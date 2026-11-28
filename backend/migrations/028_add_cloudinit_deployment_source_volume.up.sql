ALTER TABLE cloudinit_deployments
    ALTER COLUMN image_id DROP NOT NULL;

ALTER TABLE cloudinit_deployments
    ADD COLUMN IF NOT EXISTS source_storage_id VARCHAR(100);

ALTER TABLE cloudinit_deployments
    ADD COLUMN IF NOT EXISTS source_volume_id VARCHAR(255);

UPDATE cloudinit_deployments d
SET source_storage_id = COALESCE(d.source_storage_id, i.source_storage_id),
    source_volume_id = COALESCE(d.source_volume_id, i.source_volume_id)
FROM cloudinit_images i
WHERE d.image_id = i.id;

ALTER TABLE cloudinit_deployments
    ALTER COLUMN source_storage_id SET NOT NULL;

ALTER TABLE cloudinit_deployments
    ALTER COLUMN source_volume_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS idx_cloudinit_deployments_source_storage_id ON cloudinit_deployments(source_storage_id);
CREATE INDEX IF NOT EXISTS idx_cloudinit_deployments_source_volume_id ON cloudinit_deployments(source_volume_id);
