package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MCPPermission is the Astronomican permission a token owner must hold.
const MCPPermission = "mcp.read"

const tokenPrefix = "pxh_mcp_"

var (
	ErrTokenInvalid       = errors.New("invalid, expired or revoked token")
	ErrConnectionNotFound = errors.New("connection not found or not enabled for MCP")
)

// Connection is a Proxmox connection exposed to MCP, with its dedicated
// read-only credentials already decrypted.
type Connection struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	APIURL      string `json:"api_url"`
	Fingerprint string `json:"-"`
	TokenID     string `json:"-"`
	TokenSecret string `json:"-"`
}

// Identity is the authenticated owner of an MCP token.
type Identity struct {
	TokenID   string
	UserID    string
	Email     string
	ExpiresAt time.Time
}

type AuditEntry struct {
	TokenID      string
	UserID       string
	Tool         string
	ConnectionID string
	Arguments    any
	Success      bool
	Error        string
	Duration     time.Duration
	ClientIP     string
}

// Store is the MCP server's database access. Apart from the audit log and
// token bookkeeping it only reads.
type Store struct {
	pool *pgxpool.Pool
	enc  *security.Encryption
}

func NewStore(pool *pgxpool.Pool, enc *security.Encryption) *Store {
	return &Store{pool: pool, enc: enc}
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// VerifyToken resolves a bearer token to its owner. The token must exist, be
// unexpired and unrevoked, belong to an active user, and that user must hold
// mcp.read right now (checked on every request, so revoking the permission or
// deactivating the user takes effect immediately).
func (s *Store) VerifyToken(ctx context.Context, token string) (*Identity, error) {
	if !strings.HasPrefix(token, tokenPrefix) {
		return nil, ErrTokenInvalid
	}
	var id Identity
	err := s.pool.QueryRow(ctx, `
		SELECT t.id, t.user_id, u.email, t.expires_at
		FROM mcp_tokens t
		JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = $1
		  AND t.revoked_at IS NULL
		  AND t.expires_at > NOW()
		  AND u.is_active = TRUE
		  AND EXISTS (
		      SELECT 1 FROM user_roles ur
		      JOIN role_permissions rp ON rp.role_id = ur.role_id
		      JOIN permissions p ON p.id = rp.permission_id
		      WHERE ur.user_id = u.id AND p.name = $2
		  )`, hashToken(token), MCPPermission).Scan(&id.TokenID, &id.UserID, &id.Email, &id.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("verify token: %w", err)
	}

	// Best-effort usage tracking, at most once a minute per token.
	_, _ = s.pool.Exec(ctx, `
		UPDATE mcp_tokens SET last_used_at = NOW()
		WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < NOW() - INTERVAL '1 minute')`, id.TokenID)

	return &id, nil
}

const connectionColumns = `id, name, api_url, COALESCE(fingerprint, ''), mcp_token_id, mcp_token_secret_encrypted`

const connectionFilter = `is_active = TRUE AND mcp_enabled = TRUE
	AND mcp_token_id IS NOT NULL AND mcp_token_id <> ''
	AND mcp_token_secret_encrypted IS NOT NULL AND mcp_token_secret_encrypted <> ''`

func (s *Store) ListConnections(ctx context.Context) ([]Connection, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+connectionColumns+` FROM proxmox_connections WHERE `+connectionFilter+` ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list connections: %w", err)
	}
	defer rows.Close()

	out := []Connection{}
	for rows.Next() {
		var c Connection
		var secretEnc string
		if err := rows.Scan(&c.ID, &c.Name, &c.APIURL, &c.Fingerprint, &c.TokenID, &secretEnc); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetConnection(ctx context.Context, id string) (*Connection, error) {
	var c Connection
	var secretEnc string
	err := s.pool.QueryRow(ctx, `SELECT `+connectionColumns+` FROM proxmox_connections WHERE id = $1 AND `+connectionFilter, id).
		Scan(&c.ID, &c.Name, &c.APIURL, &c.Fingerprint, &c.TokenID, &secretEnc)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConnectionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get connection: %w", err)
	}
	secret, err := s.enc.Decrypt(secretEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt mcp token secret: %w", err)
	}
	c.TokenSecret = secret
	return &c, nil
}

func (s *Store) RecordAudit(ctx context.Context, e AuditEntry) error {
	var args []byte
	if e.Arguments != nil {
		args, _ = json.Marshal(e.Arguments)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO mcp_audit_log (token_id, user_id, tool, connection_id, arguments, success, error, duration_ms, client_ip)
		VALUES (NULLIF($1, '')::uuid, NULLIF($2, '')::uuid, $3, NULLIF($4, '')::uuid, $5, $6, NULLIF($7, ''), $8, NULLIF($9, ''))`,
		e.TokenID, e.UserID, e.Tool, e.ConnectionID, args, e.Success, e.Error, int(e.Duration.Milliseconds()), e.ClientIP)
	return err
}

// --- Administration (CLI only; never exposed over MCP) ---

type TokenInfo struct {
	ID         string     `json:"id"`
	Email      string     `json:"email"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// CreateToken issues a token for the user with the given email and returns
// the plaintext, which is shown once and never stored.
func (s *Store) CreateToken(ctx context.Context, email, name string, ttl time.Duration) (string, *TokenInfo, error) {
	if ttl <= 0 || ttl > 365*24*time.Hour {
		return "", nil, errors.New("ttl must be between 1s and 365 days")
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	token := tokenPrefix + base64.RawURLEncoding.EncodeToString(buf)

	info := TokenInfo{Email: email, Name: name}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO mcp_tokens (user_id, name, token_hash, expires_at)
		SELECT id, $2, $3, NOW() + $4::interval FROM users WHERE email = $1 AND is_active = TRUE
		RETURNING id, created_at, expires_at`,
		email, name, hashToken(token), fmt.Sprintf("%d seconds", int64(ttl.Seconds()))).
		Scan(&info.ID, &info.CreatedAt, &info.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, fmt.Errorf("no active user with email %q", email)
	}
	if err != nil {
		return "", nil, err
	}
	return token, &info, nil
}

func (s *Store) ListTokens(ctx context.Context) ([]TokenInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, u.email, t.name, t.created_at, t.expires_at, t.revoked_at, t.last_used_at
		FROM mcp_tokens t JOIN users u ON u.id = t.user_id
		ORDER BY t.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TokenInfo
	for rows.Next() {
		var t TokenInfo
		if err := rows.Scan(&t.ID, &t.Email, &t.Name, &t.CreatedAt, &t.ExpiresAt, &t.RevokedAt, &t.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) RevokeToken(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE mcp_tokens SET revoked_at = NOW() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("token not found or already revoked")
	}
	return nil
}

// EnableConnection stores the dedicated read-only PVE token for a connection
// and exposes it to MCP.
func (s *Store) EnableConnection(ctx context.Context, connectionID, tokenID, tokenSecret string) error {
	enc, err := s.enc.Encrypt(tokenSecret)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE proxmox_connections
		SET mcp_enabled = TRUE, mcp_token_id = $2, mcp_token_secret_encrypted = $3, updated_at = NOW()
		WHERE id = $1`, connectionID, tokenID, enc)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("connection not found")
	}
	return nil
}

func (s *Store) DisableConnection(ctx context.Context, connectionID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE proxmox_connections
		SET mcp_enabled = FALSE, mcp_token_id = NULL, mcp_token_secret_encrypted = NULL, updated_at = NOW()
		WHERE id = $1`, connectionID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("connection not found")
	}
	return nil
}

// --- Administration from the Astronomican UI ---

// TokenFilter limits listings to one user's tokens when UserID is set.
type TokenFilter struct{ UserID string }

func (s *Store) ListTokensFiltered(ctx context.Context, f TokenFilter) ([]TokenInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, u.email, t.name, t.created_at, t.expires_at, t.revoked_at, t.last_used_at
		FROM mcp_tokens t JOIN users u ON u.id = t.user_id
		WHERE ($1 = '' OR t.user_id::text = $1)
		ORDER BY t.created_at DESC`, f.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TokenInfo{}
	for rows.Next() {
		var t TokenInfo
		if err := rows.Scan(&t.ID, &t.Email, &t.Name, &t.CreatedAt, &t.ExpiresAt, &t.RevokedAt, &t.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateTokenForUser issues a token for a user id (the caller themself).
func (s *Store) CreateTokenForUser(ctx context.Context, userID, name string, ttl time.Duration) (string, *TokenInfo, error) {
	var email string
	if err := s.pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1 AND is_active = TRUE`, userID).Scan(&email); err != nil {
		return "", nil, fmt.Errorf("user not found")
	}
	return s.CreateToken(ctx, email, name, ttl)
}

// RevokeTokenOwnedBy revokes a token only if it belongs to userID ("" = any).
func (s *Store) RevokeTokenOwnedBy(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE mcp_tokens SET revoked_at = NOW()
		WHERE id = $1 AND revoked_at IS NULL AND ($2 = '' OR user_id::text = $2)`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("token not found or already revoked")
	}
	return nil
}

// ConnectionStatus is a connection as seen by MCP administration.
type ConnectionStatus struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	APIURL     string `json:"api_url"`
	HasPin     bool   `json:"has_fingerprint"`
	MCPEnabled bool   `json:"mcp_enabled"`
	MCPTokenID string `json:"mcp_token_id,omitempty"`
}

func (s *Store) ListConnectionStatus(ctx context.Context) ([]ConnectionStatus, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, api_url, COALESCE(fingerprint,'') <> '', mcp_enabled, COALESCE(mcp_token_id,'')
		FROM proxmox_connections WHERE is_active = TRUE ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConnectionStatus{}
	for rows.Next() {
		var c ConnectionStatus
		if err := rows.Scan(&c.ID, &c.Name, &c.APIURL, &c.HasPin, &c.MCPEnabled, &c.MCPTokenID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ConnectionEndpoint returns what is needed to test a candidate MCP token.
func (s *Store) ConnectionEndpoint(ctx context.Context, id string) (apiURL, fingerprint string, err error) {
	err = s.pool.QueryRow(ctx, `SELECT api_url, COALESCE(fingerprint,'') FROM proxmox_connections WHERE id = $1 AND is_active = TRUE`, id).
		Scan(&apiURL, &fingerprint)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrConnectionNotFound
	}
	return apiURL, fingerprint, err
}

type AuditRow struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email,omitempty"`
	Tool         string    `json:"tool"`
	ConnectionID string    `json:"connection_id,omitempty"`
	Arguments    any       `json:"arguments,omitempty"`
	Success      bool      `json:"success"`
	Error        string    `json:"error,omitempty"`
	DurationMS   int       `json:"duration_ms"`
	ClientIP     string    `json:"client_ip,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

func (s *Store) ListAudit(ctx context.Context, limit, offset int) ([]AuditRow, int, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM mcp_audit_log`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, COALESCE(u.email,''), a.tool, COALESCE(a.connection_id::text,''), a.arguments, a.success,
		       COALESCE(a.error,''), a.duration_ms, COALESCE(a.client_ip,''), a.created_at
		FROM mcp_audit_log a LEFT JOIN users u ON u.id = a.user_id
		ORDER BY a.id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []AuditRow{}
	for rows.Next() {
		var r AuditRow
		var args []byte
		if err := rows.Scan(&r.ID, &r.Email, &r.Tool, &r.ConnectionID, &args, &r.Success, &r.Error, &r.DurationMS, &r.ClientIP, &r.CreatedAt); err != nil {
			return nil, 0, err
		}
		if len(args) > 0 {
			_ = json.Unmarshal(args, &r.Arguments)
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}
