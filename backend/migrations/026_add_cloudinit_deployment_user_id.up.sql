ALTER TABLE cloudinit_deployments
    ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES cloudinit_users(id) ON DELETE SET NULL;

ALTER TABLE cloudinit_deployments
    ADD COLUMN IF NOT EXISTS profile_name VARCHAR(120);

CREATE INDEX IF NOT EXISTS idx_cloudinit_deployments_user_id ON cloudinit_deployments(user_id);
