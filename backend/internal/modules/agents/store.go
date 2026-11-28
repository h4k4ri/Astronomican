package agents

import (
	"context"
	"time"
)

// Store is the persistence the agents service needs. Repository implements
// it on Postgres; tests use an in-memory implementation.
type Store interface {
	LoadCA(ctx context.Context) (certPEM, keyEncrypted string, found bool, err error)
	// SaveCA stores the CA unless one already exists (another replica won).
	SaveCA(ctx context.Context, certPEM, keyEncrypted, fingerprint string) error

	CreateEnrollmentToken(ctx context.Context, t *EnrollmentToken) error
	ListEnrollmentTokens(ctx context.Context) ([]EnrollmentToken, error)
	DeleteEnrollmentToken(ctx context.Context, id string) error
	// PeekEnrollmentToken returns the token if it is unused and not expired.
	PeekEnrollmentToken(ctx context.Context, hash string, now time.Time) (*EnrollmentToken, error)
	// ConsumeEnrollmentToken atomically marks the token used, revokes any
	// active agent of the same node and inserts agent (NodeID taken from the
	// token). Returns ErrTokenInvalid when the token cannot be used.
	ConsumeEnrollmentToken(ctx context.Context, hash string, now time.Time, agent *Agent) error

	GetAgent(ctx context.Context, id string) (*Agent, error)
	ListAgents(ctx context.Context) ([]Agent, error)
	ActiveAgentForNode(ctx context.Context, connectionID, nodeName string) (*Agent, error)
	RotateAgentCert(ctx context.Context, id, serial string, notAfter time.Time) error
	SetAgentSeen(ctx context.Context, id, status, hostname, version, ip string, at time.Time) error
	MarkAllOffline(ctx context.Context) error
	// RevokeAgent also invalidates the agent's tokens.
	RevokeAgent(ctx context.Context, id, byUser string, at time.Time) error
	// RotateAgentToken makes newHash the current token. With prevExpires set
	// the old token stays valid until then; nil drops it immediately.
	RotateAgentToken(ctx context.Context, id, newHash string, prevExpires *time.Time, delivery, rotationID, byUser string, at time.Time) error
	// AckAgentToken records that the agent stored the token of rotationID and
	// drops the previous token. Returns false when the rotation is not pending.
	AckAgentToken(ctx context.Context, id, rotationID string, at time.Time) (bool, error)
	DeleteAgent(ctx context.Context, id string) error

	CreateAgentJob(ctx context.Context, j *AgentJob) error
	UpdateAgentJob(ctx context.Context, j *AgentJob) error
	ListAgentJobs(ctx context.Context, agentID string, limit int) ([]AgentJob, error)
	// FailInterruptedJobs closes jobs a previous process left running.
	FailInterruptedJobs(ctx context.Context) (int64, error)
}
