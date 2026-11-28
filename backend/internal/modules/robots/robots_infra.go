package robots

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// ---------------------------------------------------------------- saude-nos

type saudeNos struct{}

func (saudeNos) ID() string       { return "saude-nos" }
func (saudeNos) Name() string     { return "Saúde dos nós" }
func (saudeNos) Category() string { return "infraestrutura" }
func (saudeNos) Description() string {
	return "Verifica nós offline e o uso de CPU e espera de I/O (média dos últimos minutos), memória, swap, disco raiz e carga (load average por CPU)."
}
func (saudeNos) DefaultCron() string { return "*/5 * * * *" }
func (saudeNos) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		num("cpu_warn", "CPU — aviso", "%", 85, 1, 100, "cpu_crit"),
		num("cpu_crit", "CPU — crítico", "%", 95, 1, 100, ""),
		num("mem_warn", "Memória — aviso", "%", 85, 1, 100, "mem_crit"),
		num("mem_crit", "Memória — crítico", "%", 95, 1, 100, ""),
		num("swap_warn", "Swap — aviso", "%", 50, 1, 100, "swap_crit"),
		num("swap_crit", "Swap — crítico", "%", 80, 1, 100, ""),
		num("rootfs_warn", "Disco raiz — aviso", "%", 80, 1, 100, "rootfs_crit"),
		num("rootfs_crit", "Disco raiz — crítico", "%", 90, 1, 100, ""),
		num("load_warn", "Load (5 min) por CPU — aviso", "x", 1.5, 0.1, 50, "load_crit"),
		num("load_crit", "Load (5 min) por CPU — crítico", "x", 3, 0.1, 50, ""),
		num("iowait_warn", "Espera de I/O — aviso", "%", 10, 0.1, 100, "iowait_crit"),
		num("iowait_crit", "Espera de I/O — crítico", "%", 25, 0.1, 100, ""),
		integer("avg_minutes", "CPU e I/O: média dos últimos", "min", 10, 1, 60, ""),
	}
}

type nodeStatus struct {
	CPU     flexNum   `json:"cpu"`
	Wait    flexNum   `json:"wait"`
	LoadAvg []flexNum `json:"loadavg"`
	CPUInfo struct {
		CPUs flexNum `json:"cpus"`
	} `json:"cpuinfo"`
	Memory struct {
		Total flexNum `json:"total"`
		Used  flexNum `json:"used"`
	} `json:"memory"`
	Swap struct {
		Total flexNum `json:"total"`
		Used  flexNum `json:"used"`
	} `json:"swap"`
	RootFS struct {
		Total flexNum `json:"total"`
		Used  flexNum `json:"used"`
	} `json:"rootfs"`
	PVEVersion string `json:"pveversion"`
}

func (r saudeNos) Run(ctx context.Context, e *Env) ([]Finding, error) {
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return nil, err
	}
	t := e.Thresholds
	var out []Finding
	for _, n := range nodes {
		if n.Status != "online" {
			st := n.Status
			if st == "" {
				st = "desconhecido"
			}
			out = append(out, e.finding(n.Node, "", "offline", SeverityCritical, st, "online",
				fmt.Sprintf("Nó %s está %s", n.Node, st)))
			continue
		}
		s, err := getObject[nodeStatus](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/status", nil)
		if err != nil {
			out = append(out, e.unread(n.Node, "o status", err, "cpu", "memoria", "swap", "rootfs", "iowait", "load"))
			continue
		}
		// One sample of CPU or I/O wait is a spike detector, not a health
		// check: grade the recent average instead when the history is there.
		if cpu, wait, ok := nodeAverages(ctx, e, n.Node, t.Int("avg_minutes")); ok {
			if cpu.Valid {
				s.CPU = cpu
			}
			if wait.Valid {
				s.Wait = wait
			}
		}
		out = append(out, evalNodeStatus(e, n, s, t)...)
	}
	return out, nil
}

type nodeRRD struct {
	Time   flexNum `json:"time"`
	CPU    flexNum `json:"cpu"`
	IOWait flexNum `json:"iowait"`
}

// nodeAverages returns the mean CPU and I/O wait (fractions, like the status
// endpoint) over the last minutes, from the node's one-minute history. ok is
// false when the history could not be read, and the caller keeps the
// instantaneous values.
func nodeAverages(ctx context.Context, e *Env, node string, minutes int) (cpu, wait flexNum, ok bool) {
	pts, err := getList[nodeRRD](ctx, e.PVE, "/nodes/"+seg(node)+"/rrddata", map[string]string{"timeframe": "hour", "cf": "AVERAGE"})
	if err != nil || len(pts) == 0 {
		return cpu, wait, false
	}
	if minutes < 1 {
		minutes = 1
	}
	cutoff := float64(e.Now.Add(-time.Duration(minutes) * time.Minute).Unix())
	var cs, ws float64
	var cn, wn int
	for _, p := range pts {
		if !p.Time.Valid || p.Time.V < cutoff {
			continue
		}
		if p.CPU.Valid {
			cs += p.CPU.V
			cn++
		}
		if p.IOWait.Valid {
			ws += p.IOWait.V
			wn++
		}
	}
	if cn > 0 {
		cpu = flexNum{V: cs / float64(cn), Valid: true}
	}
	if wn > 0 {
		wait = flexNum{V: ws / float64(wn), Valid: true}
	}
	return cpu, wait, cn > 0 || wn > 0
}

func evalNodeStatus(e *Env, n pveNode, s *nodeStatus, t Thresholds) []Finding {
	var out []Finding
	check := func(check, label string, v, warn, crit float64) {
		if sev, lim := sevFor(v, warn, crit); sev != "" {
			out = append(out, e.finding(n.Node, "", check, sev, fmtPct(v), fmtPct(lim),
				fmt.Sprintf("%s do nó %s em %s (limite de %s: %s)", label, n.Node, fmtPct(v), sevLabel(sev), fmtPct(lim))))
		}
	}
	check("cpu", "CPU", s.CPU.V*100, t.Num("cpu_warn"), t.Num("cpu_crit"))
	if s.Memory.Total.V > 0 {
		check("memoria", "Memória", pct(s.Memory.Used.V, s.Memory.Total.V), t.Num("mem_warn"), t.Num("mem_crit"))
	}
	if s.Swap.Total.V > 0 {
		check("swap", "Swap", pct(s.Swap.Used.V, s.Swap.Total.V), t.Num("swap_warn"), t.Num("swap_crit"))
	}
	if s.RootFS.Total.V > 0 {
		check("rootfs", "Disco raiz", pct(s.RootFS.Used.V, s.RootFS.Total.V), t.Num("rootfs_warn"), t.Num("rootfs_crit"))
	}
	if s.Wait.Valid {
		check("iowait", "Espera de I/O", s.Wait.V*100, t.Num("iowait_warn"), t.Num("iowait_crit"))
	}
	cpus := s.CPUInfo.CPUs.V
	if cpus <= 0 {
		cpus = n.MaxCPU.V
	}
	if cpus > 0 && len(s.LoadAvg) >= 2 && s.LoadAvg[1].Valid {
		per := s.LoadAvg[1].V / cpus
		if sev, lim := sevFor(per, t.Num("load_warn"), t.Num("load_crit")); sev != "" {
			out = append(out, e.finding(n.Node, "", "load", sev,
				fmt.Sprintf("%.2f (%.2f/CPU)", s.LoadAvg[1].V, per), fmt.Sprintf("%s/CPU", fmtNum(lim)),
				fmt.Sprintf("Load average (5 min) do nó %s em %.2f para %.0f CPUs (%.2f por CPU, limite %s)", n.Node, s.LoadAvg[1].V, cpus, per, fmtNum(lim))))
		}
	}
	return out
}

// ----------------------------------------------------------- quorum-cluster

type quorumCluster struct{}

func (quorumCluster) ID() string       { return "quorum-cluster" }
func (quorumCluster) Name() string     { return "Quórum e versões do cluster" }
func (quorumCluster) Category() string { return "infraestrutura" }
func (quorumCluster) Description() string {
	return "Alerta quando o cluster perde quórum, quando um membro está fora do cluster e quando os nós rodam versões diferentes do Proxmox VE."
}
func (quorumCluster) DefaultCron() string { return "*/5 * * * *" }
func (quorumCluster) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		boolean("check_versions", "Comparar versões do PVE entre nós", true, "Gera aviso se os nós não estiverem na mesma versão do pve-manager."),
		boolean("alert_member_offline", "Alertar membro fora do cluster", false, "O robô Saúde dos nós já alerta nó offline; ligue aqui só se ele estiver desativado, para não receber o mesmo alerta em dobro."),
	}
}

type clusterStatusEntry struct {
	Type    string  `json:"type"`
	Name    string  `json:"name"`
	Quorate flexNum `json:"quorate"`
	Online  flexNum `json:"online"`
	Nodes   flexNum `json:"nodes"`
}

type nodeVersion struct {
	Version string `json:"version"`
	Release string `json:"release"`
}

func (quorumCluster) Run(ctx context.Context, e *Env) ([]Finding, error) {
	entries, err := getList[clusterStatusEntry](ctx, e.PVE, "/cluster/status", nil)
	if err != nil {
		return nil, err
	}
	versions := map[string]string{}
	if e.Thresholds.Bool("check_versions") {
		nodes, err := listNodes(ctx, e.PVE)
		if err != nil {
			return nil, err
		}
		for _, n := range onlineNodes(nodes) {
			v, err := getObject[nodeVersion](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/version", nil)
			if err != nil || v.Version == "" {
				// With a node missing the comparison proves nothing either way.
				e.unknown("", "pve-manager", "versoes")
				continue
			}
			versions[n.Node] = v.Version
		}
	}
	return evalQuorum(e, entries, versions), nil
}

func evalQuorum(e *Env, entries []clusterStatusEntry, versions map[string]string) []Finding {
	var out []Finding
	for _, c := range entries {
		if c.Type == "cluster" && c.Quorate.Valid && c.Quorate.V == 0 {
			out = append(out, e.finding("", c.Name, "quorum", SeverityCritical, "0", "1",
				fmt.Sprintf("Cluster %s sem quórum: operações de escrita e HA ficam bloqueadas", c.Name)))
		}
	}
	for _, c := range entries {
		if c.Type == "node" && c.Online.Valid && c.Online.V == 0 {
			sev := SeverityInfo
			if e.Thresholds.Bool("alert_member_offline") {
				sev = SeverityCritical
			}
			out = append(out, e.finding(c.Name, "", "membro_offline", sev, "offline", "online",
				fmt.Sprintf("Nó %s não está online no cluster", c.Name)))
		}
	}
	distinct := map[string][]string{}
	for node, v := range versions {
		distinct[v] = append(distinct[v], node)
	}
	if len(distinct) > 1 {
		parts := make([]string, 0, len(distinct))
		for v, nodes := range distinct {
			sort.Strings(nodes)
			parts = append(parts, fmt.Sprintf("%s: %s", v, strings.Join(nodes, ", ")))
		}
		sort.Strings(parts)
		out = append(out, e.finding("", "pve-manager", "versoes", SeverityWarning, fmt.Sprintf("%d versões", len(distinct)), "1 versão",
			"Nós com versões diferentes do Proxmox VE — "+strings.Join(parts, "; ")))
	}
	return out
}

// ------------------------------------------------------------------ relogio

type relogio struct{}

func (relogio) ID() string       { return "relogio" }
func (relogio) Name() string     { return "Sincronia de relógio" }
func (relogio) Category() string { return "infraestrutura" }
func (relogio) Description() string {
	return "Compara o relógio de cada nó com o do servidor Astronomican. Desvio de horário quebra corosync, Ceph, certificados e backups."
}
func (relogio) DefaultCron() string { return "*/30 * * * *" }
func (relogio) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		integer("drift_warn", "Desvio — aviso", "s", 5, 1, 3600, "drift_crit"),
		integer("drift_crit", "Desvio — crítico", "s", 30, 1, 86400, ""),
	}
}

type nodeTime struct {
	Time     flexNum `json:"time"`
	Timezone string  `json:"timezone"`
}

// maxClockRoundTrip is the slowest request still used to measure drift.
const maxClockRoundTrip = 2 * time.Second

// clock is overridable in tests.
var clock = time.Now

func (relogio) Run(ctx context.Context, e *Env) ([]Finding, error) {
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, n := range onlineNodes(nodes) {
		before := clock()
		t, err := getObject[nodeTime](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/time", nil)
		after := clock()
		// A failed or slow answer says nothing about the clock: the midpoint
		// of a long round trip can be off by more than the warning limit.
		if err != nil || !t.Time.Valid || after.Sub(before) > maxClockRoundTrip {
			e.unknown(n.Node, "", "drift")
			continue
		}
		// The node's answer was produced somewhere between before and after.
		mid := before.Add(after.Sub(before) / 2)
		if f, ok := evalDrift(e, n.Node, t.Time.V, mid); ok {
			out = append(out, f)
		}
	}
	return out, nil
}

func evalDrift(e *Env, node string, nodeEpoch float64, ref time.Time) (Finding, bool) {
	drift := nodeEpoch - float64(ref.UnixNano())/1e9
	abs := math.Abs(drift)
	sev, lim := sevFor(abs, e.Thresholds.Num("drift_warn"), e.Thresholds.Num("drift_crit"))
	if sev == "" {
		return Finding{}, false
	}
	dir := "adiantado"
	if drift < 0 {
		dir = "atrasado"
	}
	return e.finding(node, "", "drift", sev, fmt.Sprintf("%.0fs", abs), fmt.Sprintf("%.0fs", lim),
		fmt.Sprintf("Relógio do nó %s está %.0f segundos %s em relação ao servidor (verifique o NTP/chrony)", node, abs, dir)), true
}
