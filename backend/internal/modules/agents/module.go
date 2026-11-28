package agents

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
)

// ModuleConfig comes from the environment (see ConfigFromEnv).
type ModuleConfig struct {
	// GRPCAddr is the gateway listen address (AGENT_GRPC_HOST:AGENT_GRPC_PORT).
	GRPCAddr string
	// PublicAddr is what agents dial (AGENT_GRPC_PUBLIC_ADDR, default TLS_HOST:port).
	PublicAddr string
	// ServerHosts are the SANs of the gateway certificate.
	ServerHosts []string
	CertTTL     time.Duration
	// DistDir holds the agent binary and install files served to nodes.
	DistDir string
	// TokenKey hashes agent tokens (HMAC-SHA256), derived from ENCRYPTION_KEY.
	TokenKey []byte
	// TokenGrace keeps a rotated-out agent token valid (AGENT_TOKEN_GRACE_MINUTES, 15).
	TokenGrace time.Duration
}

// ConfigFromEnv reads AGENT_GRPC_HOST (0.0.0.0), AGENT_GRPC_PORT (8911),
// AGENT_GRPC_PUBLIC_ADDR (tlsHost:port), AGENT_TLS_HOSTS (extra SANs, comma
// separated), AGENT_CERT_TTL_DAYS (30), AGENT_TOKEN_GRACE_MINUTES (15) and
// AGENT_DIST_DIR (/app/agent). masterKey is ENCRYPTION_KEY; the agent token
// HMAC key is derived from it.
func ConfigFromEnv(tlsHost, masterKey string) ModuleConfig {
	host := envOr("AGENT_GRPC_HOST", "0.0.0.0")
	port := envOr("AGENT_GRPC_PORT", "8911")
	public := envOr("AGENT_GRPC_PUBLIC_ADDR", net.JoinHostPort(tlsHost, port))
	hosts := []string{hostOnly(public), tlsHost}
	for _, h := range strings.Split(os.Getenv("AGENT_TLS_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	days, _ := strconv.Atoi(os.Getenv("AGENT_CERT_TTL_DAYS"))
	if days <= 0 {
		days = 30
	}
	grace, _ := strconv.Atoi(os.Getenv("AGENT_TOKEN_GRACE_MINUTES"))
	if grace <= 0 {
		grace = 15
	}
	return ModuleConfig{
		TokenKey:    []byte(security.DeriveKey(masterKey, "astronomican/agent-token/v1")),
		TokenGrace:  time.Duration(grace) * time.Minute,
		GRPCAddr:    net.JoinHostPort(host, port),
		PublicAddr:  public,
		ServerHosts: hosts,
		CertTTL:     time.Duration(days) * 24 * time.Hour,
		DistDir:     envOr("AGENT_DIST_DIR", "/app/agent"),
	}
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// Module bundles the agents service, its HTTP handler and gRPC gateway.
type Module struct {
	cfg     ModuleConfig
	svc     *Service
	handler *Handler
	grpc    *grpc.Server
}

func NewModule(ctx context.Context, pool *pgxpool.Pool, secrets Secrets, rec audit.Recorder, cfg ModuleConfig) (*Module, error) {
	store := NewRepository(pool)
	ca, err := LoadOrCreateCA(ctx, store, secrets, cfg.ServerHosts)
	if err != nil {
		return nil, err
	}
	svc := NewService(store, ca, Options{PublicAddr: cfg.PublicAddr, CertTTL: cfg.CertTTL, Audit: rec, TokenKey: cfg.TokenKey, TokenGrace: cfg.TokenGrace})
	svc.Recover(ctx)
	return &Module{cfg: cfg, svc: svc, handler: NewHandler(svc, cfg.DistDir), grpc: NewGRPCServer(svc)}, nil
}

func (m *Module) Service() *Service        { return m.svc }
func (m *Module) Handler() *Handler        { return m.handler }
func (m *Module) Runner() *CloudInitRunner { return m.svc.CloudInitRunner() }

// Serve runs the gRPC gateway until ctx is done.
func (m *Module) Serve(ctx context.Context) error {
	logger.Info("Agent gateway listening on %s (agents dial %s, CA %s)", m.cfg.GRPCAddr, m.cfg.PublicAddr, m.svc.ca.Fingerprint())
	if err := Serve(ctx, m.grpc, m.cfg.GRPCAddr); err != nil {
		return fmt.Errorf("agent gateway: %w", err)
	}
	return nil
}
