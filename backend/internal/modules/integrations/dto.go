package integrations

import (
	"time"
)

type Integration struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Type      string    `json:"type"`
	Name      string    `json:"name"`
	Config    string    `json:"config"`
	IsEnabled bool      `json:"is_enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SlackConfig struct {
	WebhookURL string `json:"webhook_url"`
	Channel    string `json:"channel"`
	Username   string `json:"username"`
	IconEmoji  string `json:"icon_emoji"`
}

type CreateIntegrationRequest struct {
	Type   string `json:"type" validate:"required"`
	Name   string `json:"name" validate:"required"`
	Config string `json:"config" validate:"required"`
}

type UpdateIntegrationRequest struct {
	Name      string `json:"name,omitempty"`
	Config    string `json:"config,omitempty"`
	IsEnabled *bool  `json:"is_enabled,omitempty"`
}

type IntegrationsResponse struct {
	Integrations []Integration `json:"integrations"`
	Total        int           `json:"total"`
}

type SendTestNotificationRequest struct {
	Message string `json:"message" validate:"required"`
}
