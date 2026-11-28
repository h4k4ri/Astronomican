package agent

import (
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/agentpki"
	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"
)

// pinnedVerifier checks the server chain against the pinned CA only (no
// system roots, no TOFU). The server certificate must be issued by a CA whose
// DER hashes to the pinned fingerprint. Host names are not checked: the
// private, pinned CA only ever issues the gateway certificate.
func pinnedVerifier(pinned []byte, knownCA *x509.Certificate) func(tls.ConnectionState) error {
	return func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("server sent no certificate")
		}
		ca := knownCA
		if ca == nil {
			for _, c := range cs.PeerCertificates[1:] {
				if c.IsCA && agentpki.MatchFingerprint(c.Raw, pinned) {
					ca = c
					break
				}
			}
		}
		if ca == nil || !agentpki.MatchFingerprint(ca.Raw, pinned) {
			return errors.New("server CA does not match the pinned fingerprint")
		}
		roots := x509.NewCertPool()
		roots.AddCert(ca)
		_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{
			Roots:     roots,
			KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		})
		if err != nil {
			return fmt.Errorf("server certificate: %w", err)
		}
		return nil
	}
}

func baseTLS(pinned []byte, knownCA *x509.Certificate) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		// Standard verification is replaced by pinnedVerifier, which always runs.
		InsecureSkipVerify: true, //nolint:gosec // verified by VerifyConnection against the pinned CA
		VerifyConnection:   pinnedVerifier(pinned, knownCA),
		NextProtos:         []string{"h2"},
	}
}

func dial(server string, tlsCfg *tls.Config, extra ...grpc.DialOption) (*grpc.ClientConn, error) {
	opts := append([]grpc.DialOption{
		grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true}),
	}, extra...)
	return grpc.NewClient(server, opts...)
}

// EnrollOptions are the `astronomican-agent enroll` flags.
type EnrollOptions struct {
	Server        string
	Token         string
	CAFingerprint string
	NodeName      string
	Hostname      string
}

// Enroll generates a key, sends a CSR with the one-time token and stores the
// signed certificate, the CA and the agent ID in cfg.StateDir. The server is
// trusted only if its CA matches the fingerprint.
func Enroll(ctx context.Context, cfg *Config, opts EnrollOptions) (string, error) {
	pinned, err := agentpki.ParseFingerprint(opts.CAFingerprint)
	if err != nil {
		return "", err
	}
	if opts.Server == "" || opts.Token == "" {
		return "", errors.New("--server and --token are required")
	}
	key, err := agentpki.NewKey()
	if err != nil {
		return "", err
	}
	csr, err := agentpki.NewCSR(key, "astronomican-agent")
	if err != nil {
		return "", err
	}
	conn, err := dial(opts.Server, baseTLS(pinned, nil))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := agentv1.NewEnrollmentServiceClient(conn).Enroll(ctx, &agentv1.EnrollRequest{
		Token:    opts.Token,
		CsrDer:   csr,
		Hostname: opts.Hostname,
		Version:  Version,
		NodeName: opts.NodeName,
	})
	if err != nil {
		return "", fmt.Errorf("enroll: %w", err)
	}
	if !agentpki.MatchFingerprint(res.GetCaDer(), pinned) {
		return "", errors.New("enroll: returned CA does not match the pinned fingerprint")
	}
	cert, err := x509.ParseCertificate(res.GetCertificateDer())
	if err != nil {
		return "", fmt.Errorf("enroll: bad certificate: %w", err)
	}
	if id, err := agentpki.AgentIDFromCert(cert); err != nil || id != res.GetAgentId() {
		return "", errors.New("enroll: certificate does not match the agent id")
	}
	if !publicKeyMatches(cert, key) {
		return "", errors.New("enroll: certificate is not for our key")
	}
	if !validAgentToken(res.GetAgentToken()) {
		return "", errors.New("enroll: server returned no valid agent token")
	}
	if err := saveIdentity(cfg, key, res.GetCertificateDer()); err != nil {
		return "", err
	}
	if err := WriteTokenFile(cfg.TokenFile(), res.GetAgentToken()); err != nil {
		return "", fmt.Errorf("enroll: write agent token: %w", err)
	}
	if err := writeFileAtomic(cfg.caPath(), pemCert(res.GetCaDer()), 0o644); err != nil {
		return "", err
	}
	if err := writeFileAtomic(cfg.agentIDPath(), []byte(res.GetAgentId()+"\n"), 0o600); err != nil {
		return "", err
	}
	return res.GetAgentId(), nil
}

func publicKeyMatches(cert *x509.Certificate, key *ecdsa.PrivateKey) bool {
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	return ok && pub.Equal(&key.PublicKey)
}

func pemCert(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func saveIdentity(cfg *Config, key *ecdsa.PrivateKey, certDER []byte) error {
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	// Key first: a crash between the writes leaves a key without a matching
	// cert, which the next renew/enroll repairs; never a cert for a lost key.
	if err := writeFileAtomic(cfg.keyPath(), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return err
	}
	return writeFileAtomic(cfg.certPath(), pemCert(certDER), 0o644)
}

// identity is the agent's stored credentials.
type identity struct {
	agentID string
	cert    tls.Certificate
	leaf    *x509.Certificate
	ca      *x509.Certificate
}

func loadIdentity(cfg *Config) (*identity, error) {
	idRaw, err := os.ReadFile(cfg.agentIDPath())
	if err != nil {
		return nil, fmt.Errorf("agent is not enrolled (run `astronomican-agent enroll`): %w", err)
	}
	cert, err := tls.LoadX509KeyPair(cfg.certPath(), cfg.keyPath())
	if err != nil {
		return nil, fmt.Errorf("load agent certificate: %w", err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, err
	}
	caPEM, err := os.ReadFile(cfg.caPath())
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(caPEM)
	if block == nil {
		return nil, errors.New("ca.crt is not PEM")
	}
	ca, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	pinned, err := agentpki.ParseFingerprint(cfg.CAFingerprint)
	if err != nil {
		return nil, err
	}
	if !agentpki.MatchFingerprint(ca.Raw, pinned) {
		return nil, errors.New("stored CA does not match ca_fingerprint in the config")
	}
	id := strings.TrimSpace(string(idRaw))
	if certID, err := agentpki.AgentIDFromCert(leaf); err != nil || certID != id {
		return nil, errors.New("agent certificate does not match agent_id")
	}
	return &identity{agentID: id, cert: cert, leaf: leaf, ca: ca}, nil
}

func (id *identity) tlsConfig() *tls.Config {
	c := baseTLS(mustFingerprint(id.ca.Raw), id.ca)
	c.Certificates = []tls.Certificate{id.cert}
	return c
}

func mustFingerprint(der []byte) []byte {
	b, _ := agentpki.ParseFingerprint(agentpki.Fingerprint(der))
	return b
}

// needsRenewal reports whether less than a third of the certificate's
// lifetime is left.
func needsRenewal(leaf *x509.Certificate, now time.Time) bool {
	life := leaf.NotAfter.Sub(leaf.NotBefore)
	return leaf.NotAfter.Sub(now) < life/3
}

// renew obtains a certificate for a fresh key, authenticating with the
// current one, and stores it.
func renew(ctx context.Context, cfg *Config, conn *grpc.ClientConn) error {
	key, err := agentpki.NewKey()
	if err != nil {
		return err
	}
	csr, err := agentpki.NewCSR(key, "astronomican-agent")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := agentv1.NewAgentServiceClient(conn).Renew(ctx, &agentv1.RenewRequest{CsrDer: csr})
	if err != nil {
		return err
	}
	cert, err := x509.ParseCertificate(res.GetCertificateDer())
	if err != nil {
		return err
	}
	if !publicKeyMatches(cert, key) {
		return errors.New("renewed certificate is not for our key")
	}
	return saveIdentity(cfg, key, res.GetCertificateDer())
}

// ErrRevoked ends Run: Astronomican refused this agent's certificate for good.
var ErrRevoked = errors.New("agent revoked by Astronomican")

// Agent is the long-running `astronomican-agent run` loop.
type Agent struct {
	Cfg  *Config
	Exec *Executor
	Log  *log.Logger
}

// Run connects and reconnects with exponential backoff until ctx ends or the
// server refuses the agent for good (revoked/unknown certificate).
func (a *Agent) Run(ctx context.Context) error {
	backoff := time.Second
	for {
		start := time.Now()
		err := a.session(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if st, ok := status.FromError(err); ok && st.Code() == codes.PermissionDenied && strings.Contains(st.Message(), "revoked") {
			return fmt.Errorf("%w: %s", ErrRevoked, st.Message())
		}
		if time.Since(start) > time.Minute {
			backoff = time.Second
		}
		wait := backoff + time.Duration(rand.Int64N(int64(backoff)/2+1))
		a.Log.Printf("disconnected: %v; reconnecting in %s", err, wait.Round(time.Millisecond))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		if backoff < time.Minute {
			backoff *= 2
		}
	}
}

// reporter sends job progress on the stream, filling in fields the executor
// leaves empty with the last known values.
type reporter struct {
	jobID string
	send  func(*agentv1.AgentMessage)

	mu       sync.Mutex
	stage    string
	message  string
	progress int
}

func (r *reporter) Update(stage, message string, progress int, upid string) {
	r.mu.Lock()
	if stage != "" {
		r.stage = stage
	}
	if message != "" {
		r.message = message
	}
	if progress >= 0 {
		r.progress = progress
	}
	u := &agentv1.JobUpdate{JobId: r.jobID, Stage: r.stage, Message: r.message, Progress: int32(r.progress), Upid: upid}
	r.mu.Unlock()
	r.send(&agentv1.AgentMessage{Payload: &agentv1.AgentMessage_JobUpdate{JobUpdate: u}})
}

func (r *reporter) Log(line string) {
	r.send(&agentv1.AgentMessage{Payload: &agentv1.AgentMessage_JobLog{JobLog: &agentv1.JobLog{JobId: r.jobID, Line: line}}})
}

func (a *Agent) session(ctx context.Context) error {
	// Re-read on every (re)connect: a rotated token dropped in by an operator
	// is picked up without a restart. A bad file stops the session.
	if _, err := ReadTokenFile(a.Cfg.TokenFile()); err != nil {
		return err
	}
	id, err := loadIdentity(a.Cfg)
	if err != nil {
		return err
	}
	conn, err := dial(a.Cfg.Server, id.tlsConfig(), grpc.WithPerRPCCredentials(tokenCreds{path: a.Cfg.TokenFile()}))
	if err != nil {
		return err
	}
	defer conn.Close()

	if needsRenewal(id.leaf, time.Now()) {
		if err := renew(ctx, a.Cfg, conn); err != nil {
			a.Log.Printf("certificate renewal failed (will retry): %v", err)
		} else {
			a.Log.Printf("certificate renewed")
			return errors.New("reconnecting with the renewed certificate")
		}
	}

	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := agentv1.NewAgentServiceClient(conn).Connect(sctx)
	if err != nil {
		return err
	}
	if err := stream.Send(&agentv1.AgentMessage{Payload: &agentv1.AgentMessage_Hello{Hello: &agentv1.Hello{
		AgentId: id.agentID, Version: Version, Hostname: hostname(), NodeName: a.Cfg.NodeName, Capabilities: Capabilities(),
	}}}); err != nil {
		return err
	}
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	welcome := first.GetWelcome()
	if welcome == nil {
		return errors.New("server did not send welcome")
	}
	a.Log.Printf("connected to %s as agent %s", a.Cfg.Server, id.agentID)
	if welcome.GetRenewCertificate() {
		if err := renew(ctx, a.Cfg, conn); err == nil {
			a.Log.Printf("certificate renewed at the server's request")
			return errors.New("reconnecting with the renewed certificate")
		} else {
			a.Log.Printf("certificate renewal failed (will retry): %v", err)
		}
	}

	out := make(chan *agentv1.AgentMessage, 128)
	send := func(m *agentv1.AgentMessage) {
		select {
		case out <- m:
		case <-sctx.Done():
		}
	}
	errc := make(chan error, 2)
	go func() {
		for {
			select {
			case m := <-out:
				if err := stream.Send(m); err != nil {
					errc <- err
					return
				}
			case <-sctx.Done():
				return
			}
		}
	}()

	interval := time.Duration(welcome.GetHeartbeatIntervalSeconds()) * time.Second
	if interval < time.Second {
		interval = 15 * time.Second
	}
	var jobsMu sync.Mutex
	running := map[string]context.CancelFunc{}
	sem := make(chan struct{}, a.Cfg.MaxConcurrentJobs)

	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				jobsMu.Lock()
				n := len(running)
				jobsMu.Unlock()
				send(&agentv1.AgentMessage{Payload: &agentv1.AgentMessage_Heartbeat{Heartbeat: &agentv1.Heartbeat{UnixTime: time.Now().Unix(), RunningJobs: int32(n)}}})
			case <-sctx.Done():
				return
			}
		}
	}()

	go func() {
		for {
			m, err := stream.Recv()
			if err != nil {
				errc <- err
				return
			}
			switch p := m.Payload.(type) {
			case *agentv1.ServerMessage_JobRequest:
				req := p.JobRequest
				jobID := req.GetJobId()
				if jobID == "" || len(jobID) > 64 {
					continue
				}
				timeout := time.Duration(req.GetTimeoutSeconds()) * time.Second
				if timeout <= 0 || timeout > 6*time.Hour {
					timeout = 6 * time.Hour
				}
				// Jobs survive a reconnect only as far as their result: they
				// run under the agent's context, not the stream's.
				jctx, jcancel := context.WithTimeout(ctx, timeout)
				jobsMu.Lock()
				running[jobID] = jcancel
				jobsMu.Unlock()
				go func() {
					defer func() {
						jcancel()
						jobsMu.Lock()
						delete(running, jobID)
						jobsMu.Unlock()
					}()
					rep := &reporter{jobID: jobID, send: send}
					select {
					case sem <- struct{}{}:
						defer func() { <-sem }()
					case <-jctx.Done():
						send(&agentv1.AgentMessage{Payload: &agentv1.AgentMessage_JobResult{JobResult: &agentv1.JobResult{JobId: jobID, Error: "cancelled before start"}}})
						return
					}
					a.Log.Printf("job %s (%T) started", jobID, req.GetSpec())
					res := a.Exec.Handle(jctx, req, rep)
					a.Log.Printf("job %s finished: success=%v %s", jobID, res.GetSuccess(), res.GetError())
					send(&agentv1.AgentMessage{Payload: &agentv1.AgentMessage_JobResult{JobResult: res}})
				}()
			case *agentv1.ServerMessage_CancelJob:
				jobsMu.Lock()
				if c := running[p.CancelJob.GetJobId()]; c != nil {
					c()
				}
				jobsMu.Unlock()
			case *agentv1.ServerMessage_RotateToken:
				rt := p.RotateToken
				ack := &agentv1.TokenAck{RotationId: rt.GetRotationId(), Ok: true}
				if err := WriteTokenFile(a.Cfg.TokenFile(), rt.GetToken()); err != nil {
					ack.Ok, ack.Error = false, err.Error()
					a.Log.Printf("could not store the rotated agent token: %v", err)
				} else {
					a.Log.Printf("agent token rotated by Astronomican and stored in %s", a.Cfg.TokenFile())
				}
				send(&agentv1.AgentMessage{Payload: &agentv1.AgentMessage_TokenAck{TokenAck: ack}})
			case *agentv1.ServerMessage_Disconnect:
				a.Log.Printf("server closed the stream: %s", p.Disconnect.GetReason())
			case *agentv1.ServerMessage_Welcome:
			}
		}
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		return nil
	}
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}
