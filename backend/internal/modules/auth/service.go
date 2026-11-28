package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/h4k4ri/astronomican/backend/internal/modules/sessions"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
)

type Service struct {
	repo            *Repository
	sessionsService *sessions.Service
	jwtSecret       []byte
}

func NewService(repo *Repository, sessionsService *sessions.Service, jwtSecret string) *Service {
	return &Service{
		repo:            repo,
		sessionsService: sessionsService,
		jwtSecret:       []byte(jwtSecret),
	}
}

type Claims struct {
	UserID string   `json:"user_id"`
	Email  string   `json:"email"`
	Roles  []string `json:"roles"`
	jwt.RegisteredClaims
}

func (c *Claims) GetUserID() string { return c.UserID }

func (s *Service) Login(ctx context.Context, email, password, ipAddress, userAgent string) (accessToken string, refreshToken string, user *User, permissions []string, err error) {
	user, err = s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		return "", "", nil, nil, errors.New("invalid credentials")
	}

	if !s.repo.ValidatePassword(user, password) {
		return "", "", nil, nil, errors.New("invalid credentials")
	}

	roles, err := s.repo.GetUserRoles(ctx, user.ID)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to get user roles: %w", err)
	}
	user.Roles = roles

	permissions, err = s.repo.GetUserPermissions(ctx, user.ID)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to get user permissions: %w", err)
	}

	accessToken, err = s.generateAccessToken(user, 2*time.Hour)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	refreshToken, refreshHash, err := s.generateRefreshToken()
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}

	expiresAt := time.Now().Add(7 * 24 * time.Hour)
	refreshTokenID := uuid.NewString()
	err = s.repo.CreateRefreshToken(ctx, refreshTokenID, user.ID, refreshHash, expiresAt)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to store refresh token: %w", err)
	}

	if s.sessionsService != nil {
		if err := s.sessionsService.RegisterLogin(ctx, user.ID, refreshTokenID, ipAddress, userAgent, expiresAt); err != nil {
			return "", "", nil, nil, fmt.Errorf("failed to register session: %w", err)
		}
		if err := s.sessionsService.EnforceMaxSessionsPerIP(ctx, user.ID, ipAddress, refreshTokenID); err != nil {
			return "", "", nil, nil, fmt.Errorf("failed to enforce session limit: %w", err)
		}
	}

	return accessToken, refreshToken, user, permissions, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken, ipAddress, userAgent string) (accessToken string, newRefreshToken string, user *User, permissions []string, err error) {
	tokenHash := hashToken(refreshToken)

	storedToken, err := s.repo.GetRefreshToken(ctx, tokenHash)
	if err != nil {
		return "", "", nil, nil, errors.New("invalid or expired refresh token")
	}

	oldSessionID := storedToken.ID

	err = s.repo.DeleteRefreshToken(ctx, tokenHash)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to invalidate old refresh token: %w", err)
	}

	if s.sessionsService != nil {
		s.logSessionErr("revoke rotated session", s.sessionsService.RevokeByRefreshTokenID(ctx, oldSessionID))
	}

	user, err = s.repo.GetUserByID(ctx, storedToken.UserID)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("user not found: %w", err)
	}

	roles, err := s.repo.GetUserRoles(ctx, user.ID)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to get user roles: %w", err)
	}
	user.Roles = roles

	permissions, err = s.repo.GetUserPermissions(ctx, user.ID)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to get user permissions: %w", err)
	}

	accessToken, err = s.generateAccessToken(user, 2*time.Hour)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	newRefreshToken, newRefreshHash, err := s.generateRefreshToken()
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}

	expiresAt := time.Now().Add(7 * 24 * time.Hour)
	newSessionID := uuid.NewString()
	err = s.repo.CreateRefreshToken(ctx, newSessionID, user.ID, newRefreshHash, expiresAt)
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("failed to store refresh token: %w", err)
	}

	if s.sessionsService != nil {
		if err := s.sessionsService.RegisterLogin(ctx, user.ID, newSessionID, ipAddress, userAgent, expiresAt); err != nil {
			return "", "", nil, nil, fmt.Errorf("failed to register new session: %w", err)
		}
		if err := s.sessionsService.EnforceMaxSessionsPerIP(ctx, user.ID, ipAddress, newSessionID); err != nil {
			return "", "", nil, nil, fmt.Errorf("failed to enforce session limit: %w", err)
		}
	}

	return accessToken, newRefreshToken, user, permissions, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	tokenHash := hashToken(refreshToken)
	stored, _ := s.repo.GetRefreshToken(ctx, tokenHash)
	if err := s.repo.DeleteRefreshToken(ctx, tokenHash); err != nil {
		return err
	}
	if s.sessionsService != nil && stored != nil {
		s.logSessionErr("revoke session on logout", s.sessionsService.RevokeByRefreshTokenID(ctx, stored.ID))
	}
	return nil
}

func (s *Service) LogoutAll(ctx context.Context, userID string) error {
	if err := s.repo.DeleteUserRefreshTokens(ctx, userID); err != nil {
		return err
	}
	if s.sessionsService != nil {
		s.logSessionErr("revoke all sessions", s.sessionsService.RevokeAllForUser(ctx, userID))
	}
	return nil
}

func (s *Service) GetMe(ctx context.Context, userID string) (*User, []string, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("user not found: %w", err)
	}

	roles, err := s.repo.GetUserRoles(ctx, user.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get user roles: %w", err)
	}
	user.Roles = roles

	permissions, err := s.repo.GetUserPermissions(ctx, user.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get user permissions: %w", err)
	}

	return user, permissions, nil
}

func (s *Service) ValidateAccessToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return s.jwtSecret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}

// IsUserActive reports whether the account behind an access token still
// exists and is active, so deactivation takes effect on the next request
// instead of when the token expires.
func (s *Service) IsUserActive(ctx context.Context, userID string) (bool, error) {
	return s.repo.IsUserActive(ctx, userID)
}

// logSessionErr reports a session row that could not be updated. The refresh
// token is already gone, so access is revoked either way; only the Sessions
// screen would be left showing a session that no longer exists.
func (s *Service) logSessionErr(what string, err error) {
	if err != nil {
		logger.Warn("auth: %s: %v", what, err)
	}
}

func (s *Service) generateAccessToken(user *User, duration time.Duration) (string, error) {
	claims := &Claims{
		UserID: user.ID,
		Email:  user.Email,
		Roles:  user.Roles,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(duration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.jwtSecret)
}

func (s *Service) generateRefreshToken() (token string, hash string, err error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", "", fmt.Errorf("failed to generate random bytes: %w", err)
	}
	token = hex.EncodeToString(tokenBytes)
	hash = hashToken(token)
	return token, hash, nil
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}
