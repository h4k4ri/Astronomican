package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository is the Postgres Store.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ Store = (*Repository)(nil)

func (r *Repository) LoadCA(ctx context.Context) (string, string, bool, error) {
	var certPEM, keyEnc string
	err := r.pool.QueryRow(ctx, `SELECT cert_pem, key_encrypted FROM agent_ca WHERE id = 1`).Scan(&certPEM, &keyEnc)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return certPEM, keyEnc, true, nil
}

func (r *Repository) SaveCA(ctx context.Context, certPEM, keyEncrypted, fingerprint string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO agent_ca (id, cert_pem, key_encrypted, fingerprint) VALUES (1, $1, $2, $3)
		ON CONFLICT (id) DO NOTHING`, certPEM, keyEncrypted, fingerprint)
	return err
}

func (r *Repository) CreateEnrollmentToken(ctx context.Context, t *EnrollmentToken) error {
	return r.pool.QueryRow(ctx, `
		INSERT INTO agent_enrollment_tokens (token_hash, token_prefix, node_id, expires_at, created_by)
		VALUES ($1, $2, $3, $4, NULLIF($5,'')::uuid)
		RETURNING id, created_at`,
		t.TokenHash, t.TokenPrefix, t.NodeID, t.ExpiresAt, t.CreatedBy).Scan(&t.ID, &t.CreatedAt)
}

func (r *Repository) ListEnrollmentTokens(ctx context.Context) ([]EnrollmentToken, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.token_prefix, t.node_id, COALESCE(n.node_name,''), t.expires_at, t.used_at,
		       COALESCE(t.agent_id::text,''), COALESCE(t.created_by::text,''), t.created_at
		FROM agent_enrollment_tokens t LEFT JOIN nodes n ON n.id = t.node_id
		ORDER BY t.created_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EnrollmentToken{}
	for rows.Next() {
		var t EnrollmentToken
		if err := rows.Scan(&t.ID, &t.TokenPrefix, &t.NodeID, &t.NodeName, &t.ExpiresAt, &t.UsedAt, &t.AgentID, &t.CreatedBy, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *Repository) DeleteEnrollmentToken(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM agent_enrollment_tokens WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) PeekEnrollmentToken(ctx context.Context, hash string, now time.Time) (*EnrollmentToken, error) {
	var t EnrollmentToken
	err := r.pool.QueryRow(ctx, `
		SELECT t.id, t.node_id, n.node_name, t.expires_at
		FROM agent_enrollment_tokens t JOIN nodes n ON n.id = t.node_id
		WHERE t.token_hash = $1 AND t.used_at IS NULL AND t.expires_at > $2`, hash, now).
		Scan(&t.ID, &t.NodeID, &t.NodeName, &t.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTokenInvalid
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *Repository) ConsumeEnrollmentToken(ctx context.Context, hash string, now time.Time, agent *Agent) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tokenID, nodeID, createdBy string
	err = tx.QueryRow(ctx, `
		UPDATE agent_enrollment_tokens SET used_at = $2
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2
		RETURNING id, node_id, COALESCE(created_by::text,'')`, hash, now).Scan(&tokenID, &nodeID, &createdBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTokenInvalid
	}
	if err != nil {
		return err
	}
	// A re-enrolled node replaces its previous agent.
	if _, err := tx.Exec(ctx, `UPDATE agents SET revoked = TRUE, revoked_at = $2, status = 'offline', updated_at = $2
		WHERE node_id = $1 AND NOT revoked`, nodeID, now); err != nil {
		return err
	}
	agent.NodeID = nodeID
	agent.CreatedBy = createdBy
	if _, err := tx.Exec(ctx, `
		INSERT INTO agents (id, node_id, hostname, version, cert_serial, cert_not_after, status, created_by, created_at, updated_at,
		                    token_hash, token_created_at, token_delivery)
		VALUES ($1, $2, $3, $4, $5, $6, 'offline', NULLIF($7,'')::uuid, $8, $8, $9, $8, 'enroll')`,
		agent.ID, nodeID, agent.Hostname, agent.Version, agent.CertSerial, agent.CertNotAfter, createdBy, now, agent.TokenHash); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE agent_enrollment_tokens SET agent_id = $2 WHERE id = $1`, tokenID, agent.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const agentColumns = `
	a.id, a.node_id, COALESCE(n.node_name,''), COALESCE(n.proxmox_connection_id::text,''), COALESCE(c.name,''),
	a.hostname, a.version, a.cert_serial, a.cert_not_after, COALESCE(a.prev_cert_serial,''), a.prev_cert_not_after,
	a.status, a.last_seen_at, COALESCE(a.last_ip,''), a.revoked, a.revoked_at, COALESCE(a.created_by::text,''),
	a.created_at, a.updated_at,
	COALESCE(a.token_hash,''), COALESCE(a.prev_token_hash,''), COALESCE(a.token_rotation_id::text,''),
	a.token_created_at, a.token_rotated_at, COALESCE(a.token_delivery,''), a.prev_token_expires_at
	FROM agents a
	LEFT JOIN nodes n ON n.id = a.node_id
	LEFT JOIN proxmox_connections c ON c.id = n.proxmox_connection_id`

func scanAgent(row pgx.Row) (*Agent, error) {
	var a Agent
	err := row.Scan(&a.ID, &a.NodeID, &a.NodeName, &a.ConnectionID, &a.ConnectionName,
		&a.Hostname, &a.Version, &a.CertSerial, &a.CertNotAfter, &a.PrevCertSerial, &a.PrevCertNotAfter,
		&a.Status, &a.LastSeenAt, &a.LastIP, &a.Revoked, &a.RevokedAt, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt,
		&a.TokenHash, &a.PrevTokenHash, &a.TokenRotationID, &a.TokenCreatedAt, &a.TokenRotatedAt, &a.TokenDelivery, &a.PrevTokenExpiresAt)
	if err != nil {
		return nil, err
	}
	a.TokenHash = strings.TrimSpace(a.TokenHash)
	a.PrevTokenHash = strings.TrimSpace(a.PrevTokenHash)
	return &a, nil
}

func (r *Repository) GetAgent(ctx context.Context, id string) (*Agent, error) {
	a, err := scanAgent(r.pool.QueryRow(ctx, `SELECT `+agentColumns+` WHERE a.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

func (r *Repository) ListAgents(ctx context.Context) ([]Agent, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+agentColumns+` ORDER BY a.revoked, n.node_name, a.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Agent{}
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *Repository) ActiveAgentForNode(ctx context.Context, connectionID, nodeName string) (*Agent, error) {
	a, err := scanAgent(r.pool.QueryRow(ctx, `SELECT `+agentColumns+`
		WHERE n.proxmox_connection_id = $1 AND n.node_name = $2 AND NOT a.revoked`, connectionID, nodeName))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

func (r *Repository) RotateAgentCert(ctx context.Context, id, serial string, notAfter time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE agents SET prev_cert_serial = cert_serial, prev_cert_not_after = cert_not_after,
		       cert_serial = $2, cert_not_after = $3, updated_at = NOW()
		WHERE id = $1 AND NOT revoked`, id, serial, notAfter)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAgentRevoked
	}
	return nil
}

func (r *Repository) SetAgentSeen(ctx context.Context, id, status, hostname, version, ip string, at time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE agents SET status = $2,
		       hostname = COALESCE(NULLIF($3,''), hostname),
		       version = COALESCE(NULLIF($4,''), version),
		       last_ip = COALESCE(NULLIF($5,''), last_ip),
		       last_seen_at = $6, updated_at = $6
		WHERE id = $1`, id, status, hostname, version, ip, at)
	return err
}

func (r *Repository) MarkAllOffline(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `UPDATE agents SET status = 'offline' WHERE status <> 'offline'`)
	return err
}

func (r *Repository) RevokeAgent(ctx context.Context, id, byUser string, at time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE agents SET revoked = TRUE, revoked_at = $2, revoked_by = NULLIF($3,'')::uuid, status = 'offline', updated_at = $2,
		       token_hash = NULL, prev_token_hash = NULL, prev_token_expires_at = NULL, token_rotation_id = NULL
		WHERE id = $1 AND NOT revoked`, id, at, byUser)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if _, err := r.GetAgent(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) RotateAgentToken(ctx context.Context, id, newHash string, prevExpires *time.Time, delivery, rotationID, byUser string, at time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE agents SET
		       prev_token_hash = CASE WHEN $3::timestamp IS NULL THEN NULL ELSE token_hash END,
		       prev_token_expires_at = $3,
		       token_hash = $2, token_rotated_at = $6, token_rotated_by = NULLIF($5,'')::uuid,
		       token_delivery = $4, token_rotation_id = NULLIF($7,'')::uuid, updated_at = $6
		WHERE id = $1 AND NOT revoked`, id, newHash, prevExpires, delivery, byUser, at, rotationID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAgentRevoked
	}
	return nil
}

func (r *Repository) AckAgentToken(ctx context.Context, id, rotationID string, at time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE agents SET prev_token_hash = NULL, prev_token_expires_at = NULL, token_delivery = 'stream_acked', updated_at = $3
		WHERE id = $1 AND token_rotation_id = $2::uuid AND token_delivery = 'stream_pending' AND NOT revoked`, id, rotationID, at)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) DeleteAgent(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM agents WHERE id = $1 AND revoked`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("only revoked agents can be deleted: %w", ErrNotFound)
	}
	return nil
}

func (r *Repository) CreateAgentJob(ctx context.Context, j *AgentJob) error {
	params, _ := json.Marshal(j.Params)
	return r.pool.QueryRow(ctx, `
		INSERT INTO agent_jobs (agent_id, type, status, cloudinit_job_id, params, created_by, message)
		VALUES ($1, $2, $3, NULLIF($4,'')::uuid, $5, NULLIF($6,'')::uuid, NULLIF($7,''))
		RETURNING id, created_at`,
		j.AgentID, j.Type, j.Status, j.CloudInitJobID, params, j.CreatedBy, j.Message).Scan(&j.ID, &j.CreatedAt)
}

func (r *Repository) UpdateAgentJob(ctx context.Context, j *AgentJob) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE agent_jobs SET status = $2, stage = NULLIF($3,''), progress = $4, message = NULLIF($5,''),
		       error_message = NULLIF($6,''), upid = NULLIF($7,''), started_at = $8, finished_at = $9
		WHERE id = $1`,
		j.ID, j.Status, j.Stage, j.Progress, j.Message, j.ErrorMessage, j.UPID, j.StartedAt, j.FinishedAt)
	return err
}

func (r *Repository) ListAgentJobs(ctx context.Context, agentID string, limit int) ([]AgentJob, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT j.id, j.agent_id, COALESCE(n.node_name,''), j.type, j.status, COALESCE(j.stage,''), j.progress,
		       COALESCE(j.message,''), COALESCE(j.error_message,''), COALESCE(j.upid,''),
		       COALESCE(j.cloudinit_job_id::text,''), j.params, COALESCE(j.created_by::text,''),
		       j.created_at, j.started_at, j.finished_at
		FROM agent_jobs j
		LEFT JOIN agents a ON a.id = j.agent_id
		LEFT JOIN nodes n ON n.id = a.node_id
		WHERE ($1 = '' OR j.agent_id::text = $1)
		ORDER BY j.created_at DESC LIMIT $2`, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentJob{}
	for rows.Next() {
		var j AgentJob
		var params []byte
		if err := rows.Scan(&j.ID, &j.AgentID, &j.NodeName, &j.Type, &j.Status, &j.Stage, &j.Progress,
			&j.Message, &j.ErrorMessage, &j.UPID, &j.CloudInitJobID, &params, &j.CreatedBy,
			&j.CreatedAt, &j.StartedAt, &j.FinishedAt); err != nil {
			return nil, err
		}
		if len(params) > 0 {
			_ = json.Unmarshal(params, &j.Params)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (r *Repository) FailInterruptedJobs(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE agent_jobs SET status = 'failed', error_message = 'interrupted by a Astronomican restart', finished_at = NOW()
		WHERE status IN ('pending','running')`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
