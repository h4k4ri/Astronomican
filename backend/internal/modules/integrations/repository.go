package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/h4k4ri/astronomican/backend/internal/shared/database"
	"github.com/jackc/pgx/v5"
)

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, integration *Integration) error {
	query := `
		INSERT INTO integrations (id, user_id, type, name, config, is_enabled, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.db.Pool.Exec(ctx, query,
		integration.ID,
		integration.UserID,
		integration.Type,
		integration.Name,
		integration.Config,
		integration.IsEnabled,
		integration.CreatedAt,
		integration.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create integration: %w", err)
	}
	return nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*Integration, error) {
	query := `
		SELECT id, user_id, type, name, config, is_enabled, created_at, updated_at
		FROM integrations
		WHERE id = $1
	`
	var integration Integration
	err := r.db.Pool.QueryRow(ctx, query, id).Scan(
		&integration.ID,
		&integration.UserID,
		&integration.Type,
		&integration.Name,
		&integration.Config,
		&integration.IsEnabled,
		&integration.CreatedAt,
		&integration.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get integration: %w", err)
	}
	return &integration, nil
}

func (r *Repository) GetByUserID(ctx context.Context, userID string) ([]Integration, error) {
	query := `
		SELECT id, user_id, type, name, config, is_enabled, created_at, updated_at
		FROM integrations
		WHERE user_id = $1
		ORDER BY created_at DESC
	`
	rows, err := r.db.Pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get integrations: %w", err)
	}
	defer rows.Close()

	var integrations []Integration
	for rows.Next() {
		var integration Integration
		err := rows.Scan(
			&integration.ID,
			&integration.UserID,
			&integration.Type,
			&integration.Name,
			&integration.Config,
			&integration.IsEnabled,
			&integration.CreatedAt,
			&integration.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan integration: %w", err)
		}
		integrations = append(integrations, integration)
	}
	return integrations, rows.Err()
}

func (r *Repository) Update(ctx context.Context, integration *Integration) error {
	query := `
		UPDATE integrations
		SET name = $1, config = $2, is_enabled = $3, updated_at = $4
		WHERE id = $5
	`
	_, err := r.db.Pool.Exec(ctx, query,
		integration.Name,
		integration.Config,
		integration.IsEnabled,
		integration.UpdatedAt,
		integration.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update integration: %w", err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM integrations WHERE id = $1`
	_, err := r.db.Pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete integration: %w", err)
	}
	return nil
}

func (r *Repository) GetSlackConfig(ctx context.Context, userID string) (*SlackConfig, error) {
	query := `
		SELECT config FROM integrations
		WHERE user_id = $1 AND type = 'slack' AND is_enabled = true
		LIMIT 1
	`
	var configJSON string
	err := r.db.Pool.QueryRow(ctx, query, userID).Scan(&configJSON)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get slack config: %w", err)
	}

	var config SlackConfig
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		return nil, fmt.Errorf("failed to parse slack config: %w", err)
	}
	return &config, nil
}

func (r *Repository) CreateIntegration(ctx context.Context, userID, integrationType, name string, config *SlackConfig) (*Integration, error) {
	configJSON, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal config: %w", err)
	}

	integration := &Integration{
		ID:        uuid.New().String(),
		UserID:    userID,
		Type:      integrationType,
		Name:      name,
		Config:    string(configJSON),
		IsEnabled: true,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := r.Create(ctx, integration); err != nil {
		return nil, err
	}
	return integration, nil
}
