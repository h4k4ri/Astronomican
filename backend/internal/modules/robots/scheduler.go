package robots

import (
	"context"
	"errors"
	"time"
)

// Scheduler fires enabled robots on their cron schedule. Every API replica
// may run one: the advisory lock plus the "already ran for this slot" check
// make sure each slot runs once.
type Scheduler struct {
	svc *Service
}

func NewScheduler(svc *Service) *Scheduler { return &Scheduler{svc: svc} }

// Run blocks until ctx is cancelled.
func (sc *Scheduler) Run(ctx context.Context) {
	s := sc.svc
	s.SetBaseContext(ctx)
	if n, err := s.repo.FailStaleRunning(ctx, RunTimeout+5*time.Minute); err != nil {
		s.log.Warn("robôs: limpar execuções órfãs: %v", err)
	} else if n > 0 {
		s.log.Info("robôs: %d execução(ões) órfã(s) marcadas como falha", n)
	}
	s.log.Info("robôs: agendador iniciado (fuso %s)", s.loc)
	for {
		now := time.Now().In(s.loc)
		next := now.Truncate(time.Minute).Add(time.Minute)
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			s.log.Info("robôs: agendador parado")
			return
		case <-timer.C:
		}
		sc.tick(ctx, next)
	}
}

func (sc *Scheduler) tick(ctx context.Context, minute time.Time) {
	s := sc.svc
	configs, err := s.repo.GetConfigs(ctx)
	if err != nil {
		s.log.Warn("robôs: ler configurações: %v", err)
		return
	}
	for _, r := range All() {
		cfg := s.effectiveConfig(r, configs[r.ID()])
		if !cfg.IsEnabled || cfg.CronError != "" {
			continue
		}
		sched, err := ParseCron(cfg.CronExpression)
		if err != nil || !dueAt(sched, minute) {
			continue
		}
		_, err = s.start(ctx, r.ID(), TriggerSchedule, "", minute)
		switch {
		case err == nil:
		case errors.Is(err, ErrAlreadyRunning), errors.Is(err, ErrNoTargets):
			// Still running from the previous slot, or nothing to check.
		default:
			s.log.Warn("robôs: agendar %s: %v", r.ID(), err)
		}
	}
	if minute.Minute() == 0 {
		_, _ = s.repo.FailStaleRunning(ctx, RunTimeout+5*time.Minute)
	}
}
