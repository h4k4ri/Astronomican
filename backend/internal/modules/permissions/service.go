package permissions

import (
	"context"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetAll(ctx context.Context) ([]Permission, error) {
	permissions, err := s.repo.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	if permissions == nil {
		permissions = []Permission{}
	}

	return permissions, nil
}

func (s *Service) GetByResource(ctx context.Context, resource string) ([]Permission, error) {
	permissions, err := s.repo.GetByResource(ctx, resource)
	if err != nil {
		return nil, err
	}

	if permissions == nil {
		permissions = []Permission{}
	}

	return permissions, nil
}
