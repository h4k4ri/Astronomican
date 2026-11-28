package roles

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

func (s *Service) Create(ctx context.Context, req *CreateRoleRequest) (*Role, error) {
	if req.Name == "" {
		return nil, errors.New("name is required")
	}

	existing, err := s.repo.GetByName(ctx, req.Name)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing role: %w", err)
	}
	if existing != nil {
		return nil, errors.New("role with this name already exists")
	}

	role := &Role{
		Name:        req.Name,
		Description: req.Description,
		IsSystem:    false,
	}

	if err := s.repo.Create(ctx, role); err != nil {
		return nil, fmt.Errorf("failed to create role: %w", err)
	}

	if len(req.Permissions) > 0 {
		if err := s.repo.AssignPermissions(ctx, role.ID, req.Permissions); err != nil {
			return nil, fmt.Errorf("failed to assign permissions: %w", err)
		}
		role.Permissions = req.Permissions
	}

	return role, nil
}

func (s *Service) GetByID(ctx context.Context, id string) (*Role, error) {
	role, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get role: %w", err)
	}
	if role == nil {
		return nil, errors.New("role not found")
	}
	return role, nil
}

func (s *Service) GetAll(ctx context.Context, limit, offset int) ([]Role, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	return s.repo.GetAll(ctx, limit, offset)
}

func (s *Service) Update(ctx context.Context, id string, req *UpdateRoleRequest) (*Role, error) {
	role, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get role: %w", err)
	}
	if role == nil {
		return nil, errors.New("role not found")
	}
	if role.IsSystem {
		return nil, errors.New("cannot modify system role")
	}

	if req.Name != "" {
		existing, _ := s.repo.GetByName(ctx, req.Name)
		if existing != nil && existing.ID != id {
			return nil, errors.New("role with this name already exists")
		}
		role.Name = req.Name
	}
	if req.Description != "" {
		role.Description = req.Description
	}

	if err := s.repo.Update(ctx, role); err != nil {
		return nil, fmt.Errorf("failed to update role: %w", err)
	}

	if req.Permissions != nil {
		if err := s.repo.AssignPermissions(ctx, id, req.Permissions); err != nil {
			return nil, fmt.Errorf("failed to assign permissions: %w", err)
		}
		role.Permissions = req.Permissions
	}

	return role, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	role, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get role: %w", err)
	}
	if role == nil {
		return errors.New("role not found")
	}
	if role.IsSystem {
		return errors.New("cannot delete system role")
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) AssignPermissions(ctx context.Context, roleID string, req *AssignPermissionsRequest) error {
	if len(req.Permissions) == 0 {
		return errors.New("at least one permission is required")
	}

	role, err := s.repo.GetByID(ctx, roleID)
	if err != nil {
		return fmt.Errorf("failed to get role: %w", err)
	}
	if role == nil {
		return errors.New("role not found")
	}
	if role.IsSystem {
		return errors.New("cannot modify system role permissions")
	}

	return s.repo.AssignPermissions(ctx, roleID, req.Permissions)
}

func (s *Service) RemovePermission(ctx context.Context, roleID, permName string) error {
	role, err := s.repo.GetByID(ctx, roleID)
	if err != nil {
		return fmt.Errorf("failed to get role: %w", err)
	}
	if role == nil {
		return errors.New("role not found")
	}
	if role.IsSystem {
		return errors.New("cannot modify system role permissions")
	}

	return s.repo.RemovePermission(ctx, roleID, permName)
}
