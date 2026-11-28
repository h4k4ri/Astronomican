DROP INDEX IF EXISTS idx_cloudinit_deployments_source_volume_id;
DROP INDEX IF EXISTS idx_cloudinit_deployments_source_storage_id;

ALTER TABLE cloudinit_deployments
    DROP COLUMN IF EXISTS source_volume_id;

ALTER TABLE cloudinit_deployments
    DROP COLUMN IF EXISTS source_storage_id;

ALTER TABLE cloudinit_deployments
    ALTER COLUMN image_id SET NOT NULL;
