// Package agents manages Astronomican node agents: the internal agent CA,
// one-time enrollment tokens, the mTLS gRPC endpoint the agents dial into,
// and the jobs dispatched to them.
package agents

import (
	"errors"
	"time"
)

type Agent struct {
	ID               string     `json:"id"`
	NodeID           string     `json:"node_id"`
	NodeName         string     `json:"node_name"`
	ConnectionID     string     `json:"connection_id"`
	ConnectionName   string     `json:"connection_name,omitempty"`
	Hostname         string     `json:"hostname"`
	Version          string     `json:"version"`
	CertSerial       string     `json:"cert_serial"`
	CertNotAfter     time.Time  `json:"cert_not_after"`
	PrevCertSerial   string     `json:"-"`
	PrevCertNotAfter *time.Time `json:"-"`
	Status           string     `json:"status"` // online | offline (stored)
	Online           bool       `json:"online"` // live: has a connected stream
	LastSeenAt       *time.Time `json:"last_seen_at,omitempty"`
	LastIP           string     `json:"last_ip,omitempty"`
	Revoked          bool       `json:"revoked"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	CreatedBy        string     `json:"created_by,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`

	// Agent token (bearer, checked with the certificate). Hashes never leave
	// the server.
	TokenHash          string     `json:"-"`
	PrevTokenHash      string     `json:"-"`
	TokenRotationID    string     `json:"-"`
	HasToken           bool       `json:"has_token"`
	TokenCreatedAt     *time.Time `json:"token_created_at,omitempty"`
	TokenRotatedAt     *time.Time `json:"token_rotated_at,omitempty"`
	TokenDelivery      string     `json:"token_delivery,omitempty"`
	PrevTokenExpiresAt *time.Time `json:"token_grace_until,omitempty"`
	// TokenGraceActive: the previous token is still accepted.
	TokenGraceActive bool `json:"token_grace_active"`
}

type EnrollmentToken struct {
	ID          string     `json:"id"`
	TokenHash   string     `json:"-"`
	TokenPrefix string     `json:"token_prefix"`
	NodeID      string     `json:"node_id"`
	NodeName    string     `json:"node_name,omitempty"`
	ExpiresAt   time.Time  `json:"expires_at"`
	UsedAt      *time.Time `json:"used_at,omitempty"`
	AgentID     string     `json:"agent_id,omitempty"`
	CreatedBy   string     `json:"created_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type AgentJob struct {
	ID             string     `json:"id"`
	AgentID        string     `json:"agent_id"`
	NodeName       string     `json:"node_name,omitempty"`
	Type           string     `json:"type"`
	Status         string     `json:"status"` // pending | running | completed | failed
	Stage          string     `json:"stage,omitempty"`
	Progress       int        `json:"progress"`
	Message        string     `json:"message,omitempty"`
	ErrorMessage   string     `json:"error_message,omitempty"`
	UPID           string     `json:"upid,omitempty"`
	CloudInitJobID string     `json:"cloudinit_job_id,omitempty"`
	Params         any        `json:"params,omitempty"`
	CreatedBy      string     `json:"created_by,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

type CreateEnrollmentTokenRequest struct {
	NodeID string `json:"node_id"`
	// Lifetime in minutes (default 60, max 1440).
	TTLMinutes int `json:"ttl_minutes,omitempty"`
}

type CreateEnrollmentTokenResponse struct {
	Token          string           `json:"token"` // shown once
	Enrollment     *EnrollmentToken `json:"enrollment"`
	Server         string           `json:"server"`
	CAFingerprint  string           `json:"ca_fingerprint"`
	InstallCommand string           `json:"install_command"`
	EnrollCommand  string           `json:"enroll_command"`
}

type CAInfo struct {
	Fingerprint string    `json:"fingerprint"`
	NotAfter    time.Time `json:"not_after"`
	Server      string    `json:"server"`
}

type RotateTokenRequest struct {
	// Minutes the previous token stays valid (default AGENT_TOKEN_GRACE_MINUTES).
	GraceMinutes int `json:"grace_minutes,omitempty"`
	// Deliver the new token over the agent's stream when it is online
	// (default true). The old token is then kept until the agent acknowledges.
	Deliver *bool `json:"deliver,omitempty"`
}

type RotateTokenResponse struct {
	Token string `json:"token"` // shown once
	// Delivery: "stream_pending" (pushed to the online agent, awaiting its
	// acknowledgement) or "manual" (operator must update the file).
	Delivery      string     `json:"delivery"`
	GraceUntil    *time.Time `json:"grace_until,omitempty"`
	TokenFile     string     `json:"token_file"`
	UpdateCommand string     `json:"update_command"`
}

type DownloadImageRequest struct {
	URL      string `json:"url"`
	Checksum string `json:"checksum,omitempty"`
	FileName string `json:"file_name,omitempty"`
}

var (
	ErrNotFound          = errors.New("agent not found")
	ErrTokenInvalid      = errors.New("enrollment token is invalid, expired or already used")
	ErrAgentOffline      = errors.New("agent is not connected")
	ErrAgentRevoked      = errors.New("agent is revoked")
	ErrAgentDisconnected = errors.New("agent disconnected before the job finished")
)
