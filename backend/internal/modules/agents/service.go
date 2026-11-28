package agents

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
)

const tokenPrefix = "pxa_"

// agentTokenPrefix marks an agent's own bearer token (not the enrollment token).
const agentTokenPrefix = "psa_"

// AgentTokenFile is where install.sh/enroll put the agent token on the node.
const AgentTokenFile = "/etc/astronomican-agent/agent-token.secret"

// ErrAuthFailed is the only answer a client gets when its token or
// certificate does not check out; the reason goes to the audit log.
var ErrAuthFailed = errors.New("authentication failed")

func randomToken(prefix string) (string, error) {
	raw := make([]byte, 32) // 256 bits
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// hashAgentToken is HMAC-SHA256(TokenKey, token), hex.
func (s *Service) hashAgentToken(token string) string {
	mac := hmac.New(sha256.New, s.opts.TokenKey)
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

// tokenMatches compares the presented token's hash with the agent's current
// token and, during a grace period, the previous one (constant time).
func (s *Service) tokenMatches(a *Agent, presentedHash string, now time.Time) bool {
	if presentedHash == "" || a.TokenHash == "" {
		return false
	}
	ok := hmac.Equal([]byte(presentedHash), []byte(a.TokenHash))
	if a.PrevTokenHash != "" && a.PrevTokenExpiresAt != nil && now.Before(*a.PrevTokenExpiresAt) {
		ok = hmac.Equal([]byte(presentedHash), []byte(a.PrevTokenHash)) || ok
	}
	return ok
}

type Options struct {
	// PublicAddr is the host:port agents dial (shown in the enroll command).
	PublicAddr string
	// CertTTL is the lifetime of agent client certificates.
	CertTTL time.Duration
	// HeartbeatInterval is how often agents must send a heartbeat; a stream
	// silent for 3 intervals is closed.
	HeartbeatInterval time.Duration
	Audit             audit.Recorder
	Now               func() time.Time
	// TokenKey is the HMAC-SHA256 key agent tokens are hashed with (derived
	// from ENCRYPTION_KEY). Required.
	TokenKey []byte
	// TokenGrace is how long a rotated-out token stays valid (default 15 min).
	TokenGrace time.Duration
}

type Service struct {
	store Store
	ca    *CA
	hub   *Hub
	opts  Options
	log   *logger.Logger
}

func NewService(store Store, ca *CA, opts Options) *Service {
	if opts.CertTTL <= 0 {
		opts.CertTTL = 30 * 24 * time.Hour
	}
	if opts.HeartbeatInterval <= 0 {
		opts.HeartbeatInterval = 15 * time.Second
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.TokenGrace <= 0 {
		opts.TokenGrace = 15 * time.Minute
	}
	if len(opts.TokenKey) == 0 {
		panic("agents: Options.TokenKey is required")
	}
	return &Service{store: store, ca: ca, hub: NewHub(), opts: opts, log: logger.New()}
}

func (s *Service) Hub() *Hub { return s.hub }

func (s *Service) CA() *CA { return s.ca }

// Recover is called once at startup: no stream survives a restart.
func (s *Service) Recover(ctx context.Context) {
	if err := s.store.MarkAllOffline(ctx); err != nil {
		s.log.Warn("agents: mark offline: %v", err)
	}
	if n, err := s.store.FailInterruptedJobs(ctx); err != nil {
		s.log.Warn("agents: close interrupted jobs: %v", err)
	} else if n > 0 {
		s.log.Warn("agents: closed %d agent jobs interrupted by a restart", n)
	}
}

func (s *Service) CAInfo() CAInfo {
	return CAInfo{Fingerprint: s.ca.Fingerprint(), NotAfter: s.ca.Certificate().NotAfter, Server: s.opts.PublicAddr}
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ------------------------------------------------------------- enrollment

func (s *Service) CreateEnrollmentToken(ctx context.Context, userID string, req CreateEnrollmentTokenRequest) (*CreateEnrollmentTokenResponse, error) {
	nodeID := strings.TrimSpace(req.NodeID)
	if _, err := uuid.Parse(nodeID); err != nil {
		return nil, errors.New("node_id is required")
	}
	ttl := req.TTLMinutes
	if ttl <= 0 {
		ttl = 60
	}
	if ttl > 24*60 {
		return nil, errors.New("ttl_minutes must be at most 1440")
	}
	token, err := randomToken(tokenPrefix)
	if err != nil {
		return nil, err
	}
	t := &EnrollmentToken{
		TokenHash:   hashToken(token),
		TokenPrefix: token[:len(tokenPrefix)+6],
		NodeID:      nodeID,
		ExpiresAt:   s.opts.Now().Add(time.Duration(ttl) * time.Minute).UTC(),
		CreatedBy:   userID,
	}
	if err := s.store.CreateEnrollmentToken(ctx, t); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, errors.New("node not found")
		}
		return nil, err
	}
	fp := s.ca.Fingerprint()
	enroll := fmt.Sprintf("astronomican-agent enroll --server %s --token %s --ca-fingerprint %s", s.opts.PublicAddr, token, fp)
	install := fmt.Sprintf("sh install.sh --server %s --token %s --ca-fingerprint %s", s.opts.PublicAddr, token, fp)
	return &CreateEnrollmentTokenResponse{
		Token: token, Enrollment: t, Server: s.opts.PublicAddr, CAFingerprint: fp,
		EnrollCommand: enroll, InstallCommand: install,
	}, nil
}

func (s *Service) ListEnrollmentTokens(ctx context.Context) ([]EnrollmentToken, error) {
	return s.store.ListEnrollmentTokens(ctx)
}

func (s *Service) DeleteEnrollmentToken(ctx context.Context, id string) error {
	return s.store.DeleteEnrollmentToken(ctx, id)
}

// Enroll validates a one-time token and signs the agent's CSR.
func (s *Service) Enroll(ctx context.Context, req *agentv1.EnrollRequest, peerIP string) (*agentv1.EnrollResponse, error) {
	token := strings.TrimSpace(req.GetToken())
	if !strings.HasPrefix(token, tokenPrefix) || len(token) > 128 {
		return nil, ErrTokenInvalid
	}
	hash := hashToken(token)
	now := s.opts.Now()
	peek, err := s.store.PeekEnrollmentToken(ctx, hash, now)
	if err != nil {
		return nil, err
	}
	agentID := uuid.NewString()
	der, serial, notAfter, err := s.ca.SignAgentCSR(req.GetCsrDer(), agentID, s.opts.CertTTL)
	if err != nil {
		return nil, err
	}
	agentToken, err := randomToken(agentTokenPrefix)
	if err != nil {
		return nil, err
	}
	agent := &Agent{
		ID:           agentID,
		Hostname:     clip(req.GetHostname(), 255),
		Version:      clip(req.GetVersion(), 64),
		CertSerial:   serial,
		CertNotAfter: notAfter.UTC(),
		TokenHash:    s.hashAgentToken(agentToken),
	}
	if err := s.store.ConsumeEnrollmentToken(ctx, hash, now, agent); err != nil {
		return nil, err
	}
	s.audit(ctx, audit.Entry{
		UserID: agent.CreatedBy, Kind: "agent", Action: "agent.enroll", Success: true,
		Target: "node/" + peek.NodeName + " agent/" + agentID, ClientIP: peerIP,
		Params: map[string]any{"hostname": agent.Hostname, "version": agent.Version, "cert_serial": serial},
	})
	return &agentv1.EnrollResponse{
		AgentId:        agentID,
		CertificateDer: der,
		CaDer:          s.ca.DER(),
		NotAfterUnix:   notAfter.Unix(),
		NodeName:       peek.NodeName,
		AgentToken:     agentToken,
	}, nil
}

// Renew issues a new certificate to an authenticated agent.
func (s *Service) Renew(ctx context.Context, agentID string, csrDER []byte) (*agentv1.RenewResponse, error) {
	der, serial, notAfter, err := s.ca.SignAgentCSR(csrDER, agentID, s.opts.CertTTL)
	if err != nil {
		return nil, err
	}
	if err := s.store.RotateAgentCert(ctx, agentID, serial, notAfter.UTC()); err != nil {
		return nil, err
	}
	s.audit(ctx, audit.Entry{Kind: "agent", Action: "agent.renew", Success: true, Target: "agent/" + agentID,
		Params: map[string]any{"cert_serial": serial, "not_after": notAfter.UTC()}})
	return &agentv1.RenewResponse{CertificateDer: der, NotAfterUnix: notAfter.Unix()}, nil
}

// Authenticate checks a verified client certificate together with the
// agent's bearer token: the agent must exist and not be revoked, the serial
// must be the current one (or the previous, unexpired one) and the token must
// be this agent's current token (or the previous one during its grace
// period). Every failure except revocation is ErrAuthFailed; the reason is
// returned separately for the audit log.
func (s *Service) Authenticate(ctx context.Context, agentID, serial, tokenHash string) (*Agent, string, error) {
	a, err := s.store.GetAgent(ctx, agentID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, "unknown agent", ErrAuthFailed
		}
		return nil, "lookup: " + err.Error(), err
	}
	if a.Revoked {
		return nil, "agent revoked", ErrAgentRevoked
	}
	now := s.opts.Now()
	switch {
	case serial == a.CertSerial:
	case serial != "" && serial == a.PrevCertSerial && a.PrevCertNotAfter != nil && now.Before(*a.PrevCertNotAfter):
	default:
		return nil, "certificate superseded", ErrAuthFailed
	}
	if !s.tokenMatches(a, tokenHash, now) {
		if tokenHash == "" {
			return nil, "token missing", ErrAuthFailed
		}
		return nil, "token mismatch", ErrAuthFailed
	}
	return a, "", nil
}

// RotateToken issues a new agent token. The previous one stays valid for the
// grace period; when the agent is online and deliver is true the new token is
// pushed over its stream and the old one is kept until the agent
// acknowledges (bounded by 24 h).
func (s *Service) RotateToken(ctx context.Context, id, userID string, req RotateTokenRequest) (*RotateTokenResponse, error) {
	a, err := s.GetAgent(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.Revoked {
		return nil, ErrAgentRevoked
	}
	grace := s.opts.TokenGrace
	if req.GraceMinutes < 0 || req.GraceMinutes > 24*60 {
		return nil, errors.New("grace_minutes must be between 0 and 1440")
	}
	if req.GraceMinutes > 0 {
		grace = time.Duration(req.GraceMinutes) * time.Minute
	}
	deliver := req.Deliver == nil || *req.Deliver
	token, err := randomToken(agentTokenPrefix)
	if err != nil {
		return nil, err
	}
	now := s.opts.Now()
	hash := s.hashAgentToken(token)

	delivery := "manual"
	var prevExpires *time.Time
	if grace > 0 {
		t := now.Add(grace)
		prevExpires = &t
	}
	rotationID := ""
	conn := s.hub.get(id)
	if deliver && conn != nil {
		delivery = "stream_pending"
		rotationID = uuid.NewString()
		keep := grace
		if keep < 24*time.Hour {
			keep = 24 * time.Hour
		}
		t := now.Add(keep)
		prevExpires = &t
	}
	if err := s.store.RotateAgentToken(ctx, id, hash, prevExpires, delivery, rotationID, userID, now); err != nil {
		return nil, err
	}
	if delivery == "stream_pending" {
		sendCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := conn.send(sendCtx, &agentv1.ServerMessage{Payload: &agentv1.ServerMessage_RotateToken{RotateToken: &agentv1.RotateToken{RotationId: rotationID, Token: token}}})
		cancel()
		if err != nil {
			// Not delivered: fall back to manual with the normal grace period.
			delivery, rotationID, prevExpires = "manual", "", nil
			if grace > 0 {
				t := now.Add(grace)
				prevExpires = &t
			}
			if err := s.store.RotateAgentToken(ctx, id, hash, prevExpires, delivery, "", userID, now); err != nil {
				return nil, err
			}
		}
	}
	s.audit(ctx, audit.Entry{
		UserID: userID, Kind: "agent", Action: "agent.token.rotate", Success: true, Target: "node/" + a.NodeName + " agent/" + id,
		Params: map[string]any{"delivery": delivery, "grace_minutes": int(grace / time.Minute)},
	})
	return &RotateTokenResponse{
		Token:         token,
		Delivery:      delivery,
		GraceUntil:    prevExpires,
		TokenFile:     AgentTokenFile,
		UpdateCommand: fmt.Sprintf("printf '%%s\n' '%s' | install -m 600 -o root -g root /dev/stdin %s", token, AgentTokenFile),
	}, nil
}

// handleTokenAck records the agent's answer to a streamed rotation.
func (s *Service) handleTokenAck(agentID string, ack *agentv1.TokenAck) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	entry := audit.Entry{Kind: "agent", Action: "agent.token.ack", Target: "agent/" + agentID,
		Params: map[string]any{"rotation_id": clip(ack.GetRotationId(), 64)}}
	if !ack.GetOk() {
		entry.Error = clip(ack.GetError(), 500)
		s.audit(ctx, entry)
		s.log.Warn("agents: agent %s could not store its rotated token: %s", agentID, entry.Error)
		return
	}
	if _, err := uuid.Parse(ack.GetRotationId()); err != nil {
		return
	}
	ok, err := s.store.AckAgentToken(ctx, agentID, ack.GetRotationId(), s.opts.Now())
	if err != nil {
		s.log.Warn("agents: token ack for %s: %v", agentID, err)
		return
	}
	entry.Success = ok
	s.audit(ctx, entry)
}

// ------------------------------------------------------------- agents

func (s *Service) ListAgents(ctx context.Context) ([]Agent, error) {
	list, err := s.store.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Online = !list[i].Revoked && s.hub.Online(list[i].ID)
		s.tokenFlags(&list[i])
	}
	return list, nil
}

func (s *Service) GetAgent(ctx context.Context, id string) (*Agent, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	a, err := s.store.GetAgent(ctx, id)
	if err != nil {
		return nil, err
	}
	a.Online = !a.Revoked && s.hub.Online(a.ID)
	s.tokenFlags(a)
	return a, nil
}

func (s *Service) tokenFlags(a *Agent) {
	a.HasToken = a.TokenHash != ""
	a.TokenGraceActive = a.PrevTokenHash != "" && a.PrevTokenExpiresAt != nil && s.opts.Now().Before(*a.PrevTokenExpiresAt)
	if !a.TokenGraceActive {
		a.PrevTokenExpiresAt = nil
	}
}

// Revoke marks the agent revoked and closes its stream; its certificate is
// refused from then on.
func (s *Service) Revoke(ctx context.Context, id, userID string) error {
	if _, err := s.GetAgent(ctx, id); err != nil {
		return err
	}
	if err := s.store.RevokeAgent(ctx, id, userID, s.opts.Now()); err != nil {
		return err
	}
	s.hub.Kick(id, "agent revoked")
	return nil
}

func (s *Service) DeleteAgent(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return ErrNotFound
	}
	return s.store.DeleteAgent(ctx, id)
}

func (s *Service) ListJobs(ctx context.Context, agentID string, limit int) ([]AgentJob, error) {
	if agentID != "" {
		if _, err := uuid.Parse(agentID); err != nil {
			return nil, ErrNotFound
		}
	}
	return s.store.ListAgentJobs(ctx, agentID, limit)
}

// OnlineAgentForNode returns the node's active agent if it is connected.
func (s *Service) OnlineAgentForNode(ctx context.Context, connectionID, nodeName string) (*Agent, error) {
	a, err := s.store.ActiveAgentForNode(ctx, connectionID, nodeName)
	if err != nil {
		return nil, err
	}
	if !s.hub.Online(a.ID) {
		return nil, ErrAgentOffline
	}
	a.Online = true
	return a, nil
}

// ------------------------------------------------------------- jobs

// JobMeta describes a dispatch for the job record and the audit log.
type JobMeta struct {
	UserID         string
	CloudInitJobID string
}

// JobType names the spec carried by a JobRequest.
func JobType(req *agentv1.JobRequest) string {
	switch req.GetSpec().(type) {
	case *agentv1.JobRequest_ImageDownload:
		return "image_download"
	case *agentv1.JobRequest_ImageList:
		return "image_list"
	case *agentv1.JobRequest_ImageDelete:
		return "image_delete"
	case *agentv1.JobRequest_TemplateCreate:
		return "template_create"
	case *agentv1.JobRequest_TemplateDelete:
		return "template_delete"
	case *agentv1.JobRequest_VmDeploy:
		return "vm_deploy"
	case *agentv1.JobRequest_VmPower:
		return "vm_power"
	case *agentv1.JobRequest_VmDelete:
		return "vm_delete"
	}
	return ""
}

// redactedParams is the job description stored and audited: no passwords.
func redactedParams(req *agentv1.JobRequest) map[string]any {
	switch sp := req.GetSpec().(type) {
	case *agentv1.JobRequest_ImageDownload:
		return map[string]any{"url": sp.ImageDownload.GetUrl(), "checksum": sp.ImageDownload.GetChecksum(), "file_name": sp.ImageDownload.GetFileName()}
	case *agentv1.JobRequest_ImageDelete:
		return map[string]any{"file_name": sp.ImageDelete.GetFileName()}
	case *agentv1.JobRequest_TemplateCreate:
		t := sp.TemplateCreate
		return map[string]any{"vmid": t.GetVmid(), "name": t.GetName(), "source_url": t.GetSourceUrl(), "checksum": t.GetChecksum(), "target_storage": t.GetTargetStorage()}
	case *agentv1.JobRequest_TemplateDelete:
		return map[string]any{"vmid": sp.TemplateDelete.GetVmid()}
	case *agentv1.JobRequest_VmDeploy:
		d := sp.VmDeploy
		return map[string]any{"vmid": d.GetVmid(), "name": d.GetName(), "source_volume_id": d.GetSourceVolumeId(),
			"target_storage": d.GetTargetStorage(), "disk_gb": d.GetDiskGb(), "ci_user": d.GetCiUser(),
			"ci_password_set": d.GetCiPassword() != ""}
	case *agentv1.JobRequest_VmPower:
		return map[string]any{"vmid": sp.VmPower.GetVmid(), "action": sp.VmPower.GetAction().String()}
	case *agentv1.JobRequest_VmDelete:
		return map[string]any{"vmid": sp.VmDelete.GetVmid(), "purge": sp.VmDelete.GetPurge()}
	}
	return map[string]any{}
}

// ErrNotDispatched wraps errors raised before the agent received the job.
var ErrNotDispatched = errors.New("job was not sent to the agent")

// RunJob sends a job to a connected agent and waits for its result,
// recording it in agent_jobs and the audit log. onUpdate (optional) sees every
// progress update. A nil error means the agent answered; check
// result.Success for the outcome.
func (s *Service) RunJob(ctx context.Context, agentID string, req *agentv1.JobRequest, meta JobMeta, onUpdate func(*agentv1.JobUpdate)) (*agentv1.JobResult, error) {
	typ := JobType(req)
	if typ == "" {
		return nil, fmt.Errorf("%w: unknown job type", ErrNotDispatched)
	}
	agent, err := s.store.GetAgent(ctx, agentID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotDispatched, err)
	}
	if agent.Revoked {
		return nil, fmt.Errorf("%w: %v", ErrNotDispatched, ErrAgentRevoked)
	}
	conn := s.hub.get(agentID)
	if conn == nil {
		return nil, fmt.Errorf("%w: %v", ErrNotDispatched, ErrAgentOffline)
	}

	params := redactedParams(req)
	job := &AgentJob{AgentID: agentID, Type: typ, Status: "pending", CloudInitJobID: meta.CloudInitJobID, Params: params, CreatedBy: meta.UserID}
	if err := s.store.CreateAgentJob(ctx, job); err != nil {
		return nil, fmt.Errorf("%w: record job: %v", ErrNotDispatched, err)
	}
	req.JobId = job.ID
	if req.TimeoutSeconds <= 0 {
		req.TimeoutSeconds = 3600
	}

	s.audit(ctx, audit.Entry{
		UserID: meta.UserID, Kind: "agent", Action: "agent.job." + typ, Success: true,
		Target: "node/" + agent.NodeName + " agent/" + agentID + " job/" + job.ID, Params: params,
	})

	pending, err := conn.addJob(job.ID)
	if err == nil {
		err = conn.send(ctx, &agentv1.ServerMessage{Payload: &agentv1.ServerMessage_JobRequest{JobRequest: req}})
	}
	if err != nil {
		conn.removeJob(job.ID)
		s.finishJob(job, false, "", "", err.Error())
		return nil, fmt.Errorf("%w: %v", ErrNotDispatched, err)
	}
	defer conn.removeJob(job.ID)

	now := s.opts.Now()
	job.Status = "running"
	job.StartedAt = &now
	s.saveJob(job)

	timeout := time.NewTimer(time.Duration(req.TimeoutSeconds)*time.Second + 30*time.Second)
	defer timeout.Stop()
	for {
		select {
		case ev := <-pending.events:
			if u := ev.update; u != nil {
				job.Stage = clip(u.GetStage(), 40)
				job.Message = clip(u.GetMessage(), 2000)
				job.Progress = clampProgress(int(u.GetProgress()))
				if u.GetUpid() != "" {
					job.UPID = clip(u.GetUpid(), 512)
				}
				s.saveJob(job)
				if onUpdate != nil {
					onUpdate(u)
				}
			} else if l := ev.log; l != nil {
				s.log.Info("agent %s job %s: %s", agentID, job.ID, clip(l.GetLine(), 2000))
			}
		case res := <-pending.result:
			// Drain progress that arrived before the result.
			for len(pending.events) > 0 {
				if ev := <-pending.events; ev.update != nil && onUpdate != nil {
					onUpdate(ev.update)
				}
			}
			if res.GetStage() != "" {
				job.Stage = clip(res.GetStage(), 40)
			}
			s.finishJob(job, res.GetSuccess(), res.GetUpid(), "", res.GetError())
			return res, nil
		case <-pending.done:
			s.finishJob(job, false, "", "", pending.err.Error())
			return nil, pending.err
		case <-timeout.C:
			_ = conn.send(context.Background(), cancelMsg(job.ID))
			s.finishJob(job, false, "", "", "timed out waiting for the agent")
			return nil, errors.New("timed out waiting for the agent")
		case <-ctx.Done():
			_ = conn.send(context.Background(), cancelMsg(job.ID))
			s.finishJob(job, false, "", "", "cancelled: "+ctx.Err().Error())
			return nil, ctx.Err()
		}
	}
}

func cancelMsg(jobID string) *agentv1.ServerMessage {
	return &agentv1.ServerMessage{Payload: &agentv1.ServerMessage_CancelJob{CancelJob: &agentv1.CancelJob{JobId: jobID}}}
}

func (s *Service) finishJob(job *AgentJob, success bool, upid, message, errMsg string) {
	now := s.opts.Now()
	job.FinishedAt = &now
	if upid != "" {
		job.UPID = clip(upid, 512)
	}
	if message != "" {
		job.Message = message
	}
	if success {
		job.Status = "completed"
		job.Progress = 100
	} else {
		job.Status = "failed"
		job.ErrorMessage = clip(errMsg, 4000)
	}
	s.saveJob(job)
}

func (s *Service) saveJob(job *AgentJob) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.store.UpdateAgentJob(ctx, job); err != nil {
		s.log.Warn("agents: update job %s: %v", job.ID, err)
	}
}

func (s *Service) audit(ctx context.Context, e audit.Entry) {
	if s.opts.Audit == nil {
		return
	}
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = s.opts.Audit.Record(actx, e)
}

// ------------------------------------------------------------- image cache

func (s *Service) ListImages(ctx context.Context, agentID, userID string) ([]*agentv1.CachedImage, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res, err := s.RunJob(ctx, agentID, &agentv1.JobRequest{TimeoutSeconds: 90, Spec: &agentv1.JobRequest_ImageList{ImageList: &agentv1.ImageListSpec{}}}, JobMeta{UserID: userID}, nil)
	if err != nil {
		return nil, err
	}
	if !res.GetSuccess() {
		return nil, errors.New(res.GetError())
	}
	return res.GetImages(), nil
}

func (s *Service) DeleteImage(ctx context.Context, agentID, userID, fileName string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res, err := s.RunJob(ctx, agentID, &agentv1.JobRequest{TimeoutSeconds: 60, Spec: &agentv1.JobRequest_ImageDelete{ImageDelete: &agentv1.ImageDeleteSpec{FileName: fileName}}}, JobMeta{UserID: userID}, nil)
	if err != nil {
		return err
	}
	if !res.GetSuccess() {
		return errors.New(res.GetError())
	}
	return nil
}

// DownloadImage starts a cache download in the background; progress is in
// the agent job list.
func (s *Service) DownloadImage(ctx context.Context, agentID, userID string, req DownloadImageRequest) error {
	u := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return errors.New("url must be http or https")
	}
	if !s.hub.Online(agentID) {
		return ErrAgentOffline
	}
	spec := &agentv1.ImageDownloadSpec{Url: u, Checksum: strings.TrimSpace(req.Checksum), FileName: strings.TrimSpace(req.FileName)}
	go func() {
		bg, cancel := context.WithTimeout(context.Background(), 3*time.Hour)
		defer cancel()
		if _, err := s.RunJob(bg, agentID, &agentv1.JobRequest{TimeoutSeconds: 3 * 3600, Spec: &agentv1.JobRequest_ImageDownload{ImageDownload: spec}}, JobMeta{UserID: userID}, nil); err != nil {
			s.log.Warn("agents: image download on %s: %v", agentID, err)
		}
	}()
	return nil
}

// ------------------------------------------------------------- helpers

func clip(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	if len(s) > n {
		return s[:n]
	}
	return s
}

func clampProgress(p int) int {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

func hostOnly(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}
