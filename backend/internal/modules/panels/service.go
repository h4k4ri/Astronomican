package panels

import (
	"context"
	"errors"
	"fmt"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) CreatePanel(ctx context.Context, userID string, req *CreatePanelRequest) (*Panel, error) {
	if req.Name == "" {
		return nil, errors.New("name is required")
	}

	panel := &Panel{
		UserID:    userID,
		Name:      req.Name,
		Config:    string(req.Config),
		IsDefault: req.IsDefault,
	}

	if req.IsDefault {
		if err := s.clearDefaultPanels(ctx, userID); err != nil {
			return nil, fmt.Errorf("failed to clear default panels: %w", err)
		}
	}

	if err := s.repo.CreatePanel(ctx, panel); err != nil {
		return nil, fmt.Errorf("failed to create panel: %w", err)
	}

	return panel, nil
}

func (s *Service) GetAllPanels(ctx context.Context, userID string) (*PanelsResponse, error) {
	panels, err := s.repo.GetPanelsByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get panels: %w", err)
	}

	for i := range panels {
		widgets, err := s.repo.GetWidgetsByPanelID(ctx, panels[i].ID)
		if err != nil {
			return nil, fmt.Errorf("failed to get widgets: %w", err)
		}
		panels[i].Widgets = widgets
	}

	if panels == nil {
		panels = []Panel{}
	}

	return &PanelsResponse{
		Panels: panels,
		Total:  len(panels),
	}, nil
}

func (s *Service) GetPanel(ctx context.Context, id, userID string) (*Panel, error) {
	panel, err := s.repo.GetPanelByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get panel: %w", err)
	}
	if panel == nil {
		return nil, errors.New("panel not found")
	}
	if panel.UserID != userID {
		return nil, errors.New("panel not found")
	}

	widgets, err := s.repo.GetWidgetsByPanelID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get widgets: %w", err)
	}
	panel.Widgets = widgets

	return panel, nil
}

func (s *Service) UpdatePanel(ctx context.Context, id, userID string, req *UpdatePanelRequest) (*Panel, error) {
	panel, err := s.repo.GetPanelByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get panel: %w", err)
	}
	if panel == nil {
		return nil, errors.New("panel not found")
	}
	if panel.UserID != userID {
		return nil, errors.New("panel not found")
	}

	if req.Name != "" {
		panel.Name = req.Name
	}
	if req.Config != nil {
		panel.Config = string(req.Config)
	}
	if req.IsDefault != nil {
		if *req.IsDefault {
			if err := s.clearDefaultPanels(ctx, userID); err != nil {
				return nil, fmt.Errorf("failed to clear default panels: %w", err)
			}
		}
		panel.IsDefault = *req.IsDefault
	}

	if err := s.repo.UpdatePanel(ctx, panel); err != nil {
		return nil, fmt.Errorf("failed to update panel: %w", err)
	}

	return panel, nil
}

func (s *Service) DeletePanel(ctx context.Context, id, userID string) error {
	panel, err := s.repo.GetPanelByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get panel: %w", err)
	}
	if panel == nil {
		return errors.New("panel not found")
	}
	if panel.UserID != userID {
		return errors.New("panel not found")
	}

	return s.repo.DeletePanel(ctx, id)
}

func (s *Service) CreateWidget(ctx context.Context, panelID, userID string, req *CreateWidgetRequest) (*Widget, error) {
	if req.Type == "" {
		return nil, errors.New("type is required")
	}
	if req.Title == "" {
		return nil, errors.New("title is required")
	}

	panel, err := s.repo.GetPanelByID(ctx, panelID)
	if err != nil {
		return nil, fmt.Errorf("failed to get panel: %w", err)
	}
	if panel == nil {
		return nil, errors.New("panel not found")
	}
	if panel.UserID != userID {
		return nil, errors.New("panel not found")
	}

	widget := &Widget{
		PanelID: panelID,
		Type:    req.Type,
		Title:   req.Title,
		Config:  req.Config,
		Order:   req.Order,
	}

	if err := s.repo.CreateWidget(ctx, widget); err != nil {
		return nil, fmt.Errorf("failed to create widget: %w", err)
	}

	return widget, nil
}

func (s *Service) UpdateWidget(ctx context.Context, id, userID string, req *UpdateWidgetRequest) (*Widget, error) {
	widget, err := s.repo.GetWidgetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get widget: %w", err)
	}
	if widget == nil {
		return nil, errors.New("widget not found")
	}

	panel, err := s.repo.GetPanelByID(ctx, widget.PanelID)
	if err != nil {
		return nil, fmt.Errorf("failed to get panel: %w", err)
	}
	if panel.UserID != userID {
		return nil, errors.New("widget not found")
	}

	if req.Type != "" {
		widget.Type = req.Type
	}
	if req.Title != "" {
		widget.Title = req.Title
	}
	if req.Config != nil {
		widget.Config = req.Config
	}
	if req.Order != nil {
		widget.Order = *req.Order
	}

	if err := s.repo.UpdateWidget(ctx, widget); err != nil {
		return nil, fmt.Errorf("failed to update widget: %w", err)
	}

	return widget, nil
}

func (s *Service) DeleteWidget(ctx context.Context, id, userID string) error {
	widget, err := s.repo.GetWidgetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get widget: %w", err)
	}
	if widget == nil {
		return errors.New("widget not found")
	}

	panel, err := s.repo.GetPanelByID(ctx, widget.PanelID)
	if err != nil {
		return fmt.Errorf("failed to get panel: %w", err)
	}
	if panel.UserID != userID {
		return errors.New("widget not found")
	}

	return s.repo.DeleteWidget(ctx, id)
}

func (s *Service) clearDefaultPanels(ctx context.Context, userID string) error {
	panels, err := s.repo.GetPanelsByUserID(ctx, userID)
	if err != nil {
		return err
	}
	for _, p := range panels {
		if p.IsDefault {
			p.IsDefault = false
			if err := s.repo.UpdatePanel(ctx, &p); err != nil {
				return err
			}
		}
	}
	return nil
}
