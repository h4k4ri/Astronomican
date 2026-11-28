package robots

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/luthermonson/go-proxmox"
)

// flexNum decodes the many ways PVE encodes a number: 1, 1.5, "1.5", true,
// "N/A". Valid is false when the value was absent or not numeric.
type flexNum struct {
	V     float64
	Valid bool
}

func (n *flexNum) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	*n = flexNum{}
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	switch b[0] {
	case '"':
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return nil
		}
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) {
			*n = flexNum{V: f, Valid: true}
		}
		return nil
	case 't':
		*n = flexNum{V: 1, Valid: true}
		return nil
	case 'f':
		*n = flexNum{V: 0, Valid: true}
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err == nil {
		*n = flexNum{V: f, Valid: true}
	}
	return nil
}

// flexStr decodes a string or a number as a string.
type flexStr string

func (s *flexStr) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*s = ""
		return nil
	}
	if b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return nil
		}
		*s = flexStr(v)
		return nil
	}
	*s = flexStr(string(b))
	return nil
}

// list decodes a PVE array response; a non-array answer (the endpoint does
// not exist on this version, or a fake that answers {}) is an error.
func getList[T any](ctx context.Context, pve PVE, path string, params map[string]string) ([]T, error) {
	var raw json.RawMessage
	if err := get(ctx, pve, path, params, &raw); err != nil {
		return nil, err
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if raw[0] != '[' {
		return nil, fmt.Errorf("%s: %w", path, errUnexpected)
	}
	var out []T
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

// getObject decodes a PVE object response.
func getObject[T any](ctx context.Context, pve PVE, path string, params map[string]string) (*T, error) {
	var raw json.RawMessage
	if err := get(ctx, pve, path, params, &raw); err != nil {
		return nil, err
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return nil, fmt.Errorf("%s: %w", path, errUnexpected)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &out, nil
}

func get(ctx context.Context, pve PVE, path string, params map[string]string, v any) error {
	if len(params) == 0 {
		return pve.Get(ctx, path, v)
	}
	return pve.GetWithParams(ctx, path, params, v)
}

func isPermissionErr(err error) bool {
	return errors.Is(err, proxmox.ErrNotAuthorized)
}

// errUnexpected is returned when an endpoint answers something that is not
// the documented shape (typically null, on a version or setup without it).
var errUnexpected = errors.New("resposta inesperada")

// featureAbsent reports whether an error means "this cluster does not have
// the feature" rather than "the read failed". PVE answers a bare 500/501 for
// subsystems that are not installed (Ceph), and the client keeps only the
// status line, so those are taken as absent; timeouts, connection errors and
// missing privileges are not.
func featureAbsent(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errUnexpected) || proxmox.IsNotFound(err) {
		return true
	}
	msg := err.Error()
	return strings.HasPrefix(msg, "500 ") || strings.HasPrefix(msg, "501 ")
}

const (
	taskPageSize = 500
	taskMaxPages = 4
)

// nodeTasks lists the finished tasks of a node started at or after since,
// from the node's task archive. /cluster/tasks is not used because it only
// carries the 25 most recent finished tasks of each node, far less than the
// look-back windows the robots offer.
func nodeTasks(ctx context.Context, pve PVE, node string, since time.Time, typeFilter string) ([]pveTask, error) {
	var out []pveTask
	seen := map[string]bool{}
	for page := 0; page < taskMaxPages; page++ {
		params := map[string]string{
			"source": "archive",
			"since":  strconv.FormatInt(since.Unix(), 10),
			"limit":  strconv.Itoa(taskPageSize),
			"start":  strconv.Itoa(page * taskPageSize),
		}
		if typeFilter != "" {
			params["typefilter"] = typeFilter
		}
		tasks, err := getList[pveTask](ctx, pve, "/nodes/"+seg(node)+"/tasks", params)
		if err != nil {
			return out, err
		}
		fresh := 0
		for _, t := range tasks {
			if t.UPID != "" {
				if seen[t.UPID] {
					continue
				}
				seen[t.UPID] = true
			}
			if t.Node == "" {
				t.Node = node
			}
			out = append(out, t)
			fresh++
		}
		if len(tasks) < taskPageSize || fresh == 0 {
			break
		}
	}
	return out, nil
}

// seg escapes a value used as one path segment.
func seg(s string) string { return url.PathEscape(s) }

func pct(used, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return used / total * 100
}

func fmtPct(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) + "%" }

func fmtNum(v float64) string {
	if v == math.Trunc(v) {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

// sevFor grades a value where higher is worse.
func sevFor(v, warn, crit float64) (Severity, float64) {
	switch {
	case v >= crit:
		return SeverityCritical, crit
	case v >= warn:
		return SeverityWarning, warn
	}
	return "", 0
}

// sevForLow grades a value where lower is worse.
func sevForLow(v, warn, crit float64) (Severity, float64) {
	switch {
	case v <= crit:
		return SeverityCritical, crit
	case v <= warn:
		return SeverityWarning, warn
	}
	return "", 0
}

func sevLabel(s Severity) string {
	switch s {
	case SeverityCritical:
		return "crítico"
	case SeverityWarning:
		return "aviso"
	}
	return "info"
}

// pveNode is an entry of GET /nodes.
type pveNode struct {
	Node   string  `json:"node"`
	Status string  `json:"status"`
	CPU    flexNum `json:"cpu"`
	MaxCPU flexNum `json:"maxcpu"`
}

func listNodes(ctx context.Context, pve PVE) ([]pveNode, error) {
	nodes, err := getList[pveNode](ctx, pve, "/nodes", nil)
	if err != nil {
		return nil, err
	}
	out := nodes[:0]
	for _, n := range nodes {
		if n.Node != "" {
			out = append(out, n)
		}
	}
	return out, nil
}

func onlineNodes(nodes []pveNode) []pveNode {
	var out []pveNode
	for _, n := range nodes {
		if n.Status == "online" {
			out = append(out, n)
		}
	}
	return out
}

// pveResource is an entry of GET /cluster/resources.
type pveResource struct {
	ID         string  `json:"id"`
	Type       string  `json:"type"`
	Node       string  `json:"node"`
	VMID       flexNum `json:"vmid"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Template   flexNum `json:"template"`
	Lock       string  `json:"lock"`
	Storage    string  `json:"storage"`
	Content    string  `json:"content"`
	Shared     flexNum `json:"shared"`
	PluginType string  `json:"plugintype"`
	Disk       flexNum `json:"disk"`
	MaxDisk    flexNum `json:"maxdisk"`
}

func guestLabel(kind string, vmid int, name string) string {
	t := "VM"
	if kind == "lxc" {
		t = "CT"
	}
	if name != "" {
		return fmt.Sprintf("%s %d (%s)", t, vmid, name)
	}
	return fmt.Sprintf("%s %d", t, vmid)
}

// pveTask is an entry of GET /cluster/tasks or /nodes/{n}/tasks.
type pveTask struct {
	UPID      string  `json:"upid"`
	Node      string  `json:"node"`
	Type      string  `json:"type"`
	ID        flexStr `json:"id"`
	User      string  `json:"user"`
	Status    string  `json:"status"`
	StartTime flexNum `json:"starttime"`
	EndTime   flexNum `json:"endtime"`
}

// taskFailed reports whether a finished task ended in error. PVE marks
// success as "OK" and partial success as "WARNINGS: n".
func taskFailed(t pveTask) (failed bool, warnings bool) {
	s := strings.TrimSpace(t.Status)
	if s == "" || s == "OK" || strings.EqualFold(s, "running") {
		return false, false
	}
	if strings.HasPrefix(s, "WARNINGS") {
		return false, true
	}
	return true, false
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
