CREATE TABLE IF NOT EXISTS cloudinit_users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(120) NOT NULL,
    username VARCHAR(50) NOT NULL,
    ssh_keys TEXT[],

    status VARCHAR(20) NOT NULL DEFAULT 'active',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_cloudinit_users_status ON cloudinit_users(status);
CREATE INDEX IF NOT EXISTS idx_cloudinit_users_username ON cloudinit_users(username);
