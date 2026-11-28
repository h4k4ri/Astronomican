DROP INDEX IF EXISTS idx_cloudinit_deployments_user_id;

ALTER TABLE cloudinit_deployments
    DROP COLUMN IF EXISTS profile_name;

ALTER TABLE cloudinit_deployments
    DROP COLUMN IF EXISTS user_id;
