package nodes

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r *Repository) GetSSHAccessByNodeID(ctx context.Context, nodeID string) (*SSHAccess, error) {
	query := `
		SELECT node_id, host, port, username, auth_type,
			   password_encrypted, private_key_encrypted, passphrase_encrypted,
			   COALESCE(host_key, ''), COALESCE(host_key_fingerprint, ''), host_key_pinned_at,
			   created_at, updated_at
		FROM node_ssh_credentials
		WHERE node_id = $1
	`

	access := &SSHAccess{}
	var passwordEncrypted, privateKeyEncrypted, passphraseEncrypted sql.NullString
	err := r.pool.QueryRow(ctx, query, nodeID).Scan(
		&access.NodeID,
		&access.Host,
		&access.Port,
		&access.Username,
		&access.AuthType,
		&passwordEncrypted,
		&privateKeyEncrypted,
		&passphraseEncrypted,
		&access.HostKey,
		&access.HostKeyFingerprint,
		&access.HostKeyPinnedAt,
		&access.CreatedAt,
		&access.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get node ssh access: %w", err)
	}

	if passwordEncrypted.Valid {
		access.PasswordEncrypted = passwordEncrypted.String
		access.HasPassword = true
	}
	if privateKeyEncrypted.Valid {
		access.PrivateKeyEncrypted = privateKeyEncrypted.String
		access.HasPrivateKey = true
	}
	if passphraseEncrypted.Valid {
		access.PassphraseEncrypted = passphraseEncrypted.String
		access.HasPassphrase = true
	}

	return access, nil
}

func (r *Repository) UpsertSSHAccess(ctx context.Context, access *SSHAccess) error {
	query := `
		INSERT INTO node_ssh_credentials (
			node_id, host, port, username, auth_type,
			password_encrypted, private_key_encrypted, passphrase_encrypted,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (node_id)
		DO UPDATE SET
			host = EXCLUDED.host,
			port = EXCLUDED.port,
			username = EXCLUDED.username,
			auth_type = EXCLUDED.auth_type,
			password_encrypted = EXCLUDED.password_encrypted,
			private_key_encrypted = EXCLUDED.private_key_encrypted,
			passphrase_encrypted = EXCLUDED.passphrase_encrypted,
			updated_at = EXCLUDED.updated_at
	`

	now := time.Now()
	if access.CreatedAt.IsZero() {
		access.CreatedAt = now
	}
	access.UpdatedAt = now

	_, err := r.pool.Exec(ctx, query,
		access.NodeID,
		access.Host,
		access.Port,
		access.Username,
		access.AuthType,
		nullString(access.PasswordEncrypted),
		nullString(access.PrivateKeyEncrypted),
		nullString(access.PassphraseEncrypted),
		access.CreatedAt,
		access.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to upsert node ssh access: %w", err)
	}

	return nil
}

func (r *Repository) DeleteSSHAccess(ctx context.Context, nodeID string) error {
	query := `DELETE FROM node_ssh_credentials WHERE node_id = $1`

	_, err := r.pool.Exec(ctx, query, nodeID)
	if err != nil {
		return fmt.Errorf("failed to delete node ssh access: %w", err)
	}

	return nil
}

func nullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// RememberSSHHostKey pins the host key on first use. It only writes when no
// key is pinned yet, so concurrent first connections cannot replace a pin.
func (r *Repository) RememberSSHHostKey(ctx context.Context, nodeID, hostKey, fingerprint string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE node_ssh_credentials
		SET host_key = $2, host_key_fingerprint = $3, host_key_pinned_at = NOW()
		WHERE node_id = $1 AND host_key IS NULL`, nodeID, hostKey, fingerprint)
	if err != nil {
		return fmt.Errorf("failed to pin ssh host key: %w", err)
	}
	return nil
}

// ClearSSHHostKey forgets the pinned key (host changed or key rotated).
func (r *Repository) ClearSSHHostKey(ctx context.Context, nodeID string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE node_ssh_credentials
		SET host_key = NULL, host_key_fingerprint = NULL, host_key_pinned_at = NULL
		WHERE node_id = $1`, nodeID)
	if err != nil {
		return fmt.Errorf("failed to clear ssh host key: %w", err)
	}
	return nil
}
