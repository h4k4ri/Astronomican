package sessions

import (
	"context"
	"time"
)

type Service struct {
	repo     *Repository
	uaParser *UAParser
}

const maxSessionsPerIP = 2

func NewService(repo *Repository, uaParser *UAParser) *Service {
	return &Service{repo: repo, uaParser: uaParser}
}

func (s *Service) RegisterLogin(ctx context.Context, userID, refreshTokenID, ipAddress, userAgent string, expiresAt time.Time) error {
	device, os, browser := s.uaParser.Parse(userAgent)
	return s.repo.Create(ctx, CreateSessionInput{
		UserID:         userID,
		RefreshTokenID: refreshTokenID,
		IPAddress:      ipAddress,
		UserAgent:      userAgent,
		Device:         device,
		OS:             os,
		Browser:        browser,
		ExpiresAt:      expiresAt,
	})
}

func (s *Service) EnforceMaxSessionsPerIP(ctx context.Context, userID, ipAddress, currentSessionID string) error {
	_, err := s.repo.RevokeOldestByUserAndIP(ctx, userID, ipAddress, currentSessionID, maxSessionsPerIP)
	return err
}

func (s *Service) TouchByRefreshTokenID(ctx context.Context, refreshTokenID string) error {
	return s.repo.Touch(ctx, refreshTokenID)
}

func (s *Service) ListActiveByUser(ctx context.Context, userID, currentTokenHash string) ([]Session, error) {
	sessions, err := s.repo.ListActiveByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if currentTokenHash != "" {
		if currentID, err := s.repo.GetRefreshTokenIDByHash(ctx, currentTokenHash); err == nil && currentID != "" {
			for i := range sessions {
				if sessions[i].RefreshTokenID == currentID {
					sessions[i].IsCurrent = true
				}
			}
		}
	}
	return sessions, nil
}

func (s *Service) Revoke(ctx context.Context, sessionID, userID string) error {
	return s.repo.Revoke(ctx, sessionID, userID)
}

func (s *Service) RevokeOthers(ctx context.Context, userID, currentTokenHash string) (int64, error) {
	if currentTokenHash == "" {
		return 0, nil
	}
	currentID, err := s.repo.GetRefreshTokenIDByHash(ctx, currentTokenHash)
	if err != nil {
		return 0, err
	}
	if currentID == "" {
		return 0, nil
	}
	return s.repo.RevokeOthers(ctx, userID, currentID)
}

func (s *Service) RevokeByRefreshTokenID(ctx context.Context, refreshTokenID string) error {
	return s.repo.RevokeByRefreshTokenID(ctx, refreshTokenID)
}

func (s *Service) RevokeAllForUser(ctx context.Context, userID string) error {
	return s.repo.RevokeAllForUser(ctx, userID)
}

func (s *Service) GetCurrentSessionIDByHash(ctx context.Context, tokenHash string) (string, error) {
	return s.repo.GetRefreshTokenIDByHash(ctx, tokenHash)
}
