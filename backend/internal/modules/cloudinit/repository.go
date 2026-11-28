package cloudinit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) CreateUser(ctx context.Context, user *CloudInitUser) error {
	now := time.Now()
	user.ID = uuid.New().String()
	user.Status = setDefault(user.Status, "active")
	user.CreatedAt = now
	user.UpdatedAt = now

	_, err := r.pool.Exec(ctx, `
		INSERT INTO cloudinit_users (
			id, name, username, ssh_keys, is_default, status, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, user.ID, user.Name, user.Username, user.SSHKeys, user.IsDefault, user.Status, user.CreatedAt, user.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}

	return nil
}

func (r *Repository) ListUsers(ctx context.Context) ([]CloudInitUser, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, username, COALESCE(ssh_keys, '{}'::text[]), is_default, status, created_at, updated_at
		FROM cloudinit_users
		ORDER BY is_default DESC, created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}
	defer rows.Close()

	var users []CloudInitUser
	for rows.Next() {
		var user CloudInitUser
		if err := rows.Scan(
			&user.ID,
			&user.Name,
			&user.Username,
			&user.SSHKeys,
			&user.IsDefault,
			&user.Status,
			&user.CreatedAt,
			&user.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}
		users = append(users, user)
	}

	return users, rows.Err()
}

func (r *Repository) GetUser(ctx context.Context, id string) (*CloudInitUser, error) {
	var user CloudInitUser
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, username, COALESCE(ssh_keys, '{}'::text[]), is_default, status, created_at, updated_at
		FROM cloudinit_users
		WHERE id = $1
	`, id).Scan(
		&user.ID,
		&user.Name,
		&user.Username,
		&user.SSHKeys,
		&user.IsDefault,
		&user.Status,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	return &user, nil
}

func (r *Repository) GetUsersByIDs(ctx context.Context, ids []string) ([]CloudInitUser, error) {
	if len(ids) == 0 {
		return []CloudInitUser{}, nil
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, name, username, COALESCE(ssh_keys, '{}'::text[]), is_default, status, created_at, updated_at
		FROM cloudinit_users
		WHERE id::text = ANY($1)
		ORDER BY is_default DESC, created_at DESC
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to get users by ids: %w", err)
	}
	defer rows.Close()

	var users []CloudInitUser
	for rows.Next() {
		var user CloudInitUser
		if err := rows.Scan(
			&user.ID,
			&user.Name,
			&user.Username,
			&user.SSHKeys,
			&user.IsDefault,
			&user.Status,
			&user.CreatedAt,
			&user.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}
		users = append(users, user)
	}

	return users, rows.Err()
}

func (r *Repository) DeleteUser(ctx context.Context, id string) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM cloudinit_users WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

func (r *Repository) CreateImage(ctx context.Context, image *Image) error {
	now := time.Now()
	image.ID = uuid.New().String()
	image.Status = setDefault(image.Status, "active")
	image.CreatedAt = now
	image.UpdatedAt = now

	_, err := r.pool.Exec(ctx, `
		INSERT INTO cloudinit_images (
			id, name, os_type, os_version, connection_id, node_name,
			source_storage_id, source_volume_id, default_username, checksum_sha256,
			status, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`, image.ID, image.Name, image.OSType, image.OSVersion, image.ConnectionID, image.NodeName,
		image.SourceStorageID, image.SourceVolumeID, image.DefaultUsername, image.ChecksumSHA256,
		image.Status, image.CreatedAt, image.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create image: %w", err)
	}

	return nil
}

func (r *Repository) ListImages(ctx context.Context) ([]Image, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT i.id, i.name, i.os_type, i.os_version, i.connection_id, c.name, i.node_name,
			   i.source_storage_id, i.source_volume_id, i.default_username, i.checksum_sha256,
			   i.status, i.created_at, i.updated_at
		FROM cloudinit_images i
		LEFT JOIN proxmox_connections c ON c.id = i.connection_id
		ORDER BY i.created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to list images: %w", err)
	}
	defer rows.Close()

	var images []Image
	for rows.Next() {
		var img Image
		if err := rows.Scan(
			&img.ID,
			&img.Name,
			&img.OSType,
			&img.OSVersion,
			&img.ConnectionID,
			&img.ConnectionName,
			&img.NodeName,
			&img.SourceStorageID,
			&img.SourceVolumeID,
			&img.DefaultUsername,
			&img.ChecksumSHA256,
			&img.Status,
			&img.CreatedAt,
			&img.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan image: %w", err)
		}
		images = append(images, img)
	}

	return images, rows.Err()
}

func (r *Repository) GetImage(ctx context.Context, id string) (*Image, error) {
	var img Image
	err := r.pool.QueryRow(ctx, `
		SELECT i.id, i.name, i.os_type, i.os_version, i.connection_id, c.name, i.node_name,
			   i.source_storage_id, i.source_volume_id, i.default_username, i.checksum_sha256,
			   i.status, i.created_at, i.updated_at
		FROM cloudinit_images i
		LEFT JOIN proxmox_connections c ON c.id = i.connection_id
		WHERE i.id = $1
	`, id).Scan(
		&img.ID,
		&img.Name,
		&img.OSType,
		&img.OSVersion,
		&img.ConnectionID,
		&img.ConnectionName,
		&img.NodeName,
		&img.SourceStorageID,
		&img.SourceVolumeID,
		&img.DefaultUsername,
		&img.ChecksumSHA256,
		&img.Status,
		&img.CreatedAt,
		&img.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get image: %w", err)
	}

	return &img, nil
}

func (r *Repository) DeleteImage(ctx context.Context, id string) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM cloudinit_images WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete image: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("image not found")
	}
	return nil
}

func (r *Repository) CreateTemplate(ctx context.Context, template *Template) error {
	now := time.Now()
	template.ID = uuid.New().String()
	template.Status = setDefault(template.Status, "pending")
	template.Bridge = setDefault(template.Bridge, "vmbr0")
	if template.CPUCores <= 0 {
		template.CPUCores = 2
	}
	if template.MemoryMB <= 0 {
		template.MemoryMB = 2048
	}
	template.CreatedAt = now
	template.UpdatedAt = now

	_, err := r.pool.Exec(ctx, `
		INSERT INTO cloudinit_templates (
			id, name, connection_id, node_id, node_name, vmid, source_url, download_path,
			target_storage_id, bridge, cpu_cores, memory_mb, status,
			proxmox_task_upid, error_message, created_at, updated_at, checksum
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8,
			$9, $10, $11, $12, $13,
			$14, $15, $16, $17, NULLIF($18, '')
		)
	`, template.ID, template.Name, template.ConnectionID, template.NodeID, template.NodeName, template.VMID, template.SourceURL, template.DownloadPath,
		template.TargetStorageID, template.Bridge, template.CPUCores, template.MemoryMB, template.Status,
		template.ProxmoxTaskUPID, template.ErrorMessage, template.CreatedAt, template.UpdatedAt, template.Checksum)
	if err != nil {
		return fmt.Errorf("failed to create template: %w", err)
	}

	return nil
}

func (r *Repository) ListTemplates(ctx context.Context) ([]Template, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.name, t.connection_id, c.name, t.node_id, t.node_name, t.vmid,
		       t.source_url, t.download_path, t.target_storage_id, t.bridge,
		       t.cpu_cores, t.memory_mb, t.status, t.proxmox_task_upid, t.error_message,
		       t.created_at, t.updated_at, COALESCE(t.checksum, '')
		FROM cloudinit_templates t
		LEFT JOIN proxmox_connections c ON c.id = t.connection_id
		ORDER BY t.created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to list templates: %w", err)
	}
	defer rows.Close()

	templates := make([]Template, 0)
	for rows.Next() {
		var template Template
		if err := rows.Scan(
			&template.ID,
			&template.Name,
			&template.ConnectionID,
			&template.ConnectionName,
			&template.NodeID,
			&template.NodeName,
			&template.VMID,
			&template.SourceURL,
			&template.DownloadPath,
			&template.TargetStorageID,
			&template.Bridge,
			&template.CPUCores,
			&template.MemoryMB,
			&template.Status,
			&template.ProxmoxTaskUPID,
			&template.ErrorMessage,
			&template.CreatedAt,
			&template.UpdatedAt,
			&template.Checksum,
		); err != nil {
			return nil, fmt.Errorf("failed to scan template: %w", err)
		}
		templates = append(templates, template)
	}

	return templates, rows.Err()
}

func (r *Repository) GetTemplate(ctx context.Context, id string) (*Template, error) {
	var template Template
	err := r.pool.QueryRow(ctx, `
		SELECT t.id, t.name, t.connection_id, c.name, t.node_id, t.node_name, t.vmid,
		       t.source_url, t.download_path, t.target_storage_id, t.bridge,
		       t.cpu_cores, t.memory_mb, t.status, t.proxmox_task_upid, t.error_message,
		       t.created_at, t.updated_at, COALESCE(t.checksum, '')
		FROM cloudinit_templates t
		LEFT JOIN proxmox_connections c ON c.id = t.connection_id
		WHERE t.id = $1
	`, id).Scan(
		&template.ID,
		&template.Name,
		&template.ConnectionID,
		&template.ConnectionName,
		&template.NodeID,
		&template.NodeName,
		&template.VMID,
		&template.SourceURL,
		&template.DownloadPath,
		&template.TargetStorageID,
		&template.Bridge,
		&template.CPUCores,
		&template.MemoryMB,
		&template.Status,
		&template.ProxmoxTaskUPID,
		&template.ErrorMessage,
		&template.CreatedAt,
		&template.UpdatedAt,
		&template.Checksum,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get template: %w", err)
	}

	return &template, nil
}

func (r *Repository) UpdateTemplateStatus(ctx context.Context, id, status, taskUPID, errorMessage string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE cloudinit_templates
		SET status = $2,
		    proxmox_task_upid = COALESCE(NULLIF($3, ''), proxmox_task_upid),
		    error_message = $4,
		    updated_at = NOW()
		WHERE id = $1
	`, id, status, taskUPID, errorMessage)
	if err != nil {
		return fmt.Errorf("failed to update template status: %w", err)
	}
	return nil
}

func (r *Repository) DeleteTemplate(ctx context.Context, id string) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM cloudinit_templates WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete template: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("template not found")
	}
	return nil
}

func (r *Repository) CreateDeployment(ctx context.Context, deployment *Deployment, selections []DeploymentUserSelection) error {
	now := time.Now()
	deployment.ID = uuid.New().String()
	deployment.Status = setDefault(deployment.Status, "pending")
	deployment.IPConfig = setDefault(deployment.IPConfig, "ip=dhcp")
	deployment.CreatedAt = now
	deployment.UpdatedAt = now

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("failed to begin deployment transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `
		INSERT INTO cloudinit_deployments (
			id, image_id, source_storage_id, source_volume_id, name, vmid, connection_id, node_name, target_storage_id, bridge,
			resource_pool, cpu_cores, memory_mb, disk_gb, username, ssh_keys, password_secret_id,
			ip_config, status, proxmox_task_upid, error_message, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23)
	`, deployment.ID, nullableString(deployment.ImageID), deployment.SourceStorageID, deployment.SourceVolumeID,
		deployment.Name, deployment.VMID, deployment.ConnectionID,
		deployment.NodeName, deployment.TargetStorageID, deployment.Bridge, deployment.ResourcePool,
		deployment.CPUCores, deployment.MemoryMB, deployment.DiskGB, deployment.Username, deployment.SSHKeys,
		nullableString(deployment.PasswordSecretID), deployment.IPConfig, deployment.Status,
		nullableString(deployment.ProxmoxTaskUPID), nullableString(deployment.ErrorMessage),
		deployment.CreatedAt, deployment.UpdatedAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("%w: vmid %d on node %s", ErrVMIDReserved, deployment.VMID, deployment.NodeName)
		}
		return fmt.Errorf("failed to create deployment: %w", err)
	}

	if err := r.replaceDeploymentUsersTx(ctx, tx, deployment.ID, selections); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit deployment transaction: %w", err)
	}

	return nil
}

func (r *Repository) ListDeployments(ctx context.Context) ([]Deployment, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.id, d.image_id, i.name, d.source_storage_id, d.source_volume_id, d.name, d.vmid, d.connection_id, c.name, d.node_name,
			   d.target_storage_id, d.bridge, d.resource_pool,
			   COALESCE(users.user_ids, '{}'::text[]), COALESCE(users.user_names, '{}'::text[]),
			   d.cpu_cores, d.memory_mb, d.disk_gb, d.username, COALESCE(d.ssh_keys, '{}'::text[]),
			   d.password_secret_id, d.ip_config, d.status, d.proxmox_task_upid, d.error_message,
			   d.created_at, d.updated_at
		FROM cloudinit_deployments d
		LEFT JOIN cloudinit_images i ON i.id = d.image_id
		LEFT JOIN proxmox_connections c ON c.id = d.connection_id
		LEFT JOIN LATERAL (
			SELECT
				array_agg(du.user_id::text ORDER BY du.is_default DESC, du.created_at, du.user_id) AS user_ids,
				array_agg(u.name ORDER BY du.is_default DESC, du.created_at, du.user_id) AS user_names
			FROM cloudinit_deployment_users du
			JOIN cloudinit_users u ON u.id = du.user_id
			WHERE du.deployment_id = d.id
		) users ON TRUE
		ORDER BY d.created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to list deployments: %w", err)
	}
	defer rows.Close()

	var deployments []Deployment
	for rows.Next() {
		var dep Deployment
		var imageID sql.NullString
		var imageName sql.NullString
		var passwordSecretID sql.NullString
		var taskUPID sql.NullString
		var errorMessage sql.NullString
		if err := rows.Scan(
			&dep.ID,
			&imageID,
			&imageName,
			&dep.SourceStorageID,
			&dep.SourceVolumeID,
			&dep.Name,
			&dep.VMID,
			&dep.ConnectionID,
			&dep.ConnectionName,
			&dep.NodeName,
			&dep.TargetStorageID,
			&dep.Bridge,
			&dep.ResourcePool,
			&dep.UserIDs,
			&dep.UserNames,
			&dep.CPUCores,
			&dep.MemoryMB,
			&dep.DiskGB,
			&dep.Username,
			&dep.SSHKeys,
			&passwordSecretID,
			&dep.IPConfig,
			&dep.Status,
			&taskUPID,
			&errorMessage,
			&dep.CreatedAt,
			&dep.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan deployment: %w", err)
		}

		dep.ImageID = nullStringValue(imageID)
		dep.ImageName = nullStringValue(imageName)
		dep.PasswordSecretID = nullStringValue(passwordSecretID)
		dep.ProxmoxTaskUPID = nullStringValue(taskUPID)
		dep.ErrorMessage = nullStringValue(errorMessage)
		deployments = append(deployments, dep)
	}

	return deployments, rows.Err()
}

func (r *Repository) GetDeployment(ctx context.Context, id string) (*Deployment, error) {
	var dep Deployment
	var imageID sql.NullString
	var imageName sql.NullString
	var passwordSecretID sql.NullString
	var taskUPID sql.NullString
	var errorMessage sql.NullString
	err := r.pool.QueryRow(ctx, `
		SELECT d.id, d.image_id, i.name, d.source_storage_id, d.source_volume_id, d.name, d.vmid, d.connection_id, c.name, d.node_name,
			   d.target_storage_id, d.bridge, d.resource_pool,
			   COALESCE(users.user_ids, '{}'::text[]), COALESCE(users.user_names, '{}'::text[]),
			   d.cpu_cores, d.memory_mb, d.disk_gb, d.username, COALESCE(d.ssh_keys, '{}'::text[]),
			   d.password_secret_id, d.ip_config, d.status, d.proxmox_task_upid, d.error_message,
			   d.vm_created, d.created_at, d.updated_at
		FROM cloudinit_deployments d
		LEFT JOIN cloudinit_images i ON i.id = d.image_id
		LEFT JOIN proxmox_connections c ON c.id = d.connection_id
		LEFT JOIN LATERAL (
			SELECT
				array_agg(du.user_id::text ORDER BY du.is_default DESC, du.created_at, du.user_id) AS user_ids,
				array_agg(u.name ORDER BY du.is_default DESC, du.created_at, du.user_id) AS user_names
			FROM cloudinit_deployment_users du
			JOIN cloudinit_users u ON u.id = du.user_id
			WHERE du.deployment_id = d.id
		) users ON TRUE
		WHERE d.id = $1
	`, id).Scan(
		&dep.ID,
		&imageID,
		&imageName,
		&dep.SourceStorageID,
		&dep.SourceVolumeID,
		&dep.Name,
		&dep.VMID,
		&dep.ConnectionID,
		&dep.ConnectionName,
		&dep.NodeName,
		&dep.TargetStorageID,
		&dep.Bridge,
		&dep.ResourcePool,
		&dep.UserIDs,
		&dep.UserNames,
		&dep.CPUCores,
		&dep.MemoryMB,
		&dep.DiskGB,
		&dep.Username,
		&dep.SSHKeys,
		&passwordSecretID,
		&dep.IPConfig,
		&dep.Status,
		&taskUPID,
		&errorMessage,
		&dep.VMCreated,
		&dep.CreatedAt,
		&dep.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get deployment: %w", err)
	}

	dep.ImageID = nullStringValue(imageID)
	dep.ImageName = nullStringValue(imageName)
	dep.PasswordSecretID = nullStringValue(passwordSecretID)
	dep.ProxmoxTaskUPID = nullStringValue(taskUPID)
	dep.ErrorMessage = nullStringValue(errorMessage)
	return &dep, nil
}

func (r *Repository) UpdateDeployment(ctx context.Context, deployment *Deployment) error {
	deployment.UpdatedAt = time.Now()
	_, err := r.pool.Exec(ctx, `
		UPDATE cloudinit_deployments
		SET image_id = $2, source_storage_id = $3, source_volume_id = $4, name = $5, vmid = $6, connection_id = $7, node_name = $8,
			target_storage_id = $9, bridge = $10, resource_pool = $11, cpu_cores = $12, memory_mb = $13, disk_gb = $14,
			username = $15, ssh_keys = $16, password_secret_id = $17, ip_config = $18,
			status = $19, proxmox_task_upid = $20, error_message = $21, updated_at = $22
		WHERE id = $1
	`, deployment.ID, nullableString(deployment.ImageID), deployment.SourceStorageID, deployment.SourceVolumeID, deployment.Name, deployment.VMID, deployment.ConnectionID, deployment.NodeName,
		deployment.TargetStorageID, deployment.Bridge, deployment.ResourcePool, deployment.CPUCores, deployment.MemoryMB, deployment.DiskGB,
		deployment.Username, deployment.SSHKeys, nullableString(deployment.PasswordSecretID), deployment.IPConfig,
		deployment.Status, nullableString(deployment.ProxmoxTaskUPID), nullableString(deployment.ErrorMessage), deployment.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to update deployment: %w", err)
	}

	return nil
}

func (r *Repository) ReplaceDeploymentUsers(ctx context.Context, deploymentID string, selections []DeploymentUserSelection) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("failed to begin deployment users transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := r.replaceDeploymentUsersTx(ctx, tx, deploymentID, selections); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit deployment users transaction: %w", err)
	}

	return nil
}

func (r *Repository) replaceDeploymentUsersTx(ctx context.Context, tx pgx.Tx, deploymentID string, selections []DeploymentUserSelection) error {
	if _, err := tx.Exec(ctx, `DELETE FROM cloudinit_deployment_users WHERE deployment_id = $1`, deploymentID); err != nil {
		return fmt.Errorf("failed to clear deployment users: %w", err)
	}

	seen := map[string]DeploymentUserSelection{}
	indexByID := map[string]int{}
	ordered := make([]DeploymentUserSelection, 0, len(selections))
	for _, selection := range selections {
		userID := strings.TrimSpace(selection.UserID)
		if userID == "" {
			continue
		}
		selection.UserID = userID
		if existing, ok := seen[userID]; ok {
			if selection.IsDefault && !existing.IsDefault {
				existing.IsDefault = true
				seen[userID] = existing
				if idx, exists := indexByID[userID]; exists {
					ordered[idx].IsDefault = true
				}
			}
			continue
		}
		seen[userID] = selection
		indexByID[userID] = len(ordered)
		ordered = append(ordered, selection)
	}

	for _, selection := range ordered {
		if _, err := tx.Exec(ctx, `
			INSERT INTO cloudinit_deployment_users (deployment_id, user_id, is_default)
			VALUES ($1, $2, $3)
		`, deploymentID, selection.UserID, selection.IsDefault); err != nil {
			return fmt.Errorf("failed to add deployment user: %w", err)
		}
	}

	return nil
}

func (r *Repository) UpdateDeploymentStatus(ctx context.Context, id, status, upid, errorMessage string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE cloudinit_deployments
		SET status = $2, proxmox_task_upid = $3, error_message = $4, updated_at = $5
		WHERE id = $1
	`, id, status, nullableString(upid), nullableString(errorMessage), time.Now())
	if err != nil {
		return fmt.Errorf("failed to update deployment status: %w", err)
	}
	return nil
}

// SetDeploymentVMCreated records whether this deployment owns the VM at its
// (node, vmid).
func (r *Repository) SetDeploymentVMCreated(ctx context.Context, id string, created bool) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE cloudinit_deployments SET vm_created = $2, updated_at = NOW() WHERE id = $1
	`, id, created)
	if err != nil {
		return fmt.Errorf("failed to update deployment vm ownership: %w", err)
	}
	return nil
}

// FailInterruptedWork closes jobs, deployments and templates left in a
// transitional state by a previous process. Jobs run as goroutines of the API
// process, so anything still "in progress" at startup can never finish.
func (r *Repository) FailInterruptedWork(ctx context.Context) (jobs, deployments, templates int64, err error) {
	const reason = "interrupted by a backend restart"

	tag, err := r.pool.Exec(ctx, `
		UPDATE jobs
		SET status = 'failed', message = 'Interrupted by a backend restart', error_message = $1,
		    failed_at = NOW(), progress = 100
		WHERE status IN ('pending', 'running')
	`, reason)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("failed to close interrupted jobs: %w", err)
	}
	jobs = tag.RowsAffected()

	tag, err = r.pool.Exec(ctx, `
		UPDATE cloudinit_deployments
		SET status = 'error', error_message = $1, updated_at = NOW()
		WHERE status IN ('pending', 'creating', 'importing_disk', 'configuring', 'resizing', 'starting', 'stopping', 'deleting')
	`, reason+"; check the VM on Proxmox, then retry the action or delete the deployment")
	if err != nil {
		return jobs, 0, 0, fmt.Errorf("failed to close interrupted deployments: %w", err)
	}
	deployments = tag.RowsAffected()

	tag, err = r.pool.Exec(ctx, `
		UPDATE cloudinit_templates
		SET status = 'error', error_message = $1, updated_at = NOW()
		WHERE status IN ('pending', 'downloading')
	`, reason)
	if err != nil {
		return jobs, deployments, 0, fmt.Errorf("failed to close interrupted templates: %w", err)
	}
	return jobs, deployments, tag.RowsAffected(), nil
}

func (r *Repository) MarkDeploymentDeleted(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE cloudinit_deployments
		SET status = 'deleted', updated_at = $2
		WHERE id = $1
	`, id, time.Now())
	if err != nil {
		return fmt.Errorf("failed to mark deployment deleted: %w", err)
	}
	return nil
}

func (r *Repository) CreateJob(ctx context.Context, job *Job) error {
	now := time.Now()
	job.ID = uuid.New().String()
	job.Status = setDefault(job.Status, "pending")
	job.Progress = clampProgress(job.Progress)
	job.CreatedAt = now

	_, err := r.pool.Exec(ctx, `
		INSERT INTO jobs (
			id, type, status, resource_type, resource_id, progress, message,
			error_message, proxmox_task_upid, created_at, started_at, completed_at, failed_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`, job.ID, job.Type, job.Status, job.ResourceType, job.ResourceID, job.Progress, job.Message,
		job.ErrorMessage, job.ProxmoxTaskUPID, job.CreatedAt, job.StartedAt, job.CompletedAt, job.FailedAt)
	if err != nil {
		return fmt.Errorf("failed to create job: %w", err)
	}

	return nil
}

func (r *Repository) GetJob(ctx context.Context, id string) (*Job, error) {
	var job Job
	err := r.pool.QueryRow(ctx, `
		SELECT id, type, status, resource_type, resource_id, progress, message, error_message,
			   proxmox_task_upid, created_at, started_at, completed_at, failed_at
		FROM jobs
		WHERE id = $1
	`, id).Scan(
		&job.ID,
		&job.Type,
		&job.Status,
		&job.ResourceType,
		&job.ResourceID,
		&job.Progress,
		&job.Message,
		&job.ErrorMessage,
		&job.ProxmoxTaskUPID,
		&job.CreatedAt,
		&job.StartedAt,
		&job.CompletedAt,
		&job.FailedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get job: %w", err)
	}

	return &job, nil
}

func (r *Repository) ListJobs(ctx context.Context, limit int) ([]Job, error) {
	if limit <= 0 {
		limit = 50
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, type, status, resource_type, resource_id, progress, message, error_message,
			   proxmox_task_upid, created_at, started_at, completed_at, failed_at
		FROM jobs
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}
	defer rows.Close()

	var jobs []Job
	for rows.Next() {
		var job Job
		if err := rows.Scan(
			&job.ID,
			&job.Type,
			&job.Status,
			&job.ResourceType,
			&job.ResourceID,
			&job.Progress,
			&job.Message,
			&job.ErrorMessage,
			&job.ProxmoxTaskUPID,
			&job.CreatedAt,
			&job.StartedAt,
			&job.CompletedAt,
			&job.FailedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan job: %w", err)
		}
		jobs = append(jobs, job)
	}

	return jobs, rows.Err()
}

func (r *Repository) UpdateJob(ctx context.Context, job *Job) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE jobs
		SET type = $2, status = $3, resource_type = $4, resource_id = $5, progress = $6,
			message = $7, error_message = $8, proxmox_task_upid = $9, started_at = $10,
			completed_at = $11, failed_at = $12
		WHERE id = $1
	`, job.ID, job.Type, job.Status, job.ResourceType, job.ResourceID, clampProgress(job.Progress), job.Message,
		job.ErrorMessage, job.ProxmoxTaskUPID, job.StartedAt, job.CompletedAt, job.FailedAt)
	if err != nil {
		return fmt.Errorf("failed to update job: %w", err)
	}

	return nil
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullStringValue(value sql.NullString) string {
	if value.Valid {
		return value.String
	}
	return ""
}

func setDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func clampProgress(progress int) int {
	if progress < 0 {
		return 0
	}
	if progress > 100 {
		return 100
	}
	return progress
}
