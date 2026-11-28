package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/slack-go/slack"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) CreateSlackIntegration(ctx context.Context, userID, name string, config *SlackConfig) (*Integration, error) {
	return s.repo.CreateIntegration(ctx, userID, "slack", name, config)
}

func (s *Service) GetAll(ctx context.Context, userID string) (*IntegrationsResponse, error) {
	integrations, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if integrations == nil {
		integrations = []Integration{}
	}

	return &IntegrationsResponse{
		Integrations: integrations,
		Total:        len(integrations),
	}, nil
}

func (s *Service) GetByID(ctx context.Context, id, userID string) (*Integration, error) {
	integration, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if integration == nil {
		return nil, fmt.Errorf("integration not found")
	}
	if integration.UserID != userID {
		return nil, fmt.Errorf("integration not found")
	}
	return integration, nil
}

func (s *Service) Update(ctx context.Context, id, userID string, req *UpdateIntegrationRequest) (*Integration, error) {
	integration, err := s.GetByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}

	if req.Name != "" {
		integration.Name = req.Name
	}
	if req.Config != "" {
		integration.Config = req.Config
	}
	if req.IsEnabled != nil {
		integration.IsEnabled = *req.IsEnabled
	}
	integration.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, integration); err != nil {
		return nil, err
	}
	return integration, nil
}

func (s *Service) Delete(ctx context.Context, id, userID string) error {
	integration, err := s.GetByID(ctx, id, userID)
	if err != nil {
		return err
	}
	return s.repo.Delete(ctx, integration.ID)
}

func (s *Service) SendSlackNotification(ctx context.Context, userID string, message string) error {
	config, err := s.repo.GetSlackConfig(ctx, userID)
	if err != nil {
		return err
	}
	if config == nil {
		return fmt.Errorf("slack integration not configured or disabled")
	}

	return s.sendSlackMessage(ctx, config, message)
}

// SendSlackByIntegrationID sends through a specific Slack integration,
// whoever owns it. Used by system senders (robots) whose destination an
// administrator picked; never exposes the webhook in errors.
func (s *Service) SendSlackByIntegrationID(ctx context.Context, integrationID, message string) error {
	integration, err := s.repo.GetByID(ctx, integrationID)
	if err != nil {
		return err
	}
	if integration == nil {
		return fmt.Errorf("integração não encontrada")
	}
	if integration.Type != "slack" {
		return fmt.Errorf("a integração não é do tipo Slack")
	}
	if !integration.IsEnabled {
		return fmt.Errorf("a integração está desativada")
	}
	var config SlackConfig
	if err := json.Unmarshal([]byte(integration.Config), &config); err != nil || config.WebhookURL == "" {
		return fmt.Errorf("configuração do Slack inválida")
	}
	if err := slack.PostWebhookContext(ctx, config.WebhookURL, &slack.WebhookMessage{
		Text: message, Channel: config.Channel, Username: config.Username, IconEmoji: config.IconEmoji,
	}); err != nil {
		// The slack client may echo the request URL (the webhook secret).
		return fmt.Errorf("falha ao enviar mensagem ao Slack")
	}
	return nil
}

func (s *Service) SendTestMessage(ctx context.Context, userID string, message string) error {
	config, err := s.repo.GetSlackConfig(ctx, userID)
	if err != nil {
		return err
	}
	if config == nil {
		return fmt.Errorf("nenhuma integração com Slack configurada ou está desativada")
	}

	return s.sendSlackMessage(ctx, config, message)
}

func (s *Service) sendSlackMessage(ctx context.Context, config *SlackConfig, message string) error {
	webhookMsg := &slack.WebhookMessage{
		Text:      message,
		Channel:   config.Channel,
		Username:  config.Username,
		IconEmoji: config.IconEmoji,
	}

	err := slack.PostWebhookContext(ctx, config.WebhookURL, webhookMsg)
	if err != nil {
		return fmt.Errorf("failed to send slack message: %w", err)
	}

	return nil
}
