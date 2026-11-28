package pbs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Connection is a Proxmox Backup Server the panel manages. The token secret
// is stored encrypted (security.Encryption, same key as PVE connections).
type Connection struct {
	ID                   string     `json:"id"`
	Name                 string     `json:"name"`
	APIURL               string     `json:"api_url"`
	Fingerprint          string     `json:"fingerprint,omitempty"`
	TokenID              string     `json:"token_id"`
	TokenSecretEncrypted string     `json:"-"`
	IsActive             bool       `json:"is_active"`
	LastCheckedAt        *time.Time `json:"last_checked_at,omitempty"`
	LastError            *string    `json:"last_error,omitempty"`
	Version              string     `json:"version,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// Store persists PBS connections.
type Store interface {
	Create(ctx context.Context, c *Connection) error
	GetByID(ctx context.Context, id string) (*Connection, error)
	GetAll(ctx context.Context) ([]Connection, error)
	Update(ctx context.Context, c *Connection) error
	Delete(ctx context.Context, id string) error
	UpdateLastChecked(ctx context.Context, id string, version string, lastError *string) error
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

const connColumns = `id, name, api_url, COALESCE(fingerprint, ''), token_id, token_secret_encrypted,
	is_active, last_checked_at, last_error, COALESCE(version, ''), created_at, updated_at`

func scanConn(row pgx.Row) (*Connection, error) {
	c := &Connection{}
	err := row.Scan(&c.ID, &c.Name, &c.APIURL, &c.Fingerprint, &c.TokenID, &c.TokenSecretEncrypted,
		&c.IsActive, &c.LastCheckedAt, &c.LastError, &c.Version, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (r *Repository) Create(ctx context.Context, c *Connection) error {
	now := time.Now()
	c.ID = uuid.New().String()
	c.CreatedAt, c.UpdatedAt = now, now
	_, err := r.pool.Exec(ctx, `
		INSERT INTO pbs_connections (id, name, api_url, fingerprint, token_id, token_secret_encrypted,
			is_active, last_checked_at, last_error, version, created_at, updated_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9, NULLIF($10, ''), $11, $12)`,
		c.ID, c.Name, c.APIURL, c.Fingerprint, c.TokenID, c.TokenSecretEncrypted,
		c.IsActive, c.LastCheckedAt, c.LastError, c.Version, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create PBS connection: %w", err)
	}
	return nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*Connection, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, nil
	}
	c, err := scanConn(r.pool.QueryRow(ctx, `SELECT `+connColumns+` FROM pbs_connections WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get PBS connection: %w", err)
	}
	return c, nil
}

func (r *Repository) GetAll(ctx context.Context) ([]Connection, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+connColumns+` FROM pbs_connections ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("failed to list PBS connections: %w", err)
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		c, err := scanConn(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan PBS connection: %w", err)
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (r *Repository) Update(ctx context.Context, c *Connection) error {
	c.UpdatedAt = time.Now()
	_, err := r.pool.Exec(ctx, `
		UPDATE pbs_connections
		SET name = $2, api_url = $3, fingerprint = NULLIF($4, ''), token_id = $5, token_secret_encrypted = $6,
			is_active = $7, updated_at = $8
		WHERE id = $1`,
		c.ID, c.Name, c.APIURL, c.Fingerprint, c.TokenID, c.TokenSecretEncrypted, c.IsActive, c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to update PBS connection: %w", err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	res, err := r.pool.Exec(ctx, `DELETE FROM pbs_connections WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete PBS connection: %w", err)
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) UpdateLastChecked(ctx context.Context, id string, version string, lastError *string) error {
	now := time.Now()
	_, err := r.pool.Exec(ctx, `
		UPDATE pbs_connections
		SET last_checked_at = $2, last_error = $3, version = COALESCE(NULLIF($4, ''), version), updated_at = $2
		WHERE id = $1`, id, now, lastError, version)
	return err
}
