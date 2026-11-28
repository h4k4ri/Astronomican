package robots

import (
	"context"
	"fmt"
	"strings"
)

// ------------------------------------------------------------------ storage

type storageRobot struct{}

func (storageRobot) ID() string       { return "storage" }
func (storageRobot) Name() string     { return "Storages" }
func (storageRobot) Category() string { return "armazenamento" }
func (storageRobot) Description() string {
	return "Uso dos storages, storages habilitados porém inativos e previsão de dias até encher pela tendência da última semana."
}
func (storageRobot) DefaultCron() string { return "*/15 * * * *" }
func (storageRobot) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		num("usage_warn", "Uso — aviso", "%", 80, 1, 100, "usage_crit"),
		num("usage_crit", "Uso — crítico", "%", 90, 1, 100, ""),
		boolean("predict_full", "Prever quando vai encher", true, "Usa o histórico (rrddata) da última semana; uma requisição extra por storage."),
		integer("days_full_crit", "Dias até encher — crítico", "dias", 3, 1, 365, "days_full_warn"),
		integer("days_full_warn", "Dias até encher — aviso", "dias", 14, 1, 365, ""),
		integer("max_trend_storages", "Máximo de storages na previsão", "", 20, 1, 200, ""),
	}
}

type nodeStorage struct {
	Storage string  `json:"storage"`
	Type    string  `json:"type"`
	Content string  `json:"content"`
	Active  flexNum `json:"active"`
	Enabled flexNum `json:"enabled"`
	Shared  flexNum `json:"shared"`
	Total   flexNum `json:"total"`
	Used    flexNum `json:"used"`
}

type rrdPoint struct {
	Time  flexNum `json:"time"`
	Used  flexNum `json:"used"`
	Total flexNum `json:"total"`
}

func (storageRobot) Run(ctx context.Context, e *Env) ([]Finding, error) {
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return nil, err
	}
	t := e.Thresholds
	var out []Finding
	seenShared := map[string]bool{}
	trends := 0
	for _, n := range onlineNodes(nodes) {
		list, err := getList[nodeStorage](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/storage", nil)
		if err != nil {
			out = append(out, e.unread(n.Node, "os storages", err, "uso", "inativo", "previsao_cheio"))
			// Shared storages are reported without a node, and this node may
			// have been the one that would have reported them.
			e.unknown("", "", "uso", "previsao_cheio")
			continue
		}
		for _, s := range list {
			fs, usable := evalStorage(e, n.Node, s, t, seenShared)
			out = append(out, fs...)
			if !usable || !t.Bool("predict_full") {
				continue
			}
			if trends >= t.Int("max_trend_storages") {
				e.unknown("", s.Storage, "previsao_cheio")
				continue
			}
			trends++
			pts, err := getList[rrdPoint](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/storage/"+seg(s.Storage)+"/rrddata",
				map[string]string{"timeframe": "week", "cf": "AVERAGE"})
			if err != nil {
				e.unknown("", s.Storage, "previsao_cheio")
				continue
			}
			if f, ok := evalTrend(e, n.Node, s, pts, t); ok {
				out = append(out, f)
			}
		}
	}
	return out, nil
}

// evalStorage checks one storage of a node. usable reports whether the storage
// is active with a known size (worth a trend query). Shared storages are
// graded once, on the first node that reports them.
func evalStorage(e *Env, node string, s nodeStorage, t Thresholds, seenShared map[string]bool) ([]Finding, bool) {
	var out []Finding
	enabled := !s.Enabled.Valid || s.Enabled.V != 0
	if !enabled {
		return nil, false
	}
	if s.Active.Valid && s.Active.V == 0 {
		out = append(out, e.finding(node, s.Storage, "inativo", SeverityCritical, "inativo", "ativo",
			fmt.Sprintf("Storage %s está habilitado mas inativo no nó %s", s.Storage, node)))
		return out, false
	}
	if s.Total.V <= 0 {
		return out, false
	}
	shared := s.Shared.V != 0
	reportNode := node
	if shared {
		if seenShared[s.Storage] {
			return out, false
		}
		seenShared[s.Storage] = true
		reportNode = ""
	}
	use := pct(s.Used.V, s.Total.V)
	if sev, lim := sevFor(use, t.Num("usage_warn"), t.Num("usage_crit")); sev != "" {
		where := "no nó " + node
		if shared {
			where = "(compartilhado)"
		}
		out = append(out, e.finding(reportNode, s.Storage, "uso", sev, fmtPct(use), fmtPct(lim),
			fmt.Sprintf("Storage %s %s em %s de uso (%s livres)", s.Storage, where, fmtPct(use), humanBytes(s.Total.V-s.Used.V))))
	}
	return out, true
}

// evalTrend fits a least-squares line to used(t) and projects when the
// storage fills up.
func evalTrend(e *Env, node string, s nodeStorage, pts []rrdPoint, t Thresholds) (Finding, bool) {
	var xs, ys []float64
	total := s.Total.V
	for _, p := range pts {
		if p.Time.Valid && p.Used.Valid {
			xs = append(xs, p.Time.V)
			ys = append(ys, p.Used.V)
			if p.Total.V > 0 {
				total = p.Total.V
			}
		}
	}
	if len(xs) < 6 || total <= 0 {
		return Finding{}, false
	}
	slope := linearSlope(xs, ys)
	if slope <= 0 {
		return Finding{}, false
	}
	last := ys[len(ys)-1]
	if s.Used.V > 0 {
		last = s.Used.V
	}
	days := (total - last) / slope / 86400
	if days < 0 {
		days = 0
	}
	sev, lim := sevForLow(days, t.Num("days_full_warn"), t.Num("days_full_crit"))
	if sev == "" {
		return Finding{}, false
	}
	node2 := node
	if s.Shared.V != 0 {
		node2 = ""
	}
	return e.finding(node2, s.Storage, "previsao_cheio", sev, fmt.Sprintf("%.1f dias", days), fmt.Sprintf("%s dias", fmtNum(lim)),
		fmt.Sprintf("Storage %s deve encher em cerca de %.1f dias no ritmo atual (+%s/dia)", s.Storage, days, humanBytes(slope*86400))), true
}

func linearSlope(xs, ys []float64) float64 {
	n := float64(len(xs))
	var sx, sy, sxx, sxy float64
	for i := range xs {
		sx += xs[i]
		sy += ys[i]
	}
	mx, my := sx/n, sy/n
	for i := range xs {
		dx := xs[i] - mx
		sxx += dx * dx
		sxy += dx * (ys[i] - my)
	}
	if sxx == 0 {
		return 0
	}
	return sxy / sxx
}

func humanBytes(b float64) string {
	if b < 0 {
		b = 0
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	i := 0
	for b >= 1024 && i < len(units)-1 {
		b /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", b, units[i])
}

// ------------------------------------------------------------------- discos

type discos struct{}

func (discos) ID() string       { return "discos" }
func (discos) Name() string     { return "Discos e ZFS" }
func (discos) Category() string { return "armazenamento" }
func (discos) Description() string {
	return "SMART dos discos físicos, desgaste de SSD/NVMe (vida útil restante) e saúde dos pools ZFS."
}
func (discos) DefaultCron() string { return "0 * * * *" }
func (discos) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		integer("wearout_crit", "Vida útil restante do SSD — crítico", "%", 10, 0, 100, "wearout_warn"),
		integer("wearout_warn", "Vida útil restante do SSD — aviso", "%", 20, 0, 100, ""),
		boolean("report_unknown_smart", "Informar discos com SMART desconhecido", false, "Discos virtuais e controladoras RAID costumam não expor SMART."),
	}
}

type pveDisk struct {
	DevPath string  `json:"devpath"`
	Model   string  `json:"model"`
	Serial  string  `json:"serial"`
	Type    string  `json:"type"`
	Health  string  `json:"health"`
	Wearout flexNum `json:"wearout"`
}

type zfsPool struct {
	Name   string `json:"name"`
	Health string `json:"health"`
}

func (discos) Run(ctx context.Context, e *Env) ([]Finding, error) {
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, n := range onlineNodes(nodes) {
		disks, err := getList[pveDisk](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/disks/list", nil)
		if err != nil {
			out = append(out, e.unread(n.Node, "os discos", err, "smart", "desgaste"))
		} else {
			out = append(out, evalDisks(e, n.Node, disks)...)
		}
		pools, err := getList[zfsPool](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/disks/zfs", nil)
		switch {
		case err == nil:
			out = append(out, evalZFS(e, n.Node, pools)...)
		case featureAbsent(err):
			// Node without ZFS.
		default:
			out = append(out, e.unread(n.Node, "os pools ZFS", err, "zfs"))
		}
	}
	return out, nil
}

func diskLabel(d pveDisk) string {
	s := d.DevPath
	if d.Model != "" {
		s += " (" + d.Model + ")"
	}
	return s
}

func evalDisks(e *Env, node string, disks []pveDisk) []Finding {
	t := e.Thresholds
	var out []Finding
	for _, d := range disks {
		if d.DevPath == "" {
			continue
		}
		h := strings.ToUpper(strings.TrimSpace(d.Health))
		switch h {
		case "PASSED", "OK":
		case "", "UNKNOWN":
			if t.Bool("report_unknown_smart") {
				out = append(out, e.finding(node, d.DevPath, "smart", SeverityInfo, "UNKNOWN", "PASSED",
					fmt.Sprintf("Disco %s no nó %s não informa SMART", diskLabel(d), node)))
			}
		default:
			out = append(out, e.finding(node, d.DevPath, "smart", SeverityCritical, d.Health, "PASSED",
				fmt.Sprintf("SMART do disco %s no nó %s reporta %s — substitua o disco", diskLabel(d), node, d.Health)))
		}
		// PVE "wearout" is the percentage of life remaining (100 = new), or
		// "N/A" for HDDs and disks without the attribute.
		if d.Wearout.Valid {
			left := d.Wearout.V
			if sev, lim := sevForLow(left, t.Num("wearout_warn"), t.Num("wearout_crit")); sev != "" {
				out = append(out, e.finding(node, d.DevPath, "desgaste", sev, fmtPct(left), fmtPct(lim),
					fmt.Sprintf("SSD %s no nó %s com %s de vida útil restante", diskLabel(d), node, fmtPct(left))))
			}
		}
	}
	return out
}

func evalZFS(e *Env, node string, pools []zfsPool) []Finding {
	var out []Finding
	for _, p := range pools {
		h := strings.ToUpper(strings.TrimSpace(p.Health))
		if p.Name == "" || h == "ONLINE" || h == "" {
			continue
		}
		out = append(out, e.finding(node, "zfs:"+p.Name, "zfs", SeverityCritical, p.Health, "ONLINE",
			fmt.Sprintf("Pool ZFS %s no nó %s está %s", p.Name, node, p.Health)))
	}
	return out
}

// --------------------------------------------------------------------- ceph

type ceph struct{}

func (ceph) ID() string       { return "ceph" }
func (ceph) Name() string     { return "Ceph" }
func (ceph) Category() string { return "armazenamento" }
func (ceph) Description() string {
	return "Saúde do Ceph (HEALTH_WARN/HEALTH_ERR) com as verificações ativas. Ignorado silenciosamente quando o cluster não usa Ceph."
}
func (ceph) DefaultCron() string { return "*/15 * * * *" }
func (ceph) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		boolean("ignore_muted", "Ignorar verificações silenciadas (muted)", true, ""),
	}
}

type cephStatus struct {
	Health struct {
		Status string               `json:"status"`
		Checks map[string]cephCheck `json:"checks"`
	} `json:"health"`
}

type cephCheck struct {
	Severity string `json:"severity"`
	Muted    bool   `json:"muted"`
	Summary  struct {
		Message string `json:"message"`
	} `json:"summary"`
}

func (ceph) Run(ctx context.Context, e *Env) ([]Finding, error) {
	const what = "o status do Ceph"
	st, err := getObject[cephStatus](ctx, e.PVE, "/cluster/ceph/status", nil)
	if err == nil && st.Health.Status != "" {
		return evalCeph(e, st), nil
	}
	// "No Ceph here" keeps the robot silent; a read that failed must not, or
	// a timeout would look like a healthy cluster and close the open alerts.
	if err != nil && !featureAbsent(err) {
		return []Finding{e.unread("", what, err, "ceph")}, nil
	}
	// Older PVE: only the per-node endpoint exists. One node is enough to
	// know whether Ceph is there.
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return []Finding{e.unread("", what, err, "ceph")}, nil
	}
	on := onlineNodes(nodes)
	if len(on) == 0 {
		e.unknown("", "", "ceph")
		return nil, nil
	}
	s, err := getObject[cephStatus](ctx, e.PVE, "/nodes/"+seg(on[0].Node)+"/ceph/status", nil)
	if err != nil {
		if featureAbsent(err) {
			return nil, nil
		}
		return []Finding{e.unread("", what, err, "ceph")}, nil
	}
	if s.Health.Status == "" {
		return nil, nil
	}
	return evalCeph(e, s), nil
}

func cephSeverity(s string) Severity {
	switch strings.ToUpper(s) {
	case "HEALTH_ERR":
		return SeverityCritical
	case "HEALTH_WARN":
		return SeverityWarning
	}
	return ""
}

func evalCeph(e *Env, st *cephStatus) []Finding {
	overall := cephSeverity(st.Health.Status)
	if overall == "" {
		return nil
	}
	var out []Finding
	for name, c := range st.Health.Checks {
		if c.Muted && e.Thresholds.Bool("ignore_muted") {
			continue
		}
		sev := cephSeverity(c.Severity)
		if sev == "" {
			sev = overall
		}
		msg := c.Summary.Message
		if msg == "" {
			msg = name
		}
		out = append(out, e.finding("", "ceph:"+name, "ceph", sev, c.Severity, "HEALTH_OK", "Ceph: "+msg))
	}
	if len(out) == 0 && len(st.Health.Checks) == 0 {
		out = append(out, e.finding("", "ceph", "ceph", overall, st.Health.Status, "HEALTH_OK", "Ceph em "+st.Health.Status))
	}
	return out
}
