ALTER TABLE cloudinit_users
    ADD COLUMN IF NOT EXISTS is_default BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS cloudinit_deployment_users (
    deployment_id UUID NOT NULL REFERENCES cloudinit_deployments(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES cloudinit_users(id) ON DELETE CASCADE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    PRIMARY KEY (deployment_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_cloudinit_deployment_users_deployment_id ON cloudinit_deployment_users(deployment_id);
CREATE INDEX IF NOT EXISTS idx_cloudinit_deployment_users_user_id ON cloudinit_deployment_users(user_id);
