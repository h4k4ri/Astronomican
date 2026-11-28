package sessions

import "time"

type Session struct {
	ID             string     `json:"id"`
	UserID         string     `json:"user_id"`
	RefreshTokenID string     `json:"refresh_token_id"`
	IPAddress      *string    `json:"ip_address,omitempty"`
	UserAgent      *string    `json:"user_agent,omitempty"`
	Device         *string    `json:"device,omitempty"`
	OS             *string    `json:"os,omitempty"`
	Browser        *string    `json:"browser,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	LastUsedAt     time.Time  `json:"last_used_at"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
	ExpiresAt      time.Time  `json:"expires_at"`
	IsCurrent      bool       `json:"is_current"`
}

type CreateSessionInput struct {
	UserID         string
	RefreshTokenID string
	IPAddress      string
	UserAgent      string
	Device         string
	OS             string
	Browser        string
	ExpiresAt      time.Time
}
