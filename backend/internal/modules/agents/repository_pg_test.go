package agents

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestRepositoryPostgres runs the Store contract against a real database with
// the migrations applied. Opt-in: AGENTS_TEST_DATABASE_URL=postgres://...
func TestRepositoryPostgres(t *testing.T) {
	dsn := os.Getenv("AGENTS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AGENTS_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := NewRepository(pool)

	var connID, nodeID string
	if err := pool.QueryRow(ctx, `INSERT INTO proxmox_connections (name, api_url, token_id, token_secret_encrypted)
		VALUES ('test-'||gen_random_uuid(), 'https://pve:8006', 'root@pam!t', 'x') RETURNING id`).Scan(&connID); err != nil {
		t.Fatalf("insert connection (adjust to schema): %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO nodes (proxmox_connection_id, node_name) VALUES ($1, 'pve1') RETURNING id`, connID).Scan(&nodeID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM proxmox_connections WHERE id = $1`, connID)

	_, err = LoadOrCreateCA(ctx, repo, security.NewEncryption("k"), []string{"localhost"})
	if err != nil {
		t.Fatal(err)
	}
	ca2, err := LoadOrCreateCA(ctx, repo, security.NewEncryption("k"), nil)
	if err != nil || ca2 == nil {
		t.Fatalf("reload ca: %v", err)
	}

	tok := &EnrollmentToken{TokenHash: hashToken(uuid.NewString()), TokenPrefix: "pxa_x", NodeID: nodeID, ExpiresAt: time.Now().Add(time.Hour)}
	if err := repo.CreateEnrollmentToken(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if p, err := repo.PeekEnrollmentToken(ctx, tok.TokenHash, time.Now()); err != nil || p.NodeName != "pve1" {
		t.Fatalf("peek: %v %v", p, err)
	}
	a := &Agent{ID: uuid.NewString(), Hostname: "h", Version: "v", CertSerial: "01", CertNotAfter: time.Now().Add(time.Hour), TokenHash: strings.Repeat("a", 64)}
	if err := repo.ConsumeEnrollmentToken(ctx, tok.TokenHash, time.Now(), a); err != nil {
		t.Fatal(err)
	}
	if err := repo.ConsumeEnrollmentToken(ctx, tok.TokenHash, time.Now(), &Agent{ID: uuid.NewString()}); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("reuse: %v", err)
	}
	got, err := repo.ActiveAgentForNode(ctx, connID, "pve1")
	if err != nil || got.ID != a.ID {
		t.Fatalf("active agent: %v %v", got, err)
	}
	if err := repo.RotateAgentCert(ctx, a.ID, "02", time.Now().Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetAgentSeen(ctx, a.ID, "online", "h2", "v2", "10.0.0.1", time.Now()); err != nil {
		t.Fatal(err)
	}
	got, _ = repo.GetAgent(ctx, a.ID)
	if got.CertSerial != "02" || got.PrevCertSerial != "01" || got.Version != "v2" || got.Status != "online" {
		t.Fatalf("agent after rotate/seen: %+v", got)
	}
	exp := time.Now().Add(15 * time.Minute)
	if err := repo.RotateAgentToken(ctx, a.ID, strings.Repeat("b", 64), &exp, "stream_pending", uuid.NewString(), "", time.Now()); err != nil {
		t.Fatal(err)
	}
	got, _ = repo.GetAgent(ctx, a.ID)
	if got.TokenHash != strings.Repeat("b", 64) || got.PrevTokenHash != a.TokenHash || got.PrevTokenExpiresAt == nil {
		t.Fatalf("rotate: %+v", got)
	}
	if ok, err := repo.AckAgentToken(ctx, a.ID, got.TokenRotationID, time.Now()); err != nil || !ok {
		t.Fatalf("ack: %v %v", ok, err)
	}
	j := &AgentJob{AgentID: a.ID, Type: "image_list", Status: "pending", Params: map[string]any{"a": 1}}
	if err := repo.CreateAgentJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	j.Status, j.Progress, j.FinishedAt = "completed", 100, &now
	if err := repo.UpdateAgentJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	if jobs, err := repo.ListAgentJobs(ctx, a.ID, 10); err != nil || len(jobs) != 1 || jobs[0].Status != "completed" {
		t.Fatalf("jobs: %v %v", jobs, err)
	}
	if err := repo.RevokeAgent(ctx, a.ID, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ActiveAgentForNode(ctx, connID, "pve1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked agent still active: %v", err)
	}
	if err := repo.DeleteAgent(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.ListEnrollmentTokens(ctx); err != nil || len(list) == 0 {
		t.Fatalf("tokens: %v", err)
	}
}
