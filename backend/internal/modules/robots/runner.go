package robots

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Target is one connection to inspect. Err is set when no client could be
// built (bad secret, bad URL); the runner turns it into a finding.
type Target struct {
	Ref ConnectionRef
	PVE PVE
	Err error
}

// ConnectionResult is the per-connection outcome inside a report.
type ConnectionResult struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"` // ok | error
	Error      string `json:"error,omitempty"`
	Findings   int    `json:"findings"`
	DurationMS int64  `json:"duration_ms"`
}

type Summary struct {
	Info     int `json:"info"`
	Warning  int `json:"warning"`
	Critical int `json:"critical"`
	Total    int `json:"total"`
}

// ResolvedItem is an alert that cleared in this run.
type ResolvedItem struct {
	ConnectionName string `json:"connection_name,omitempty"`
	Node           string `json:"node,omitempty"`
	Resource       string `json:"resource,omitempty"`
	Check          string `json:"check"`
	Severity       string `json:"severity"`
	Message        string `json:"message"`
	Fingerprint    string `json:"fingerprint"`
	OpenSince      string `json:"open_since,omitempty"`
}

type NotificationResult struct {
	New           int    `json:"new"`
	Resolved      int    `json:"resolved"`
	Slack         string `json:"slack"` // sent | failed | not_configured | nothing_to_send
	SlackError    string `json:"slack_error,omitempty"`
	InApp         int    `json:"in_app"`
	MinSeverity   string `json:"min_severity"`
	IntegrationID string `json:"integration_id,omitempty"`
}

// Report is stored as the execution result.
type Report struct {
	RobotID           string              `json:"robot_id"`
	RobotName         string              `json:"robot_name"`
	Trigger           string              `json:"trigger"`
	StartedAt         time.Time           `json:"started_at"`
	FinishedAt        time.Time           `json:"finished_at"`
	DurationMS        int64               `json:"duration_ms"`
	Thresholds        Thresholds          `json:"thresholds"`
	Connections       []ConnectionResult  `json:"connections"`
	Summary           Summary             `json:"summary"`
	Findings          []Finding           `json:"findings"`
	FindingsTruncated bool                `json:"findings_truncated,omitempty"`
	Resolved          []ResolvedItem      `json:"resolved"`
	Notification      *NotificationResult `json:"notification,omitempty"`
	Legacy            bool                `json:"legacy,omitempty"`
}

// MaxStoredFindings bounds the report size; counts always cover everything.
const MaxStoredFindings = 500

const (
	connConcurrency = 4
	connTimeout     = 3 * time.Minute
)

// runResult is the raw outcome of running a robot over its targets.
type runResult struct {
	Findings    []Finding
	Connections []ConnectionResult
	FailedConns map[string]bool
	// Unknown is what the robot could not evaluate (kept open by Dedup).
	Unknown []Scope
}

// runRobot runs a robot on every target, in parallel (bounded). A connection
// that fails becomes a critical "falha de comunicação" finding and never
// aborts the others.
func runRobot(ctx context.Context, r Robot, targets []Target, th Thresholds, now time.Time) runResult {
	type slot struct {
		findings []Finding
		res      ConnectionResult
		unknown  []Scope
	}
	slots := make([]slot, len(targets))
	sem := make(chan struct{}, connConcurrency)
	var wg sync.WaitGroup
	for i, tg := range targets {
		wg.Add(1)
		go func(i int, tg Target) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			start := time.Now()
			env := &Env{Conn: tg.Ref, PVE: tg.PVE, Thresholds: th, Now: now}
			var findings []Finding
			err := tg.Err
			if err == nil {
				findings, err = safeRun(ctx, r, env)
			}
			cr := ConnectionResult{ID: tg.Ref.ID, Name: tg.Ref.Name, Status: "ok"}
			if err != nil {
				cr.Status = "error"
				cr.Error = truncate(err.Error(), 300)
				findings = append(findings, env.finding("", "conexao", CheckCommunication, SeverityCritical, "erro", "",
					fmt.Sprintf("Falha de comunicação com %s: %s", tg.Ref.Name, cr.Error)))
			}
			cr.Findings = len(findings)
			cr.DurationMS = time.Since(start).Milliseconds()
			slots[i] = slot{findings: findings, res: cr, unknown: env.Unknown}
		}(i, tg)
	}
	wg.Wait()

	out := runResult{FailedConns: map[string]bool{}}
	for _, s := range slots {
		out.Findings = append(out.Findings, s.findings...)
		out.Connections = append(out.Connections, s.res)
		out.Unknown = append(out.Unknown, s.unknown...)
		if s.res.Status == "error" {
			out.FailedConns[s.res.ID] = true
		}
	}
	for i := range out.Findings {
		out.Findings[i].Fingerprint = ComputeFingerprint(r.ID(), out.Findings[i])
	}
	sortFindings(out.Findings)
	return out
}

func safeRun(ctx context.Context, r Robot, env *Env) (f []Finding, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("erro interno do robô: %v", p)
		}
	}()
	cctx, cancel := context.WithTimeout(ctx, connTimeout)
	defer cancel()
	return r.Run(cctx, env)
}

func sortFindings(fs []Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if a.Severity.Rank() != b.Severity.Rank() {
			return a.Severity.Rank() > b.Severity.Rank()
		}
		if a.ConnectionName != b.ConnectionName {
			return a.ConnectionName < b.ConnectionName
		}
		if a.Node != b.Node {
			return a.Node < b.Node
		}
		return a.Resource < b.Resource
	})
}

func summarize(fs []Finding) Summary {
	var s Summary
	for _, f := range fs {
		switch f.Severity {
		case SeverityCritical:
			s.Critical++
		case SeverityWarning:
			s.Warning++
		default:
			s.Info++
		}
	}
	s.Total = len(fs)
	return s
}

func statusFor(s Summary) string {
	if s.Critical+s.Warning > 0 {
		return StatusAlert
	}
	return StatusOK
}
