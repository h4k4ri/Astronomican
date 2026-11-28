package sessions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, in CreateSessionInput) error {
	query := `
		INSERT INTO user_sessions (
			id, user_id, refresh_token_id, ip_address, user_agent,
			device, os, browser, created_at, last_used_at, expires_at
		) VALUES ($1, $2, $3, $4::inet, $5, $6, $7, $8, $9, $10, $11)
	`
	var ip, ua, dev, os, br interface{}
	if in.IPAddress != "" {
		ip = in.IPAddress
	}
	if in.UserAgent != "" {
		ua = in.UserAgent
	}
	if in.Device != "" {
		dev = in.Device
	}
	if in.OS != "" {
		os = in.OS
	}
	if in.Browser != "" {
		br = in.Browser
	}
	now := time.Now()
	_, err := r.pool.Exec(ctx, query,
		in.RefreshTokenID, in.UserID, in.RefreshTokenID,
		ip, ua, dev, os, br, now, now, in.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create user session: %w", err)
	}
	return nil
}

func (r *Repository) RevokeOldestByUserAndIP(ctx context.Context, userID, ipAddress, keepSessionID string, maxSessions int) (int64, error) {
	if maxSessions < 1 || ipAddress == "" {
		return 0, nil
	}

	keepOtherSessions := maxSessions - 1
	if keepOtherSessions < 0 {
		keepOtherSessions = 0
	}

	query := `
		WITH sessions_to_revoke AS (
			SELECT id
			FROM user_sessions
			WHERE user_id = $1
			  AND ip_address = $2::inet
			  AND revoked_at IS NULL
			  AND expires_at > NOW()
			  AND id <> $3
			ORDER BY last_used_at DESC, created_at DESC
			OFFSET $4
		)
		UPDATE user_sessions
		SET revoked_at = NOW()
		WHERE id IN (SELECT id FROM sessions_to_revoke)
	`

	res, err := r.pool.Exec(ctx, query, userID, ipAddress, keepSessionID, keepOtherSessions)
	if err != nil {
		return 0, fmt.Errorf("failed to revoke excess sessions: %w", err)
	}
	return res.RowsAffected(), nil
}

func (r *Repository) GetByRefreshTokenID(ctx context.Context, refreshTokenID string) (*Session, error) {
	query := `
		SELECT id, user_id, refresh_token_id, host(ip_address), user_agent,
		       device, os, browser, created_at, last_used_at, revoked_at, expires_at
		FROM user_sessions
		WHERE refresh_token_id = $1
	`
	s := &Session{}
	err := r.pool.QueryRow(ctx, query, refreshTokenID).Scan(
		&s.ID, &s.UserID, &s.RefreshTokenID,
		&s.IPAddress, &s.UserAgent, &s.Device, &s.OS, &s.Browser,
		&s.CreatedAt, &s.LastUsedAt, &s.RevokedAt, &s.ExpiresAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get session: %w", err)
	}
	return s, nil
}

func (r *Repository) GetRefreshTokenIDByHash(ctx context.Context, tokenHash string) (string, error) {
	query := `SELECT id FROM refresh_tokens WHERE token_hash = $1 AND expires_at > NOW()`
	var id string
	err := r.pool.QueryRow(ctx, query, tokenHash).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("failed to lookup refresh token: %w", err)
	}
	return id, nil
}

func (r *Repository) ListActiveByUser(ctx context.Context, userID string) ([]Session, error) {
	query := `
		SELECT id, user_id, refresh_token_id, host(ip_address), user_agent,
		       device, os, browser, created_at, last_used_at, revoked_at, expires_at
		FROM user_sessions
		WHERE user_id = $1
		  AND revoked_at IS NULL
		  AND expires_at > NOW()
		ORDER BY last_used_at DESC
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}
	defer rows.Close()

	out := make([]Session, 0)
	for rows.Next() {
		s := Session{}
		if err := rows.Scan(
			&s.ID, &s.UserID, &s.RefreshTokenID,
			&s.IPAddress, &s.UserAgent, &s.Device, &s.OS, &s.Browser,
			&s.CreatedAt, &s.LastUsedAt, &s.RevokedAt, &s.ExpiresAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan session: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) Revoke(ctx context.Context, sessionID, userID string) error {
	query := `
		UPDATE user_sessions
		SET revoked_at = NOW()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL
	`
	res, err := r.pool.Exec(ctx, query, sessionID, userID)
	if err != nil {
		return fmt.Errorf("failed to revoke session: %w", err)
	}
	if res.RowsAffected() == 0 {
		return errors.New("session not found or already revoked")
	}
	return nil
}

func (r *Repository) RevokeOthers(ctx context.Context, userID, currentSessionID string) (int64, error) {
	query := `
		UPDATE user_sessions
		SET revoked_at = NOW()
		WHERE user_id = $1
		  AND id <> $2
		  AND revoked_at IS NULL
	`
	res, err := r.pool.Exec(ctx, query, userID, currentSessionID)
	if err != nil {
		return 0, fmt.Errorf("failed to revoke other sessions: %w", err)
	}
	return res.RowsAffected(), nil
}

func (r *Repository) Touch(ctx context.Context, refreshTokenID string) error {
	query := `UPDATE user_sessions SET last_used_at = NOW() WHERE refresh_token_id = $1`
	_, err := r.pool.Exec(ctx, query, refreshTokenID)
	if err != nil {
		return fmt.Errorf("failed to touch session: %w", err)
	}
	return nil
}

func (r *Repository) RevokeByRefreshTokenID(ctx context.Context, refreshTokenID string) error {
	query := `
		UPDATE user_sessions
		SET revoked_at = NOW()
		WHERE refresh_token_id = $1 AND revoked_at IS NULL
	`
	_, err := r.pool.Exec(ctx, query, refreshTokenID)
	if err != nil {
		return fmt.Errorf("failed to revoke session by refresh token: %w", err)
	}
	return nil
}

func (r *Repository) RevokeAllForUser(ctx context.Context, userID string) error {
	query := `UPDATE user_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`
	_, err := r.pool.Exec(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("failed to revoke all sessions: %w", err)
	}
	return nil
}
