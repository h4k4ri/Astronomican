package panels

import (
	"encoding/json"
	"time"
)

type Panel struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Config    string    `json:"config"`
	IsDefault bool      `json:"is_default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Widgets   []Widget  `json:"widgets,omitempty"`
}

type Widget struct {
	ID        string          `json:"id"`
	PanelID   string          `json:"panel_id"`
	Type      string          `json:"type"`
	Title     string          `json:"title"`
	Config    json.RawMessage `json:"config"`
	Order     int             `json:"order"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type CreatePanelRequest struct {
	Name      string          `json:"name" validate:"required"`
	Config    json.RawMessage `json:"config"`
	IsDefault bool            `json:"is_default"`
}

type UpdatePanelRequest struct {
	Name      string          `json:"name,omitempty"`
	Config    json.RawMessage `json:"config,omitempty"`
	IsDefault *bool           `json:"is_default,omitempty"`
}

type CreateWidgetRequest struct {
	Type   string          `json:"type" validate:"required"`
	Title  string          `json:"title" validate:"required"`
	Config json.RawMessage `json:"config"`
	Order  int             `json:"order"`
}

type UpdateWidgetRequest struct {
	Type   string          `json:"type,omitempty"`
	Title  string          `json:"title,omitempty"`
	Config json.RawMessage `json:"config,omitempty"`
	Order  *int            `json:"order,omitempty"`
}

type PanelsResponse struct {
	Panels []Panel `json:"panels"`
	Total  int     `json:"total"`
}
