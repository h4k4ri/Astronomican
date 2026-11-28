package robots

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Severity of a finding. Only warning and critical are alerts; info is kept
// in the report for context and never notified.
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

func (s Severity) Rank() int {
	switch s {
	case SeverityCritical:
		return 2
	case SeverityWarning:
		return 1
	}
	return 0
}

func (s Severity) IsAlert() bool { return s.Rank() >= 1 }

func ParseSeverity(s string) (Severity, bool) {
	switch Severity(s) {
	case SeverityInfo, SeverityWarning, SeverityCritical:
		return Severity(s), true
	}
	return "", false
}

// Execution statuses.
const (
	StatusRunning = "running"
	StatusOK      = "ok"     // ran and found nothing to alert on
	StatusAlert   = "alert"  // ran fine and found warnings/criticals
	StatusFailed  = "failed" // the run itself could not complete
)

// Triggers.
const (
	TriggerManual   = "manual"
	TriggerSchedule = "schedule"
)

// CheckCommunication is the check name of the finding produced when a whole
// connection could not be read.
const CheckCommunication = "comunicacao"

// Finding is one observation of a robot.
type Finding struct {
	ConnectionID   string   `json:"connection_id,omitempty"`
	ConnectionName string   `json:"connection_name,omitempty"`
	Node           string   `json:"node,omitempty"`
	Resource       string   `json:"resource,omitempty"`
	Check          string   `json:"check"`
	Severity       Severity `json:"severity"`
	Value          string   `json:"value,omitempty"`
	Threshold      string   `json:"threshold,omitempty"`
	Message        string   `json:"message"`
	Fingerprint    string   `json:"fingerprint,omitempty"`

	// NotifyAfter delays the first notification until the alert has been open
	// for this long, for conditions that are normal while brief (a guest lock
	// during a migration). The finding is reported right away either way.
	NotifyAfter time.Duration `json:"-"`
	// NoRenotify marks findings about past events (a task that failed): they
	// are announced once, and again only if they escalate, instead of being
	// repeated every RenotifyAfter while they stay inside the look-back window.
	NoRenotify bool `json:"-"`
}

// CheckQuery is the check name of the finding produced when one part of a
// robot's work could not be read.
const CheckQuery = "consulta"

// CheckPermission is the check name used when the API token lacks a privilege.
const CheckPermission = "permissao"

// Scope names alerts a run could not evaluate. Open alerts inside a scope are
// neither confirmed nor resolved by that run: they stay as they were, instead
// of being announced as "resolved" just because a read failed. Empty fields
// match anything.
type Scope struct {
	ConnectionID string
	Node         string
	Resource     string
	Checks       []string
}

func (s Scope) covers(a AlertState) bool {
	if s.ConnectionID != "" && s.ConnectionID != a.ConnectionID {
		return false
	}
	if s.Node != "" && s.Node != a.Node {
		return false
	}
	if s.Resource != "" && s.Resource != a.Resource {
		return false
	}
	if len(s.Checks) == 0 {
		return true
	}
	for _, c := range s.Checks {
		if c == a.Check {
			return true
		}
	}
	return false
}

// ComputeFingerprint identifies "the same problem" across runs: severity,
// value and message are deliberately left out so a changing value does not
// look like a new alert.
func ComputeFingerprint(robotID string, f Finding) string {
	h := sha256.Sum256([]byte(strings.Join([]string{robotID, f.ConnectionID, f.Node, f.Resource, f.Check}, "\x1f")))
	return hex.EncodeToString(h[:12])
}

// PVE is the read surface robots use (pveread.Client satisfies it). Keeping it
// this small lets tests feed canned JSON.
type PVE interface {
	Get(ctx context.Context, path string, v any) error
	GetWithParams(ctx context.Context, path string, params any, v any) error
}

// ConnectionRef identifies the cluster being inspected.
type ConnectionRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Env is everything a robot needs for one connection.
type Env struct {
	Conn       ConnectionRef
	PVE        PVE
	Thresholds Thresholds
	Now        time.Time

	// Unknown collects what this run could not evaluate (see Scope).
	Unknown []Scope
}

// unknown records that the given checks could not be evaluated for a node
// and resource ("" = all of them).
func (e *Env) unknown(node, resource string, checks ...string) {
	e.Unknown = append(e.Unknown, Scope{ConnectionID: e.Conn.ID, Node: node, Resource: resource, Checks: checks})
}

// unread reports a read that failed and marks the checks depending on it as
// unknown. A missing privilege is informational (it is a standing
// configuration choice, not an incident); anything else is a warning, the
// same in every robot.
func (e *Env) unread(node, what string, err error, checks ...string) Finding {
	e.unknown(node, "", checks...)
	if isPermissionErr(err) {
		return e.finding(node, what, CheckPermission, SeverityInfo, "", "",
			fmt.Sprintf("Token sem permissão para ler %s%s", what, onNode(node)))
	}
	return e.finding(node, what, CheckQuery, SeverityWarning, "", "",
		fmt.Sprintf("Não foi possível ler %s%s: %s", what, onNode(node), truncate(err.Error(), 160)))
}

func onNode(node string) string {
	if node == "" {
		return ""
	}
	return " do nó " + node
}

// finding builds a Finding pre-filled with the connection.
func (e *Env) finding(node, resource, check string, sev Severity, value, threshold, msg string) Finding {
	return Finding{
		ConnectionID: e.Conn.ID, ConnectionName: e.Conn.Name,
		Node: node, Resource: resource, Check: check, Severity: sev,
		Value: value, Threshold: threshold, Message: msg,
	}
}

// Robot is a built-in health check. Run inspects one connection and must
// only read (it receives a read-only client).
type Robot interface {
	ID() string
	Name() string
	Description() string
	Category() string
	DefaultCron() string
	ThresholdSchema() []ThresholdField
	Run(ctx context.Context, env *Env) ([]Finding, error)
}

// Categories, in display order.
var categoryLabels = map[string]string{
	"infraestrutura": "Infraestrutura",
	"armazenamento":  "Armazenamento",
	"protecao":       "Proteção de dados",
	"manutencao":     "Manutenção e segurança",
	"operacao":       "Operação",
}

var categoryOrder = []string{"infraestrutura", "armazenamento", "protecao", "manutencao", "operacao"}

// registry of built-in robots.
var builtins = []Robot{
	saudeNos{}, quorumCluster{}, relogio{},
	storageRobot{}, discos{}, ceph{},
	backups{}, haReplicacao{},
	certificados{}, atualizacoesAssinatura{},
	tarefasFalhas{}, higieneGuests{},
}

// aliases map retired robot ids to their replacement.
var aliases = map[string]string{"health-check": "saude-nos"}

func aliasesOf(id string) []string {
	out := []string{}
	for old, cur := range aliases {
		if cur == id {
			out = append(out, old)
		}
	}
	sort.Strings(out)
	return out
}

// Lookup resolves a robot id (or a retired alias).
func Lookup(id string) (Robot, bool) {
	if cur, ok := aliases[id]; ok {
		id = cur
	}
	for _, r := range builtins {
		if r.ID() == id {
			return r, true
		}
	}
	return nil, false
}

func All() []Robot { return append([]Robot(nil), builtins...) }
