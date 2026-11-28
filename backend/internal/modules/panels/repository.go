package panels

import (
	"context"
	"encoding/json"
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

func (r *Repository) CreatePanel(ctx context.Context, panel *Panel) error {
	panel.ID = uuid.New().String()
	panel.CreatedAt = time.Now()
	panel.UpdatedAt = time.Now()

	if panel.Config == "" {
		panel.Config = "{}"
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO user_panels (id, user_id, name, config, is_default, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, panel.ID, panel.UserID, panel.Name, panel.Config, panel.IsDefault, panel.CreatedAt, panel.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create panel: %w", err)
	}

	return nil
}

func (r *Repository) GetPanelByID(ctx context.Context, id string) (*Panel, error) {
	query := `
		SELECT id, user_id, name, config, is_default, created_at, updated_at
		FROM user_panels
		WHERE id = $1
	`

	panel := &Panel{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&panel.ID,
		&panel.UserID,
		&panel.Name,
		&panel.Config,
		&panel.IsDefault,
		&panel.CreatedAt,
		&panel.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get panel: %w", err)
	}

	return panel, nil
}

func (r *Repository) GetPanelsByUserID(ctx context.Context, userID string) ([]Panel, error) {
	query := `
		SELECT id, user_id, name, config, is_default, created_at, updated_at
		FROM user_panels
		WHERE user_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query panels: %w", err)
	}
	defer rows.Close()

	var panels []Panel
	for rows.Next() {
		var p Panel
		if err := rows.Scan(
			&p.ID,
			&p.UserID,
			&p.Name,
			&p.Config,
			&p.IsDefault,
			&p.CreatedAt,
			&p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan panel: %w", err)
		}
		panels = append(panels, p)
	}

	return panels, rows.Err()
}

func (r *Repository) UpdatePanel(ctx context.Context, panel *Panel) error {
	panel.UpdatedAt = time.Now()

	_, err := r.pool.Exec(ctx, `
		UPDATE user_panels
		SET name = $2, config = $3, is_default = $4, updated_at = $5
		WHERE id = $1
	`, panel.ID, panel.Name, panel.Config, panel.IsDefault, panel.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to update panel: %w", err)
	}

	return nil
}

func (r *Repository) DeletePanel(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM user_panels WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete panel: %w", err)
	}
	return nil
}

func (r *Repository) CreateWidget(ctx context.Context, widget *Widget) error {
	widget.ID = uuid.New().String()
	widget.CreatedAt = time.Now()
	widget.UpdatedAt = time.Now()

	if widget.Config == nil {
		widget.Config = json.RawMessage("{}")
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO panel_widgets (id, panel_id, type, title, config, widget_order, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, widget.ID, widget.PanelID, widget.Type, widget.Title, widget.Config, widget.Order, widget.CreatedAt, widget.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create widget: %w", err)
	}

	return nil
}

func (r *Repository) GetWidgetByID(ctx context.Context, id string) (*Widget, error) {
	query := `
		SELECT id, panel_id, type, title, config, widget_order, created_at, updated_at
		FROM panel_widgets
		WHERE id = $1
	`

	widget := &Widget{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&widget.ID,
		&widget.PanelID,
		&widget.Type,
		&widget.Title,
		&widget.Config,
		&widget.Order,
		&widget.CreatedAt,
		&widget.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get widget: %w", err)
	}

	return widget, nil
}

func (r *Repository) GetWidgetsByPanelID(ctx context.Context, panelID string) ([]Widget, error) {
	query := `
		SELECT id, panel_id, type, title, config, widget_order, created_at, updated_at
		FROM panel_widgets
		WHERE panel_id = $1
		ORDER BY widget_order ASC
	`

	rows, err := r.pool.Query(ctx, query, panelID)
	if err != nil {
		return nil, fmt.Errorf("failed to query widgets: %w", err)
	}
	defer rows.Close()

	var widgets []Widget
	for rows.Next() {
		var w Widget
		if err := rows.Scan(
			&w.ID,
			&w.PanelID,
			&w.Type,
			&w.Title,
			&w.Config,
			&w.Order,
			&w.CreatedAt,
			&w.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan widget: %w", err)
		}
		widgets = append(widgets, w)
	}

	return widgets, rows.Err()
}

func (r *Repository) UpdateWidget(ctx context.Context, widget *Widget) error {
	widget.UpdatedAt = time.Now()

	_, err := r.pool.Exec(ctx, `
		UPDATE panel_widgets
		SET type = $2, title = $3, config = $4, widget_order = $5, updated_at = $6
		WHERE id = $1
	`, widget.ID, widget.Type, widget.Title, widget.Config, widget.Order, widget.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to update widget: %w", err)
	}

	return nil
}

func (r *Repository) DeleteWidget(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM panel_widgets WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete widget: %w", err)
	}
	return nil
}

func (r *Repository) DeleteWidgetsByPanelID(ctx context.Context, panelID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM panel_widgets WHERE panel_id = $1`, panelID)
	if err != nil {
		return fmt.Errorf("failed to delete widgets: %w", err)
	}
	return nil
}
