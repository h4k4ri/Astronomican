package agents

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/agentpki"
	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

const agentServicePrefix = "/" + "astronomican.agent.v1.AgentService" + "/"

// identity is the authenticated agent behind an AgentService call.
type identity struct {
	agent     *Agent
	serial    string
	tokenHash string // HMAC of the presented token, never the token
	notAfter  time.Time
}

type identityKey struct{}

// NewGRPCServer builds the agent gateway: TLS 1.3, optional client cert at
// the TLS layer, mandatory and checked against the database for every
// AgentService call.
func NewGRPCServer(svc *Service) *grpc.Server {
	srv := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(svc.ca.ServerTLSConfig())),
		grpc.UnaryInterceptor(svc.unaryAuth),
		grpc.StreamInterceptor(svc.streamAuth),
		grpc.MaxRecvMsgSize(1<<20),
		grpc.KeepaliveParams(keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}),
	)
	g := &gateway{svc: svc}
	agentv1.RegisterEnrollmentServiceServer(srv, g)
	agentv1.RegisterAgentServiceServer(srv, g)
	return srv
}

// errAuth is the single answer to any authentication failure: it does not
// say whether the certificate or the token was wrong.
var errAuth = status.Error(codes.Unauthenticated, ErrAuthFailed.Error())

// bearerTokenHash returns the HMAC of the "authorization: Bearer psa_..."
// metadata value, or "" when it is missing or malformed.
func (s *Service) bearerTokenHash(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	vals := md.Get("authorization")
	if len(vals) != 1 {
		return ""
	}
	tok, ok := strings.CutPrefix(vals[0], "Bearer ")
	if !ok || !strings.HasPrefix(tok, agentTokenPrefix) || len(tok) > 128 {
		return ""
	}
	return s.hashAgentToken(tok)
}

// authenticate requires BOTH a verified client certificate and the bearer
// token of the same agent (the token is looked up on the agent named by the
// certificate's URI SAN, so another agent's token never matches).
func (s *Service) authenticate(ctx context.Context) (*identity, error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, errAuth
	}
	tlsInfo, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(tlsInfo.State.VerifiedChains) == 0 || len(tlsInfo.State.VerifiedChains[0]) == 0 {
		return nil, errAuth
	}
	leaf := tlsInfo.State.VerifiedChains[0][0]
	if !hasClientAuth(leaf) {
		return nil, errAuth
	}
	agentID, err := agentpki.AgentIDFromCert(leaf)
	if err != nil {
		return nil, errAuth
	}
	serial := SerialHex(leaf.SerialNumber)
	tokenHash := s.bearerTokenHash(ctx)
	agent, reason, err := s.Authenticate(ctx, agentID, serial, tokenHash)
	if err != nil {
		s.audit(ctx, audit.Entry{
			Kind: "agent", Action: "agent.auth.denied", Success: false,
			Target: "agent/" + agentID, ClientIP: peerIP(ctx), Error: reason,
		})
		if errors.Is(err, ErrAgentRevoked) {
			// The certificate already proved who this is; telling a revoked
			// agent so lets it stop retrying.
			return nil, status.Error(codes.PermissionDenied, "agent revoked")
		}
		if !errors.Is(err, ErrAuthFailed) {
			s.log.Warn("agents: authentication lookup failed: %v", err)
			return nil, status.Error(codes.Unavailable, "temporarily unavailable")
		}
		return nil, errAuth
	}
	return &identity{agent: agent, serial: serial, tokenHash: tokenHash, notAfter: leaf.NotAfter}, nil
}

func hasClientAuth(c *x509.Certificate) bool {
	for _, u := range c.ExtKeyUsage {
		if u == x509.ExtKeyUsageClientAuth {
			return true
		}
	}
	return false
}

func (s *Service) unaryAuth(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if strings.HasPrefix(info.FullMethod, agentServicePrefix) {
		id, err := s.authenticate(ctx)
		if err != nil {
			return nil, err
		}
		ctx = context.WithValue(ctx, identityKey{}, id)
	}
	return handler(ctx, req)
}

type authedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (a *authedStream) Context() context.Context { return a.ctx }

func (s *Service) streamAuth(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	// Every stream is an AgentService stream; refuse anything else unauthenticated.
	id, err := s.authenticate(ss.Context())
	if err != nil {
		return err
	}
	return handler(srv, &authedStream{ServerStream: ss, ctx: context.WithValue(ss.Context(), identityKey{}, id)})
}

type gateway struct {
	agentv1.UnimplementedEnrollmentServiceServer
	agentv1.UnimplementedAgentServiceServer
	svc *Service
}

func peerIP(ctx context.Context) string {
	if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
		return hostOnly(p.Addr.String())
	}
	return ""
}

func (g *gateway) Enroll(ctx context.Context, req *agentv1.EnrollRequest) (*agentv1.EnrollResponse, error) {
	res, err := g.svc.Enroll(ctx, req, peerIP(ctx))
	if err != nil {
		if errors.Is(err, ErrTokenInvalid) {
			return nil, status.Error(codes.PermissionDenied, ErrTokenInvalid.Error())
		}
		g.svc.log.Warn("agents: enrollment from %s failed: %v", peerIP(ctx), err)
		return nil, status.Error(codes.InvalidArgument, "enrollment failed")
	}
	return res, nil
}

func (g *gateway) Renew(ctx context.Context, req *agentv1.RenewRequest) (*agentv1.RenewResponse, error) {
	id, _ := ctx.Value(identityKey{}).(*identity)
	if id == nil {
		return nil, status.Error(codes.Unauthenticated, "client certificate required")
	}
	res, err := g.svc.Renew(ctx, id.agent.ID, req.GetCsrDer())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return res, nil
}

// Connect runs one agent control stream.
func (g *gateway) Connect(stream agentv1.AgentService_ConnectServer) error {
	s := g.svc
	id, _ := stream.Context().Value(identityKey{}).(*identity)
	if id == nil {
		return status.Error(codes.Unauthenticated, "client certificate required")
	}
	agent := id.agent

	// The first message must be Hello, promptly.
	first, err := recvWithTimeout(stream, 15*time.Second)
	if err != nil {
		return err
	}
	hello := first.GetHello()
	if hello == nil {
		return status.Error(codes.InvalidArgument, "first message must be hello")
	}
	if hello.GetAgentId() != agent.ID {
		return status.Error(codes.PermissionDenied, "agent id does not match the certificate")
	}
	if hello.GetNodeName() != "" && agent.NodeName != "" && hello.GetNodeName() != agent.NodeName {
		return status.Errorf(codes.FailedPrecondition, "agent is bound to node %q but runs on %q", agent.NodeName, hello.GetNodeName())
	}

	ctx, cancel := context.WithCancelCause(stream.Context())
	defer cancel(nil)
	conn := newAgentConn(agent.ID, id.serial, cancel)
	s.hub.register(conn)
	ip := peerIP(stream.Context())
	s.markSeen(agent.ID, "online", hello.GetHostname(), hello.GetVersion(), ip)
	s.log.Info("agents: agent %s (%s) connected from %s", agent.ID, agent.NodeName, ip)

	defer func() {
		if s.hub.unregister(conn) {
			s.markSeen(agent.ID, "offline", "", "", "")
		}
		conn.shutdown(ErrAgentDisconnected)
	}()

	interval := s.opts.HeartbeatInterval
	renew := time.Until(id.notAfter) < s.opts.CertTTL/3
	welcome := &agentv1.ServerMessage{Payload: &agentv1.ServerMessage_Welcome{Welcome: &agentv1.Welcome{
		HeartbeatIntervalSeconds: int32(interval / time.Second),
		RenewCertificate:         renew,
	}}}
	if interval < time.Second {
		welcome.GetWelcome().HeartbeatIntervalSeconds = 1
	}
	if err := stream.Send(welcome); err != nil {
		return err
	}

	var wg sync.WaitGroup
	// Sender: the only goroutine that calls stream.Send from here on.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case m := <-conn.out:
				if err := stream.Send(m); err != nil {
					cancel(err)
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	// Receiver.
	lastSeen := make(chan struct{}, 1)
	go func() {
		for {
			m, err := stream.Recv()
			if err != nil {
				cancel(err)
				return
			}
			select {
			case lastSeen <- struct{}{}:
			default:
			}
			if ack := m.GetTokenAck(); ack != nil {
				s.handleTokenAck(agent.ID, ack)
				continue
			}
			// Heartbeats only refresh lastSeen; job messages go to their waiter.
			conn.route(m)
		}
	}()

	// Watchdog: heartbeats, certificate expiry, revocation.
	tick := time.NewTicker(interval)
	defer tick.Stop()
	last := time.Now()
	lastPersist := time.Now()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			cause := context.Cause(ctx)
			var kick *kickError
			if errors.As(cause, &kick) {
				// Tell the agent why before closing; the stream is still open.
				_ = stream.Send(&agentv1.ServerMessage{Payload: &agentv1.ServerMessage_Disconnect{Disconnect: &agentv1.Disconnect{Reason: kick.reason}}})
				s.log.Info("agents: agent %s disconnected: %s", agent.ID, kick.reason)
				if strings.Contains(kick.reason, "revoked") {
					return status.Error(codes.PermissionDenied, kick.reason)
				}
				return status.Error(codes.Aborted, kick.reason)
			}
			if stream.Context().Err() != nil {
				return stream.Context().Err()
			}
			return nil
		case <-lastSeen:
			last = time.Now()
			if time.Since(lastPersist) >= 30*time.Second {
				lastPersist = time.Now()
				s.markSeen(agent.ID, "online", "", "", "")
			}
		case <-tick.C:
			if time.Since(last) > 3*interval {
				conn.kick("heartbeat timeout")
				continue
			}
			if time.Now().After(id.notAfter) {
				conn.kick("certificate expired")
				continue
			}
			if _, _, err := s.Authenticate(ctx, agent.ID, id.serial, id.tokenHash); err != nil {
				if errors.Is(err, ErrAgentRevoked) {
					conn.kick("agent revoked")
				} else if errors.Is(err, ErrAuthFailed) {
					// e.g. the token this stream presented was rotated out:
					// the agent reconnects with the token in its file.
					conn.kick("credentials changed, reconnect")
				}
			}
		}
	}
}

func (s *Service) markSeen(agentID, status, hostname, version, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.store.SetAgentSeen(ctx, agentID, status, clip(hostname, 255), clip(version, 64), clip(ip, 64), s.opts.Now()); err != nil {
		s.log.Warn("agents: update %s: %v", agentID, err)
	}
}

func recvWithTimeout(stream agentv1.AgentService_ConnectServer, d time.Duration) (*agentv1.AgentMessage, error) {
	type res struct {
		m   *agentv1.AgentMessage
		err error
	}
	ch := make(chan res, 1)
	go func() {
		m, err := stream.Recv()
		ch <- res{m, err}
	}()
	select {
	case r := <-ch:
		return r.m, r.err
	case <-time.After(d):
		return nil, status.Error(codes.DeadlineExceeded, "no hello received")
	}
}

// Serve listens on addr and serves the gateway until ctx is done.
func Serve(ctx context.Context, srv *grpc.Server, addr string) error {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		stopped := make(chan struct{})
		go func() { srv.GracefulStop(); close(stopped) }()
		select {
		case <-stopped:
		case <-time.After(5 * time.Second):
			srv.Stop()
		}
	}()
	return srv.Serve(lis)
}
