package proxmox

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, conn *Connection) error {
	query := `
		INSERT INTO proxmox_connections (
			id, name, api_url, fingerprint, token_id, token_secret_encrypted,
			is_active, latitude, longitude, location_name, last_checked_at, last_error, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`

	now := time.Now()
	conn.ID = uuid.New().String()
	conn.CreatedAt = now
	conn.UpdatedAt = now

	_, err := r.pool.Exec(ctx, query,
		conn.ID,
		conn.Name,
		conn.APIURL,
		conn.Fingerprint,
		conn.TokenID,
		conn.TokenSecretEncrypted,
		conn.IsActive,
		conn.Latitude,
		conn.Longitude,
		conn.LocationName,
		conn.LastCheckedAt,
		conn.LastError,
		conn.CreatedAt,
		conn.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create connection: %w", err)
	}

	return nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*Connection, error) {
	query := `
		SELECT id, name, api_url, COALESCE(fingerprint, ''), token_id, token_secret_encrypted,
			   is_active, latitude, longitude, COALESCE(location_name, ''), last_checked_at, last_error, created_at, updated_at
		FROM proxmox_connections
		WHERE id = $1
	`

	conn := &Connection{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&conn.ID,
		&conn.Name,
		&conn.APIURL,
		&conn.Fingerprint,
		&conn.TokenID,
		&conn.TokenSecretEncrypted,
		&conn.IsActive,
		&conn.Latitude,
		&conn.Longitude,
		&conn.LocationName,
		&conn.LastCheckedAt,
		&conn.LastError,
		&conn.CreatedAt,
		&conn.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}

	return conn, nil
}

func (r *Repository) GetAll(ctx context.Context) ([]Connection, error) {
	query := `
		SELECT id, name, api_url, COALESCE(fingerprint, ''), token_id, token_secret_encrypted,
			   is_active, latitude, longitude, COALESCE(location_name, ''), last_checked_at, last_error, created_at, updated_at
		FROM proxmox_connections
		ORDER BY created_at DESC
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get connections: %w", err)
	}
	defer rows.Close()

	var connections []Connection
	for rows.Next() {
		var conn Connection
		err := rows.Scan(
			&conn.ID,
			&conn.Name,
			&conn.APIURL,
			&conn.Fingerprint,
			&conn.TokenID,
			&conn.TokenSecretEncrypted,
			&conn.IsActive,
			&conn.Latitude,
			&conn.Longitude,
			&conn.LocationName,
			&conn.LastCheckedAt,
			&conn.LastError,
			&conn.CreatedAt,
			&conn.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan connection: %w", err)
		}
		connections = append(connections, conn)
	}

	return connections, rows.Err()
}

func (r *Repository) Update(ctx context.Context, conn *Connection) error {
	query := `
		UPDATE proxmox_connections
		SET name = $2, api_url = $3, fingerprint = $4, token_id = $5,
			token_secret_encrypted = $6, is_active = $7, latitude = $8, longitude = $9,
			location_name = $10, last_checked_at = $11, last_error = $12, updated_at = $13
		WHERE id = $1
	`

	conn.UpdatedAt = time.Now()

	_, err := r.pool.Exec(ctx, query,
		conn.ID,
		conn.Name,
		conn.APIURL,
		conn.Fingerprint,
		conn.TokenID,
		conn.TokenSecretEncrypted,
		conn.IsActive,
		conn.Latitude,
		conn.Longitude,
		conn.LocationName,
		conn.LastCheckedAt,
		conn.LastError,
		conn.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to update connection: %w", err)
	}

	return nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM proxmox_connections WHERE id = $1`

	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete connection: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("connection not found")
	}

	return nil
}

func (r *Repository) UpdateLastChecked(ctx context.Context, id string, lastError *string) error {
	query := `
		UPDATE proxmox_connections
		SET last_checked_at = $2, last_error = $3, updated_at = $4
		WHERE id = $1
	`

	now := time.Now()
	_, err := r.pool.Exec(ctx, query, id, now, lastError, now)
	if err != nil {
		return fmt.Errorf("failed to update last checked: %w", err)
	}

	return nil
}

func (r *Repository) ValidateURL(apiURL string) error {
	if !strings.HasPrefix(apiURL, "https://") && !strings.HasPrefix(apiURL, "http://") {
		return fmt.Errorf("api_url must start with https:// or http://")
	}
	return nil
}

func (r *Repository) CreateSyncExecution(ctx context.Context, exec *SyncExecution) error {
	query := `
		INSERT INTO sync_executions (id, connection_id, status, started_at, finished_at, nodes_synced, error_message)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	exec.ID = uuid.New().String()
	_, err := r.pool.Exec(ctx, query,
		exec.ID,
		exec.ConnectionID,
		exec.Status,
		exec.StartedAt,
		exec.FinishedAt,
		exec.NodesSynced,
		exec.ErrorMessage,
	)
	if err != nil {
		return fmt.Errorf("failed to create sync execution: %w", err)
	}

	return nil
}

func (r *Repository) UpdateSyncExecution(ctx context.Context, exec *SyncExecution) error {
	query := `
		UPDATE sync_executions
		SET status = $2, finished_at = $3, nodes_synced = $4, error_message = $5
		WHERE id = $1
	`

	_, err := r.pool.Exec(ctx, query,
		exec.ID,
		exec.Status,
		exec.FinishedAt,
		exec.NodesSynced,
		exec.ErrorMessage,
	)
	if err != nil {
		return fmt.Errorf("failed to update sync execution: %w", err)
	}

	return nil
}

func (r *Repository) GetSyncExecutions(ctx context.Context, limit, offset int) ([]SyncExecution, int, error) {
	countQuery := `SELECT COUNT(*) FROM sync_executions`
	var total int
	err := r.pool.QueryRow(ctx, countQuery).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count sync executions: %w", err)
	}

	query := `
		SELECT se.id, se.connection_id, COALESCE(pc.name, ''), se.status, se.started_at, se.finished_at, se.nodes_synced, COALESCE(se.error_message, '')
		FROM sync_executions se
		LEFT JOIN proxmox_connections pc ON se.connection_id = pc.id
		ORDER BY se.started_at DESC
		LIMIT $1 OFFSET $2
	`

	rows, err := r.pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get sync executions: %w", err)
	}
	defer rows.Close()

	var executions []SyncExecution
	for rows.Next() {
		var exec SyncExecution
		err := rows.Scan(
			&exec.ID,
			&exec.ConnectionID,
			&exec.ConnectionName,
			&exec.Status,
			&exec.StartedAt,
			&exec.FinishedAt,
			&exec.NodesSynced,
			&exec.ErrorMessage,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan sync execution: %w", err)
		}
		executions = append(executions, exec)
	}

	return executions, total, rows.Err()
}
