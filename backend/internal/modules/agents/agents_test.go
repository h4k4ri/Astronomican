package agents

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"io"
	"log"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/h4k4ri/astronomican/backend/internal/agent"
	"github.com/h4k4ri/astronomican/backend/internal/agentpki"
	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type fixture struct {
	store  *memStore
	svc    *Service
	addr   string
	nodeID string
	connID string
	audit  *recAudit

	clockMu sync.Mutex
	offset  time.Duration
}

func (f *fixture) now() time.Time {
	f.clockMu.Lock()
	defer f.clockMu.Unlock()
	return time.Now().Add(f.offset)
}

func (f *fixture) advance(d time.Duration) {
	f.clockMu.Lock()
	f.offset += d
	f.clockMu.Unlock()
}

// recAudit captures audit entries.
type recAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (r *recAudit) Record(_ context.Context, e audit.Entry) error {
	r.mu.Lock()
	r.entries = append(r.entries, e)
	r.mu.Unlock()
	return nil
}

func (r *recAudit) actions(action string) []audit.Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []audit.Entry
	for _, e := range r.entries {
		if e.Action == action {
			out = append(out, e)
		}
	}
	return out
}

func (r *recAudit) dump() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, _ := json.Marshal(r.entries)
	return string(b)
}

const testNode = "pve1"

func newFixture(t *testing.T) *fixture {
	t.Helper()
	store := newMemStore()
	ctx := context.Background()
	ca, err := LoadOrCreateCA(ctx, store, security.NewEncryption("test-encryption-key-32-bytes!!!!"), []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{store: store, audit: &recAudit{}}
	svc := NewService(store, ca, Options{PublicAddr: "127.0.0.1:0", HeartbeatInterval: time.Second, CertTTL: 24 * time.Hour,
		TokenKey: []byte("test-token-key"), TokenGrace: 15 * time.Minute, Audit: f.audit, Now: f.now})
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewGRPCServer(svc)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	f.connID = uuid.NewString()
	f.svc, f.addr, f.nodeID = svc, lis.Addr().String(), store.addNode(testNode, f.connID)
	return f
}

func (f *fixture) token(t *testing.T) string {
	t.Helper()
	res, err := f.svc.CreateEnrollmentToken(context.Background(), "", CreateEnrollmentTokenRequest{NodeID: f.nodeID})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.EnrollCommand, res.CAFingerprint) || !strings.Contains(res.EnrollCommand, res.Token) {
		t.Fatalf("enroll command misses token or fingerprint: %s", res.EnrollCommand)
	}
	return res.Token
}

func (f *fixture) agentConfig(t *testing.T) *agent.Config {
	dir := t.TempDir()
	return &agent.Config{
		Server: f.addr, CAFingerprint: f.svc.CA().Fingerprint(), NodeName: testNode,
		StateDir: dir, MaxConcurrentJobs: 2, AgentTokenFile: filepath.Join(dir, "agent-token.secret"),
	}
}

func (f *fixture) enroll(t *testing.T, cfg *agent.Config, token string) (string, error) {
	return agent.Enroll(context.Background(), cfg, agent.EnrollOptions{
		Server: f.addr, Token: token, CAFingerprint: cfg.CAFingerprint, NodeName: testNode, Hostname: "pve1.local",
	})
}

func TestEnrollWithValidToken(t *testing.T) {
	f := newFixture(t)
	cfg := f.agentConfig(t)
	id, err := f.enroll(t, cfg, f.token(t))
	if err != nil {
		t.Fatalf("enroll: %v", err)
	}
	a, err := f.store.GetAgent(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if a.NodeID != f.nodeID || a.Revoked || a.CertSerial == "" || a.Hostname != "pve1.local" {
		t.Fatalf("unexpected agent %+v", a)
	}
}

func TestEnrollRejectsReusedToken(t *testing.T) {
	f := newFixture(t)
	tok := f.token(t)
	if _, err := f.enroll(t, f.agentConfig(t), tok); err != nil {
		t.Fatal(err)
	}
	_, err := f.enroll(t, f.agentConfig(t), tok)
	if status.Code(errorsUnwrapGRPC(err)) != codes.PermissionDenied {
		t.Fatalf("reused token: want PermissionDenied, got %v", err)
	}
}

func TestEnrollRejectsExpiredToken(t *testing.T) {
	f := newFixture(t)
	tok := f.token(t)
	f.store.mu.Lock()
	for _, et := range f.store.tokens {
		et.ExpiresAt = time.Now().Add(-time.Minute)
	}
	f.store.mu.Unlock()
	_, err := f.enroll(t, f.agentConfig(t), tok)
	if status.Code(errorsUnwrapGRPC(err)) != codes.PermissionDenied {
		t.Fatalf("expired token: want PermissionDenied, got %v", err)
	}
	// The token was not consumed by the failed attempt... and is still expired.
	if list, _ := f.svc.ListAgents(context.Background()); len(list) != 0 {
		t.Fatalf("no agent must be created, got %d", len(list))
	}
}

func TestEnrollRejectsWrongCAFingerprint(t *testing.T) {
	f := newFixture(t)
	cfg := f.agentConfig(t)
	cfg.CAFingerprint = agentpki.Fingerprint([]byte("some other ca"))
	_, err := f.enroll(t, cfg, f.token(t))
	if err == nil || !strings.Contains(err.Error(), "pinned fingerprint") {
		t.Fatalf("wrong fingerprint: want pin failure, got %v", err)
	}
	// The token must still be unused: the agent never talked to the server.
	if list, _ := f.svc.ListEnrollmentTokens(context.Background()); list[0].UsedAt != nil {
		t.Fatal("token consumed although the server was not trusted")
	}
}

// errorsUnwrapGRPC finds the gRPC status error inside a wrapped error.
func errorsUnwrapGRPC(err error) error {
	for e := err; e != nil; {
		if _, ok := status.FromError(e); ok {
			return e
		}
		u, ok := e.(interface{ Unwrap() error })
		if !ok {
			break
		}
		e = u.Unwrap()
	}
	return err
}

// dialWithCert opens a raw client to the gateway with an arbitrary client
// certificate (server pinned through its CA).
func (f *fixture) dialWithCert(t *testing.T, cert tls.Certificate) *grpc.ClientConn {
	t.Helper()
	roots := x509.NewCertPool()
	roots.AddCert(f.svc.CA().Certificate())
	conn, err := grpc.NewClient(f.addr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: "127.0.0.1", Certificates: []tls.Certificate{cert},
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func connectOnce(conn *grpc.ClientConn, agentID string, token ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if len(token) > 0 && token[0] != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token[0])
	}
	stream, err := agentv1.NewAgentServiceClient(conn).Connect(ctx)
	if err != nil {
		return err
	}
	if err := stream.Send(&agentv1.AgentMessage{Payload: &agentv1.AgentMessage_Hello{Hello: &agentv1.Hello{AgentId: agentID, NodeName: testNode}}}); err != nil {
		_, rerr := stream.Recv()
		return rerr
	}
	_, err = stream.Recv()
	return err
}

func certFor(t *testing.T, sign func(csr []byte) []byte) tls.Certificate {
	t.Helper()
	key, _ := agentpki.NewKey()
	csr, _ := agentpki.NewCSR(key, "x")
	return tls.Certificate{Certificate: [][]byte{sign(csr)}, PrivateKey: key}
}

func TestMTLSRejectsCertFromUnknownCA(t *testing.T) {
	f := newFixture(t)
	// A self-made CA issuing a perfectly shaped agent certificate.
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "evil"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, _ := x509.CreateCertificate(rand.Reader, caTpl, caTpl, &caKey.PublicKey, caKey)
	evilCA, _ := x509.ParseCertificate(caDER)
	id := uuid.NewString()
	cert := certFor(t, func(csr []byte) []byte {
		req, _ := x509.ParseCertificateRequest(csr)
		tpl := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, URIs: []*url.URL{agentpki.AgentURI(id)}}
		der, _ := x509.CreateCertificate(rand.Reader, tpl, evilCA, req.PublicKey, caKey)
		return der
	})
	if err := connectOnce(f.dialWithCert(t, cert), id); err == nil {
		t.Fatal("certificate from an unknown CA was accepted")
	}
	if f.svc.Hub().Online(id) {
		t.Fatal("unknown agent registered")
	}
}

func TestMTLSRejectsUnknownAgent(t *testing.T) {
	f := newFixture(t)
	id := uuid.NewString() // signed by our CA but never enrolled
	cert := certFor(t, func(csr []byte) []byte {
		der, _, _, err := f.svc.CA().SignAgentCSR(csr, id, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return der
	})
	err := connectOnce(f.dialWithCert(t, cert), id, "psa_"+strings.Repeat("A", 43))
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("unknown agent: want Unauthenticated, got %v", err)
	}
}

func TestMTLSRequiresClientCert(t *testing.T) {
	f := newFixture(t)
	roots := x509.NewCertPool()
	roots.AddCert(f.svc.CA().Certificate())
	conn, err := grpc.NewClient(f.addr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: "127.0.0.1"})))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := connectOnce(conn, uuid.NewString()); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("no client cert: want Unauthenticated, got %v", err)
	}
	_, err = agentv1.NewAgentServiceClient(conn).Renew(context.Background(), &agentv1.RenewRequest{})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("renew without cert: want Unauthenticated, got %v", err)
	}
}

// End to end: a real agent connects, runs a job, is revoked, is disconnected
// and refused afterwards.
func TestAgentJobRoundTripAndRevocation(t *testing.T) {
	f := newFixture(t)
	cfg := f.agentConfig(t)
	id, err := f.enroll(t, cfg, f.token(t))
	if err != nil {
		t.Fatal(err)
	}
	cache, err := agent.NewImageCache(cfg.CacheDir())
	if err != nil {
		t.Fatal(err)
	}
	ag := &agent.Agent{Cfg: cfg, Exec: &agent.Executor{Node: testNode, Cache: cache}, Log: log.New(io.Discard, "", 0)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runErr := make(chan error, 1)
	go func() { runErr <- ag.Run(ctx) }()

	waitFor(t, func() bool { return f.svc.Hub().Online(id) })

	// cloud-init sees the agent for its node.
	runner := f.svc.CloudInitRunner()
	if got, _ := runner.AgentForNode(ctx, f.connID, testNode); got != id {
		t.Fatalf("AgentForNode = %q, want %q", got, id)
	}

	res, err := f.svc.RunJob(ctx, id, &agentv1.JobRequest{Spec: &agentv1.JobRequest_ImageList{ImageList: &agentv1.ImageListSpec{}}}, JobMeta{}, nil)
	if err != nil || !res.GetSuccess() {
		t.Fatalf("image list job: res=%v err=%v", res, err)
	}
	jobs, _ := f.svc.ListJobs(ctx, id, 10)
	if len(jobs) != 1 || jobs[0].Status != "completed" || jobs[0].Type != "image_list" {
		t.Fatalf("job record: %+v", jobs)
	}

	// The agent refuses a job it validates as bad (path traversal).
	res, err = f.svc.RunJob(ctx, id, &agentv1.JobRequest{Spec: &agentv1.JobRequest_ImageDelete{ImageDelete: &agentv1.ImageDeleteSpec{FileName: "../../etc/passwd"}}}, JobMeta{}, nil)
	if err != nil || res.GetSuccess() || !strings.Contains(res.GetError(), "invalid file name") {
		t.Fatalf("traversal must be refused by the agent: res=%v err=%v", res, err)
	}

	if err := f.svc.Revoke(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-runErr:
		if err == nil || !strings.Contains(err.Error(), "revoked") {
			t.Fatalf("agent run should stop as revoked, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("revoked agent was not disconnected")
	}
	if f.svc.Hub().Online(id) {
		t.Fatal("revoked agent still online")
	}
	if got, _ := runner.AgentForNode(ctx, f.connID, testNode); got != "" {
		t.Fatal("revoked agent still selected for cloud-init")
	}
	if _, err := f.svc.RunJob(ctx, id, &agentv1.JobRequest{Spec: &agentv1.JobRequest_ImageList{ImageList: &agentv1.ImageListSpec{}}}, JobMeta{}, nil); err == nil {
		t.Fatal("job dispatched to a revoked agent")
	}
	// Revocation kills the token too.
	if a, _ := f.store.GetAgent(ctx, id); a.TokenHash != "" {
		t.Fatal("revoked agent still has a token")
	}
	if _, _, err := f.svc.Authenticate(ctx, id, "", f.svc.hashAgentToken(readToken(t, cfg))); err == nil {
		t.Fatal("revoked agent's token accepted")
	}
	// A reconnect with the revoked certificate is refused.
	err = (&agent.Agent{Cfg: cfg, Exec: ag.Exec, Log: log.New(io.Discard, "", 0)}).Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("reconnect after revocation: %v", err)
	}
}

func TestRenewRotatesSerialAndKeepsPrevious(t *testing.T) {
	f := newFixture(t)
	cfg := f.agentConfig(t)
	id, err := f.enroll(t, cfg, f.token(t))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := f.store.GetAgent(context.Background(), id)
	key, _ := agentpki.NewKey()
	csr, _ := agentpki.NewCSR(key, "x")
	res, err := f.svc.Renew(context.Background(), id, csr)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := f.store.GetAgent(context.Background(), id)
	if after.CertSerial == before.CertSerial || after.PrevCertSerial != before.CertSerial {
		t.Fatalf("serials not rotated: before=%s after=%s prev=%s", before.CertSerial, after.CertSerial, after.PrevCertSerial)
	}
	newCert, _ := x509.ParseCertificate(res.GetCertificateDer())
	th := f.svc.hashAgentToken(readToken(t, cfg))
	if _, _, err := f.svc.Authenticate(context.Background(), id, SerialHex(newCert.SerialNumber), th); err != nil {
		t.Fatalf("new cert refused: %v", err)
	}
	if _, _, err := f.svc.Authenticate(context.Background(), id, before.CertSerial, th); err != nil {
		t.Fatalf("previous cert must stay valid until it expires: %v", err)
	}
	if _, _, err := f.svc.Authenticate(context.Background(), id, "deadbeef", th); err == nil {
		t.Fatal("random serial accepted")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

func readToken(t *testing.T, cfg *agent.Config) string {
	t.Helper()
	tok, err := agent.ReadTokenFile(cfg.TokenFile())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func loadCert(t *testing.T, cfg *agent.Config) tls.Certificate {
	t.Helper()
	c, err := tls.LoadX509KeyPair(filepath.Join(cfg.StateDir, "agent.crt"), filepath.Join(cfg.StateDir, "agent.key"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestEnrollWritesTokenFile0600(t *testing.T) {
	f := newFixture(t)
	cfg := f.agentConfig(t)
	if _, err := f.enroll(t, cfg, f.token(t)); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(cfg.TokenFile())
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode %#o", st.Mode().Perm())
	}
	if tok := readToken(t, cfg); !strings.HasPrefix(tok, "psa_") || len(tok) < 4+43 {
		t.Fatalf("token %q", tok)
	}
}

// The server needs BOTH the certificate and the token of the SAME agent, and
// never says which part failed.
func TestCertAndTokenBothRequired(t *testing.T) {
	f := newFixture(t)
	cfgA := f.agentConfig(t)
	idA, err := f.enroll(t, cfgA, f.token(t))
	if err != nil {
		t.Fatal(err)
	}
	// A second agent on another node.
	nodeB := f.store.addNode("pve2", f.connID)
	tokB, err := f.svc.CreateEnrollmentToken(context.Background(), "", CreateEnrollmentTokenRequest{NodeID: nodeB})
	if err != nil {
		t.Fatal(err)
	}
	cfgB := f.agentConfig(t)
	cfgB.NodeName = "pve2"
	if _, err := agent.Enroll(context.Background(), cfgB, agent.EnrollOptions{Server: f.addr, Token: tokB.Token, CAFingerprint: cfgB.CAFingerprint, NodeName: "pve2"}); err != nil {
		t.Fatal(err)
	}

	certA := loadCert(t, cfgA)
	tokenA, tokenB := readToken(t, cfgA), readToken(t, cfgB)

	if err := connectOnce(f.dialWithCert(t, certA), idA, tokenA); err != nil {
		t.Fatalf("right cert + right token refused: %v", err)
	}
	cases := map[string]error{
		"no token":            connectOnce(f.dialWithCert(t, certA), idA),
		"wrong token":         connectOnce(f.dialWithCert(t, certA), idA, "psa_"+strings.Repeat("x", 43)),
		"other agent's token": connectOnce(f.dialWithCert(t, certA), idA, tokenB),
		"enrollment token":    connectOnce(f.dialWithCert(t, certA), idA, "pxa_"+strings.Repeat("x", 43)),
	}
	// Token without any client certificate.
	roots := x509.NewCertPool()
	roots.AddCert(f.svc.CA().Certificate())
	noCert, err := grpc.NewClient(f.addr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: "127.0.0.1"})))
	if err != nil {
		t.Fatal(err)
	}
	defer noCert.Close()
	cases["token without cert"] = connectOnce(noCert, idA, tokenA)
	for name, err := range cases {
		st, _ := status.FromError(err)
		if st.Code() != codes.Unauthenticated || st.Message() != "authentication failed" {
			t.Errorf("%s: want Unauthenticated/\"authentication failed\", got %v", name, err)
		}
	}
	// Renew is guarded the same way.
	key, _ := agentpki.NewKey()
	csr, _ := agentpki.NewCSR(key, "x")
	if _, err := agentv1.NewAgentServiceClient(f.dialWithCert(t, certA)).Renew(context.Background(), &agentv1.RenewRequest{CsrDer: csr}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("renew without token: %v", err)
	}
	denied := f.audit.actions("agent.auth.denied")
	if len(denied) < 4 {
		t.Fatalf("expected audit entries for denied attempts, got %d", len(denied))
	}
	for _, tok := range []string{tokenA, tokenB} {
		if strings.Contains(f.audit.dump(), tok) {
			t.Fatal("agent token leaked into the audit log")
		}
	}
}

func TestTokenRotationGracePeriod(t *testing.T) {
	f := newFixture(t)
	cfg := f.agentConfig(t)
	id, err := f.enroll(t, cfg, f.token(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	a, _ := f.store.GetAgent(ctx, id)
	oldTok := readToken(t, cfg)
	no := false
	res, err := f.svc.RotateToken(ctx, id, "", RotateTokenRequest{Deliver: &no})
	if err != nil {
		t.Fatal(err)
	}
	if res.Delivery != "manual" || res.GraceUntil == nil || !strings.HasPrefix(res.Token, "psa_") || res.Token == oldTok {
		t.Fatalf("rotate response %+v", res)
	}
	if !strings.Contains(res.UpdateCommand, "/etc/astronomican-agent/agent-token.secret") || !strings.Contains(res.UpdateCommand, "install -m 600") {
		t.Fatalf("update command %q", res.UpdateCommand)
	}
	auth := func(tok string) error {
		_, _, err := f.svc.Authenticate(ctx, id, a.CertSerial, f.svc.hashAgentToken(tok))
		return err
	}
	if err := auth(res.Token); err != nil {
		t.Fatalf("new token refused: %v", err)
	}
	if err := auth(oldTok); err != nil {
		t.Fatalf("old token must be valid during the grace period: %v", err)
	}
	if g, _ := f.svc.GetAgent(ctx, id); !g.TokenGraceActive {
		t.Fatal("grace period not reported")
	}
	f.advance(16 * time.Minute)
	if err := auth(oldTok); err == nil {
		t.Fatal("old token still valid after the grace period")
	}
	if err := auth(res.Token); err != nil {
		t.Fatalf("new token refused after grace: %v", err)
	}
	if len(f.audit.actions("agent.token.rotate")) != 1 || strings.Contains(f.audit.dump(), res.Token) {
		t.Fatal("rotation must be audited without the token")
	}
	// A rotation with no grace drops the old token immediately.
	res2, err := f.svc.RotateToken(ctx, id, "", RotateTokenRequest{Deliver: &no, GraceMinutes: 0})
	if err != nil {
		t.Fatal(err)
	}
	f.advance(16 * time.Minute)
	if err := auth(res.Token); err == nil {
		t.Fatal("rotated-out token valid after its grace")
	}
	if err := auth(res2.Token); err != nil {
		t.Fatal(err)
	}
}

// Online agents get the rotated token over the stream, store it, acknowledge,
// and reconnect with it.
func TestTokenRotationOverStream(t *testing.T) {
	f := newFixture(t)
	cfg := f.agentConfig(t)
	id, err := f.enroll(t, cfg, f.token(t))
	if err != nil {
		t.Fatal(err)
	}
	cache, _ := agent.NewImageCache(cfg.CacheDir())
	ag := &agent.Agent{Cfg: cfg, Exec: &agent.Executor{Node: testNode, Cache: cache}, Log: log.New(io.Discard, "", 0)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = ag.Run(ctx) }()
	waitFor(t, func() bool { return f.svc.Hub().Online(id) })

	oldTok := readToken(t, cfg)
	res, err := f.svc.RotateToken(ctx, id, "", RotateTokenRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Delivery != "stream_pending" {
		t.Fatalf("delivery %s", res.Delivery)
	}
	waitFor(t, func() bool {
		tok, err := agent.ReadTokenFile(cfg.TokenFile())
		return err == nil && tok == res.Token
	})
	waitFor(t, func() bool {
		a, _ := f.store.GetAgent(ctx, id)
		return a.TokenDelivery == "stream_acked" && a.PrevTokenHash == ""
	})
	a, _ := f.store.GetAgent(ctx, id)
	if _, _, err := f.svc.Authenticate(ctx, id, a.CertSerial, f.svc.hashAgentToken(oldTok)); err == nil {
		t.Fatal("old token still valid after the agent acknowledged")
	}
	// The stream that used the old token is closed; the agent comes back with the new one.
	waitFor(t, func() bool { return len(f.audit.actions("agent.token.ack")) == 1 })
	time.Sleep(2500 * time.Millisecond)
	waitFor(t, func() bool { return f.svc.Hub().Online(id) })
	if strings.Contains(f.audit.dump(), res.Token) || strings.Contains(f.audit.dump(), oldTok) {
		t.Fatal("token leaked into audit")
	}
}

// No token (agent or enrollment) may reach the server logs.
func TestTokensNeverLogged(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	var logs strings.Builder
	done := make(chan struct{})
	go func() { b, _ := io.ReadAll(r); logs.Write(b); close(done) }()
	restore := func() { os.Stdout, os.Stderr = oldOut, oldErr; w.Close(); <-done }

	f := newFixture(t) // its logger now writes to the pipe
	cfg := f.agentConfig(t)
	enrollTok := f.token(t)
	id, err := f.enroll(t, cfg, enrollTok)
	if err != nil {
		restore()
		t.Fatal(err)
	}
	_, _ = f.enroll(t, f.agentConfig(t), enrollTok) // reused: logged failure
	agentTok := readToken(t, cfg)
	cache, _ := agent.NewImageCache(cfg.CacheDir())
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		_ = (&agent.Agent{Cfg: cfg, Exec: &agent.Executor{Node: testNode, Cache: cache}, Log: log.New(io.Discard, "", 0)}).Run(ctx)
	}()
	waitFor(t, func() bool { return f.svc.Hub().Online(id) })
	res, _ := f.svc.RotateToken(ctx, id, "", RotateTokenRequest{})
	_ = connectOnce(f.dialWithCert(t, loadCert(t, cfg)), id, "psa_"+strings.Repeat("z", 43))
	time.Sleep(300 * time.Millisecond)
	cancel()
	restore()

	all := logs.String() + f.audit.dump()
	for name, tok := range map[string]string{"enrollment": enrollTok, "agent": agentTok, "rotated": res.Token} {
		if tok != "" && strings.Contains(all, tok) {
			t.Errorf("%s token found in logs/audit", name)
		}
	}
	if !strings.Contains(logs.String(), "connected") {
		t.Fatalf("log capture did not work: %q", logs.String())
	}
}
