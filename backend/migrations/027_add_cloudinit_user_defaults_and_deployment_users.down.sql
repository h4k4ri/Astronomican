DROP TABLE IF EXISTS cloudinit_deployment_users;

ALTER TABLE cloudinit_users
    DROP COLUMN IF EXISTS is_default;
