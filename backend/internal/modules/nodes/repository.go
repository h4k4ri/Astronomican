package nodes

import (
	"context"
	"fmt"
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

func (r *Repository) Create(ctx context.Context, node *Node) error {
	query := `
		INSERT INTO nodes (
			id, proxmox_connection_id, node_name, status, cpu_usage,
			memory_total, memory_used, disk_total, disk_used,
			uptime_seconds, pve_version, last_seen_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`

	now := time.Now()
	node.ID = uuid.New().String()
	node.CreatedAt = now
	node.UpdatedAt = now
	node.LastSeenAt = now

	_, err := r.pool.Exec(ctx, query,
		node.ID,
		node.ProxmoxConnectionID,
		node.NodeName,
		node.Status,
		node.CPUUsage,
		node.MemoryTotal,
		node.MemoryUsed,
		node.DiskTotal,
		node.DiskUsed,
		node.UptimeSeconds,
		node.PVEVersion,
		node.LastSeenAt,
		node.CreatedAt,
		node.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create node: %w", err)
	}

	return nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*Node, error) {
	query := `
		SELECT id, proxmox_connection_id, node_name, status, cpu_usage,
			   memory_total, memory_used, disk_total, disk_used,
			   uptime_seconds, pve_version, last_seen_at, created_at, updated_at
		FROM nodes
		WHERE id = $1
	`

	node := &Node{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&node.ID,
		&node.ProxmoxConnectionID,
		&node.NodeName,
		&node.Status,
		&node.CPUUsage,
		&node.MemoryTotal,
		&node.MemoryUsed,
		&node.DiskTotal,
		&node.DiskUsed,
		&node.UptimeSeconds,
		&node.PVEVersion,
		&node.LastSeenAt,
		&node.CreatedAt,
		&node.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get node: %w", err)
	}

	return node, nil
}

func (r *Repository) GetAll(ctx context.Context) ([]Node, error) {
	query := `
		SELECT id, proxmox_connection_id, node_name, status, cpu_usage,
			   memory_total, memory_used, disk_total, disk_used,
			   uptime_seconds, pve_version, last_seen_at, created_at, updated_at
		FROM nodes
		ORDER BY created_at DESC
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get nodes: %w", err)
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var node Node
		err := rows.Scan(
			&node.ID,
			&node.ProxmoxConnectionID,
			&node.NodeName,
			&node.Status,
			&node.CPUUsage,
			&node.MemoryTotal,
			&node.MemoryUsed,
			&node.DiskTotal,
			&node.DiskUsed,
			&node.UptimeSeconds,
			&node.PVEVersion,
			&node.LastSeenAt,
			&node.CreatedAt,
			&node.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan node: %w", err)
		}
		nodes = append(nodes, node)
	}

	return nodes, rows.Err()
}

func (r *Repository) GetByConnectionID(ctx context.Context, connID string) ([]Node, error) {
	query := `
		SELECT id, proxmox_connection_id, node_name, status, cpu_usage,
			   memory_total, memory_used, disk_total, disk_used,
			   uptime_seconds, pve_version, last_seen_at, created_at, updated_at
		FROM nodes
		WHERE proxmox_connection_id = $1
		ORDER BY node_name ASC
	`

	rows, err := r.pool.Query(ctx, query, connID)
	if err != nil {
		return nil, fmt.Errorf("failed to get nodes by connection: %w", err)
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var node Node
		err := rows.Scan(
			&node.ID,
			&node.ProxmoxConnectionID,
			&node.NodeName,
			&node.Status,
			&node.CPUUsage,
			&node.MemoryTotal,
			&node.MemoryUsed,
			&node.DiskTotal,
			&node.DiskUsed,
			&node.UptimeSeconds,
			&node.PVEVersion,
			&node.LastSeenAt,
			&node.CreatedAt,
			&node.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan node: %w", err)
		}
		nodes = append(nodes, node)
	}

	return nodes, rows.Err()
}

func (r *Repository) UpsertByNodeName(ctx context.Context, node *Node) error {
	query := `
		INSERT INTO nodes (
			id, proxmox_connection_id, node_name, status, cpu_usage,
			memory_total, memory_used, disk_total, disk_used,
			uptime_seconds, pve_version, last_seen_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (proxmox_connection_id, node_name)
		DO UPDATE SET
			status = EXCLUDED.status,
			cpu_usage = EXCLUDED.cpu_usage,
			memory_total = EXCLUDED.memory_total,
			memory_used = EXCLUDED.memory_used,
			disk_total = EXCLUDED.disk_total,
			disk_used = EXCLUDED.disk_used,
			uptime_seconds = EXCLUDED.uptime_seconds,
			pve_version = EXCLUDED.pve_version,
			created_at = CASE
				WHEN nodes.created_at = '0001-01-01 00:00:00'::timestamp THEN EXCLUDED.created_at
				ELSE nodes.created_at
			END,
			last_seen_at = EXCLUDED.last_seen_at,
			updated_at = EXCLUDED.updated_at
	`

	now := time.Now()
	if node.CreatedAt.IsZero() {
		node.CreatedAt = now
	}
	node.LastSeenAt = now
	node.UpdatedAt = now

	if node.ID == "" {
		node.ID = uuid.New().String()
	}

	_, err := r.pool.Exec(ctx, query,
		node.ID,
		node.ProxmoxConnectionID,
		node.NodeName,
		node.Status,
		node.CPUUsage,
		node.MemoryTotal,
		node.MemoryUsed,
		node.DiskTotal,
		node.DiskUsed,
		node.UptimeSeconds,
		node.PVEVersion,
		node.LastSeenAt,
		node.CreatedAt,
		node.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to upsert node: %w", err)
	}

	return nil
}

func (r *Repository) DeleteByConnectionID(ctx context.Context, connID string) error {
	query := `DELETE FROM nodes WHERE proxmox_connection_id = $1`

	_, err := r.pool.Exec(ctx, query, connID)
	if err != nil {
		return fmt.Errorf("failed to delete nodes: %w", err)
	}

	return nil
}
