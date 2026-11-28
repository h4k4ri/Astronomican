package robots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/h4k4ri/astronomican/backend/internal/modules/proxmox"
	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/pveread"
)

var (
	ErrNotFound       = errors.New("robô não encontrado")
	ErrAlreadyRunning = errors.New("este robô já está em execução")
	ErrNoTargets      = errors.New("nenhuma conexão Proxmox ativa para verificar")
)

// ValidationError is a 400.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return &ValidationError{Msg: fmt.Sprintf(format, a...)} }

// RunTimeout bounds one whole robot run.
const RunTimeout = 5 * time.Minute

// maxConcurrentRuns bounds how many robots run at once in this process.
const maxConcurrentRuns = 3

type ConnectionLister interface {
	GetAll(ctx context.Context) ([]proxmox.Connection, error)
}

type Decrypter interface {
	Decrypt(string) (string, error)
}

// SlackSender sends a message through a given integration, whoever owns it.
type SlackSender interface {
	SendSlackByIntegrationID(ctx context.Context, integrationID, message string) error
}

// InAppNotifier creates an in-app notification for a user.
type InAppNotifier func(ctx context.Context, userID, title, message, typ string) error

type Service struct {
	repo    *Repository
	locker  *advisoryLocker
	conns   ConnectionLister
	enc     Decrypter
	slack   SlackSender
	inApp   InAppNotifier
	audit   audit.Recorder
	log     *logger.Logger
	loc     *time.Location
	timeout time.Duration

	newClient func(c proxmox.Connection, secret string) (PVE, error)

	baseCtx context.Context
	mu      sync.Mutex
	running map[string]bool
	sem     chan struct{}
	wg      sync.WaitGroup
}

type Options struct {
	Slack         SlackSender
	InApp         InAppNotifier
	Audit         audit.Recorder
	Location      *time.Location
	ClientTimeout time.Duration
}

func NewService(repo *Repository, conns ConnectionLister, enc Decrypter, log *logger.Logger, opts Options) *Service {
	s := &Service{
		repo: repo, conns: conns, enc: enc, log: log,
		slack: opts.Slack, inApp: opts.InApp, audit: opts.Audit, loc: opts.Location, timeout: opts.ClientTimeout,
		baseCtx: context.Background(),
		running: map[string]bool{},
		sem:     make(chan struct{}, maxConcurrentRuns),
	}
	if repo != nil {
		s.locker = &advisoryLocker{pool: repo.pool}
	}
	if s.loc == nil {
		s.loc = time.Local
	}
	if s.timeout <= 0 {
		s.timeout = 30 * time.Second
	}
	s.newClient = func(c proxmox.Connection, secret string) (PVE, error) {
		// Read-only by construction: non-GET requests never leave the process.
		return pveread.New(c.APIURL, c.TokenID, secret, c.Fingerprint, s.timeout)
	}
	return s
}

// SetBaseContext ties background runs to the application lifetime.
func (s *Service) SetBaseContext(ctx context.Context) { s.baseCtx = ctx }

// Wait blocks until running executions finish or ctx expires.
func (s *Service) Wait(ctx context.Context) {
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
	if s.locker != nil {
		s.locker.Close()
	}
}

func (s *Service) Location() *time.Location { return s.loc }

// ----------------------------------------------------------------- config

func (s *Service) effectiveConfig(r Robot, st *StoredConfig) ConfigView {
	schema := r.ThresholdSchema()
	v := ConfigView{
		IsEnabled:           true,
		CronExpression:      r.DefaultCron(),
		Thresholds:          DefaultThresholds(schema),
		TargetConnectionIDs: []string{},
		NotifyMinSeverity:   string(SeverityWarning),
		IsDefault:           true,
	}
	if st != nil {
		v.IsDefault = false
		v.IsEnabled = st.IsEnabled
		if strings.TrimSpace(st.CronExpression) != "" {
			v.CronExpression = st.CronExpression
		}
		v.Thresholds = MergeThresholds(schema, st.Thresholds)
		if st.TargetConnectionIDs != nil {
			v.TargetConnectionIDs = st.TargetConnectionIDs
		}
		v.NotifyIntegrationID = st.NotifyIntegrationID
		v.NotifyIntegrationName = st.NotifyIntegrationName
		if st.NotifyMinSeverity == string(SeverityCritical) {
			v.NotifyMinSeverity = st.NotifyMinSeverity
		}
		v.NotifyInApp = st.NotifyInApp
		v.UpdatedAt = st.UpdatedAt
		v.UpdatedBy = st.UpdatedBy
		v.UpdatedByName = st.UpdatedByName
	}
	if err := ValidateCron(v.CronExpression); err != nil {
		v.CronError = err.Error()
	}
	return v
}

func (s *Service) isRunning(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[id]
}

func (s *Service) view(r Robot, st *StoredConfig, last *Execution, stats *RobotStats, now time.Time) RobotView {
	cfg := s.effectiveConfig(r, st)
	v := RobotView{
		ID: r.ID(), Name: r.Name(), Description: r.Description(),
		Category: r.Category(), CategoryLabel: categoryLabels[r.Category()],
		Aliases: aliasesOf(r.ID()), DefaultCron: r.DefaultCron(), ThresholdSchema: r.ThresholdSchema(),
		Config: cfg, LastExecution: last,
		Running: s.isRunning(r.ID()) || (last != nil && last.Status == StatusRunning),
	}
	if stats != nil {
		v.Stats = *stats
	}
	if cfg.IsEnabled && cfg.CronError == "" {
		v.NextRunAt = NextRun(cfg.CronExpression, now.In(s.loc))
	}
	return v
}

func (s *Service) List(ctx context.Context) (*RobotsResponse, error) {
	configs, err := s.repo.GetConfigs(ctx)
	if err != nil {
		return nil, err
	}
	last, err := s.repo.LastExecutions(ctx)
	if err != nil {
		return nil, err
	}
	stats, err := s.repo.Stats(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := &RobotsResponse{Robots: []RobotView{}, Timezone: s.loc.String()}
	for _, r := range All() {
		out.Robots = append(out.Robots, s.view(r, configs[r.ID()], last[r.ID()], stats[r.ID()], now))
	}
	for _, c := range categoryOrder {
		out.Categories = append(out.Categories, CategoryView{ID: c, Label: categoryLabels[c]})
	}
	out.Total = len(out.Robots)
	return out, nil
}

func (s *Service) Get(ctx context.Context, id string) (*RobotView, error) {
	r, ok := Lookup(id)
	if !ok {
		return nil, ErrNotFound
	}
	st, err := s.repo.GetConfig(ctx, r.ID())
	if err != nil {
		return nil, err
	}
	last, err := s.repo.LastExecutions(ctx)
	if err != nil {
		return nil, err
	}
	stats, err := s.repo.Stats(ctx)
	if err != nil {
		return nil, err
	}
	v := s.view(r, st, last[r.ID()], stats[r.ID()], time.Now())
	return &v, nil
}

// UpdateConfig validates and saves a partial config update.
func (s *Service) UpdateConfig(ctx context.Context, id string, req *UpdateConfigRequest, userID, clientIP string) (*RobotView, error) {
	r, ok := Lookup(id)
	if !ok {
		return nil, ErrNotFound
	}
	st, err := s.repo.GetConfig(ctx, r.ID())
	if err != nil {
		return nil, err
	}
	cur := s.effectiveConfig(r, st)
	next := &StoredConfig{
		RobotID:             r.ID(),
		IsEnabled:           cur.IsEnabled,
		CronExpression:      cur.CronExpression,
		Thresholds:          map[string]any(cur.Thresholds),
		TargetConnectionIDs: cur.TargetConnectionIDs,
		NotifyIntegrationID: cur.NotifyIntegrationID,
		NotifyMinSeverity:   cur.NotifyMinSeverity,
		NotifyInApp:         cur.NotifyInApp,
	}
	changes := map[string]any{}

	if req.IsEnabled != nil {
		next.IsEnabled = *req.IsEnabled
		changes["is_enabled"] = *req.IsEnabled
	}
	if req.CronExpression != nil {
		expr := strings.Join(strings.Fields(*req.CronExpression), " ")
		if err := ValidateCron(expr); err != nil {
			return nil, invalid("%s", err.Error())
		}
		next.CronExpression = expr
		changes["cron_expression"] = expr
	}
	if req.Thresholds != nil {
		th, err := ValidateThresholds(r.ThresholdSchema(), req.Thresholds)
		if err != nil {
			return nil, invalid("%s", err.Error())
		}
		next.Thresholds = th
		changes["thresholds"] = th
	}
	if req.TargetConnectionIDs != nil {
		ids := []string{}
		seen := map[string]bool{}
		for _, raw := range *req.TargetConnectionIDs {
			u, err := uuid.Parse(strings.TrimSpace(raw))
			if err != nil {
				return nil, invalid("id de conexão inválido: %q", raw)
			}
			if !seen[u.String()] {
				seen[u.String()] = true
				ids = append(ids, u.String())
			}
		}
		if len(ids) > 100 {
			return nil, invalid("no máximo 100 conexões alvo")
		}
		missing, err := s.repo.MissingConnections(ctx, ids)
		if err != nil {
			return nil, err
		}
		if len(missing) > 0 {
			return nil, invalid("conexão não encontrada: %s", strings.Join(missing, ", "))
		}
		sort.Strings(ids)
		next.TargetConnectionIDs = ids
		changes["target_connection_ids"] = ids
	}
	if req.NotifyIntegrationID != nil {
		var v *string
		if err := json.Unmarshal(*req.NotifyIntegrationID, &v); err != nil {
			return nil, invalid("notify_integration_id deve ser um id ou null")
		}
		if v != nil && strings.TrimSpace(*v) != "" {
			u, err := uuid.Parse(strings.TrimSpace(*v))
			if err != nil {
				return nil, invalid("id de integração inválido")
			}
			typ, err := s.repo.IntegrationType(ctx, u.String())
			if err != nil {
				return nil, err
			}
			if typ == "" {
				return nil, invalid("integração não encontrada")
			}
			if typ != "slack" {
				return nil, invalid("apenas integrações do tipo Slack podem receber alertas")
			}
			id := u.String()
			next.NotifyIntegrationID = &id
		} else {
			next.NotifyIntegrationID = nil
		}
		changes["notify_integration_id"] = next.NotifyIntegrationID
	}
	if req.NotifyMinSeverity != nil {
		switch *req.NotifyMinSeverity {
		case string(SeverityWarning), string(SeverityCritical):
			next.NotifyMinSeverity = *req.NotifyMinSeverity
		default:
			return nil, invalid("notify_min_severity deve ser warning ou critical")
		}
		changes["notify_min_severity"] = next.NotifyMinSeverity
	}
	if req.NotifyInApp != nil {
		next.NotifyInApp = *req.NotifyInApp
		changes["notify_in_app"] = *req.NotifyInApp
	}
	if userID != "" {
		next.UpdatedBy = &userID
	}
	start := time.Now()
	saveErr := s.repo.UpsertConfig(ctx, next)
	if s.audit != nil {
		e := audit.Entry{
			Kind: "robot", Action: "robots.config.update", Target: "/robots/" + r.ID(),
			Params: changes, Success: saveErr == nil, UserID: userID, ClientIP: clientIP,
			DurationMS: int(time.Since(start).Milliseconds()),
		}
		if saveErr != nil {
			e.Error = saveErr.Error()
		}
		_ = s.audit.Record(context.WithoutCancel(ctx), e)
	}
	if saveErr != nil {
		return nil, saveErr
	}
	return s.Get(ctx, r.ID())
}

// ------------------------------------------------------------- executions

func (s *Service) GetExecution(ctx context.Context, id string) (*Execution, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	e, err := s.repo.GetExecution(ctx, id)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrNotFound
	}
	return e, nil
}

func (s *Service) ListExecutions(ctx context.Context, id string, limit, offset int, withReport bool) (*ExecutionsResponse, error) {
	r, ok := Lookup(id)
	if !ok {
		return nil, ErrNotFound
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	ids := append([]string{r.ID()}, aliasesOf(r.ID())...)
	list, total, err := s.repo.ListExecutions(ctx, ids, limit, offset, withReport)
	if err != nil {
		return nil, err
	}
	return &ExecutionsResponse{Executions: list, Total: total}, nil
}

// targets resolves the connections a robot inspects. A connection whose
// client cannot be built still becomes a target, carrying the error.
func (s *Service) targets(ctx context.Context, cfg ConfigView) ([]Target, error) {
	conns, err := s.conns.GetAll(ctx)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range cfg.TargetConnectionIDs {
		want[id] = true
	}
	var out []Target
	for _, c := range conns {
		if !c.IsActive || (len(want) > 0 && !want[c.ID]) {
			continue
		}
		t := Target{Ref: ConnectionRef{ID: c.ID, Name: c.Name}}
		secret, err := s.enc.Decrypt(c.TokenSecretEncrypted)
		if err != nil {
			t.Err = errors.New("não foi possível descriptografar o token da conexão")
		} else if t.PVE, err = s.newClient(c, secret); err != nil {
			t.Err = err
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref.Name < out[j].Ref.Name })
	return out, nil
}

// claim takes the in-process and cross-replica locks of a robot.
func (s *Service) claim(ctx context.Context, id string) (release func(), err error) {
	s.mu.Lock()
	if s.running[id] {
		s.mu.Unlock()
		return nil, ErrAlreadyRunning
	}
	s.running[id] = true
	s.mu.Unlock()
	unmark := func() {
		s.mu.Lock()
		delete(s.running, id)
		s.mu.Unlock()
	}
	if s.locker != nil {
		ok, err := s.locker.TryLock(ctx, id)
		if err != nil {
			unmark()
			return nil, fmt.Errorf("lock do robô: %w", err)
		}
		if !ok {
			unmark()
			return nil, ErrAlreadyRunning
		}
	}
	return func() {
		if s.locker != nil {
			s.locker.Unlock(id)
		}
		unmark()
	}, nil
}

// Start launches a run in the background and returns its execution record
// right away; the caller polls GET /robots/executions/{id}.
func (s *Service) Start(ctx context.Context, id, trigger, userID string) (*Execution, error) {
	return s.start(ctx, id, trigger, userID, time.Time{})
}

// start: slot, when set, is the scheduled minute; a run already recorded for
// it (by another replica) makes this a no-op returning (nil, nil).
func (s *Service) start(ctx context.Context, id, trigger, userID string, slot time.Time) (*Execution, error) {
	r, ok := Lookup(id)
	if !ok {
		return nil, ErrNotFound
	}
	st, err := s.repo.GetConfig(ctx, r.ID())
	if err != nil {
		return nil, err
	}
	cfg := s.effectiveConfig(r, st)
	targets, err := s.targets(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, ErrNoTargets
	}
	release, err := s.claim(ctx, r.ID())
	if err != nil {
		return nil, err
	}
	if !slot.IsZero() {
		done, err := s.repo.HasScheduledRunSince(ctx, r.ID(), slot)
		if err != nil || done {
			release()
			return nil, err
		}
	}
	exec, err := s.repo.CreateExecution(ctx, r.ID(), trigger, userID)
	if err != nil {
		release()
		return nil, err
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer release()
		s.sem <- struct{}{}
		defer func() { <-s.sem }()
		runCtx, cancel := context.WithTimeout(s.baseCtx, RunTimeout)
		defer cancel()
		s.execute(runCtx, r, cfg, targets, exec)
	}()
	copyExec := *exec
	return &copyExec, nil
}

// execute runs a claimed robot and persists everything. It never panics out.
func (s *Service) execute(ctx context.Context, r Robot, cfg ConfigView, targets []Target, exec *Execution) {
	defer func() {
		if p := recover(); p != nil {
			s.fail(exec, fmt.Errorf("erro interno: %v", p))
		}
	}()
	started := time.Now()
	res := runRobot(ctx, r, targets, cfg.Thresholds, started)
	if ctx.Err() != nil && len(res.Findings) == 0 {
		s.fail(exec, errors.New("tempo limite da execução esgotado"))
		return
	}
	sum := summarize(res.Findings)
	report := &Report{
		RobotID: r.ID(), RobotName: r.Name(), Trigger: exec.Trigger,
		StartedAt: exec.StartedAt, Thresholds: cfg.Thresholds,
		Connections: res.Connections, Summary: sum, Findings: res.Findings, Resolved: []ResolvedItem{},
	}
	if len(report.Findings) > MaxStoredFindings {
		report.Findings = report.Findings[:MaxStoredFindings]
		report.FindingsTruncated = true
	}
	if report.Findings == nil {
		report.Findings = []Finding{}
	}

	// Dedup + notifications. A storage problem here must not lose the report.
	dctx := context.WithoutCancel(ctx)
	if prev, err := s.repo.LoadAlerts(dctx, r.ID()); err != nil {
		s.log.Error("robô %s: ler alertas: %v", r.ID(), err)
	} else {
		minSev := Severity(cfg.NotifyMinSeverity)
		now := time.Now()
		d := Dedup(prev, res.Findings, res.FailedConns, res.Unknown, minSev, now)
		report.Notification = s.notify(dctx, r, cfg, d, sum)
		if report.Notification.Slack != "sent" && report.Notification.InApp == 0 {
			// Nothing was delivered: do not count these as notified, so they
			// go out as soon as a channel works.
			for i := range d.Upserts {
				if p, ok := prev[d.Upserts[i].Fingerprint]; ok && !p.Resolved {
					d.Upserts[i].LastNotifiedAt = p.LastNotifiedAt
				} else {
					d.Upserts[i].LastNotifiedAt = nil
				}
			}
		}
		for _, a := range d.Resolved {
			report.Resolved = append(report.Resolved, ResolvedItem{
				ConnectionName: a.ConnectionName, Node: a.Node, Resource: a.Resource, Check: a.Check,
				Severity: string(a.Severity), Message: a.Message, Fingerprint: a.Fingerprint,
				OpenSince: a.FirstSeenAt.Format(time.RFC3339),
			})
		}
		if err := s.repo.SaveAlerts(dctx, r.ID(), d, now); err != nil {
			s.log.Error("robô %s: gravar alertas: %v", r.ID(), err)
		}
	}

	fin := time.Now()
	report.FinishedAt = fin
	report.DurationMS = fin.Sub(started).Milliseconds()
	if d := fin.Sub(exec.StartedAt).Milliseconds(); d > report.DurationMS {
		report.DurationMS = d // include the wait for a run slot
	}
	dur := report.DurationMS
	exec.Status = statusFor(sum)
	exec.FinishedAt = &fin
	exec.DurationMS = &dur
	exec.InfoCount, exec.WarningCount, exec.CriticalCount = sum.Info, sum.Warning, sum.Critical
	exec.ConnectionsChecked = len(res.Connections)
	body, err := json.Marshal(report)
	if err != nil {
		s.fail(exec, err)
		return
	}
	if err := s.repo.FinishExecution(dctx, exec, body); err != nil {
		s.log.Error("robô %s: finalizar execução: %v", r.ID(), err)
	}
}

func (s *Service) fail(exec *Execution, err error) {
	fin := time.Now()
	dur := fin.Sub(exec.StartedAt).Milliseconds()
	exec.Status = StatusFailed
	exec.FinishedAt = &fin
	exec.DurationMS = &dur
	exec.ErrorMessage = truncate(err.Error(), 500)
	if ferr := s.repo.FinishExecution(context.Background(), exec, nil); ferr != nil {
		s.log.Error("robô %s: finalizar execução com falha: %v", exec.RobotID, ferr)
	}
}

// notify sends one Slack message and, optionally, in-app notifications.
func (s *Service) notify(ctx context.Context, r Robot, cfg ConfigView, d DedupResult, sum Summary) *NotificationResult {
	n := &NotificationResult{New: len(d.Notify), Resolved: len(d.ResolvedNotify), MinSeverity: cfg.NotifyMinSeverity, Slack: "not_configured"}
	if len(d.Notify) == 0 && len(d.ResolvedNotify) == 0 {
		n.Slack = "nothing_to_send"
		return n
	}
	if cfg.NotifyIntegrationID != nil && s.slack != nil {
		n.IntegrationID = *cfg.NotifyIntegrationID
		msg := BuildSlackMessage(r.Name(), d.Notify, d.ResolvedNotify, sum)
		sctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := s.slack.SendSlackByIntegrationID(sctx, *cfg.NotifyIntegrationID, msg)
		cancel()
		if err != nil {
			n.Slack = "failed"
			n.SlackError = truncate(err.Error(), 200)
			s.log.Warn("robô %s: envio ao Slack falhou: %v", r.ID(), err)
		} else {
			n.Slack = "sent"
		}
	}
	if cfg.NotifyInApp && s.inApp != nil {
		users, err := s.repo.UsersWithPermission(ctx, "robots.write")
		if err != nil {
			s.log.Warn("robô %s: listar destinatários: %v", r.ID(), err)
		}
		msg, typ := BuildInAppMessage(d.Notify, d.ResolvedNotify)
		for _, u := range users {
			if err := s.inApp(ctx, u, "Robô: "+r.Name(), msg, typ); err == nil {
				n.InApp++
			}
		}
	}
	return n
}
