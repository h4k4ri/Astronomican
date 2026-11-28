package robots

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ------------------------------------------------------------- certificados

type certificados struct{}

func (certificados) ID() string       { return "certificados" }
func (certificados) Name() string     { return "Certificados" }
func (certificados) Category() string { return "manutencao" }
func (certificados) Description() string {
	return "Validade dos certificados TLS de cada nó (pve-ssl, pveproxy-ssl/ACME, CA)."
}
func (certificados) DefaultCron() string { return "0 7 * * *" }
func (certificados) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		integer("crit_days", "Vence em até — crítico", "dias", 7, 0, 365, "warn_days"),
		integer("warn_days", "Vence em até — aviso", "dias", 30, 1, 365, ""),
	}
}

type certInfo struct {
	Filename string  `json:"filename"`
	NotAfter flexNum `json:"notafter"`
	Subject  string  `json:"subject"`
}

func (certificados) Run(ctx context.Context, e *Env) ([]Finding, error) {
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, n := range onlineNodes(nodes) {
		certs, err := getList[certInfo](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/certificates/info", nil)
		if err != nil {
			out = append(out, e.unread(n.Node, "os certificados", err, "expira", "expirado"))
			continue
		}
		out = append(out, evalCerts(e, n.Node, certs)...)
	}
	return out, nil
}

func evalCerts(e *Env, node string, certs []certInfo) []Finding {
	var out []Finding
	for _, c := range certs {
		if !c.NotAfter.Valid || c.NotAfter.V <= 0 {
			continue
		}
		exp := time.Unix(int64(c.NotAfter.V), 0)
		days := exp.Sub(e.Now).Hours() / 24
		name := c.Filename
		if name == "" {
			name = c.Subject
		}
		if days < 0 {
			out = append(out, e.finding(node, name, "expirado", SeverityCritical, fmt.Sprintf("%.0f dias", days), "0 dias",
				fmt.Sprintf("Certificado %s do nó %s expirou em %s", name, node, exp.Format("02/01/2006"))))
			continue
		}
		if sev, lim := sevForLow(days, e.Thresholds.Num("warn_days"), e.Thresholds.Num("crit_days")); sev != "" {
			out = append(out, e.finding(node, name, "expira", sev, fmt.Sprintf("%.0f dias", days), fmt.Sprintf("%s dias", fmtNum(lim)),
				fmt.Sprintf("Certificado %s do nó %s vence em %.0f dias (%s)", name, node, days, exp.Format("02/01/2006"))))
		}
	}
	return out
}

// -------------------------------------------------- atualizacoes-assinatura

type atualizacoesAssinatura struct{}

func (atualizacoesAssinatura) ID() string       { return "atualizacoes-assinatura" }
func (atualizacoesAssinatura) Name() string     { return "Atualizações e assinatura" }
func (atualizacoesAssinatura) Category() string { return "manutencao" }
func (atualizacoesAssinatura) Description() string {
	return "Pacotes pendentes de atualização (lista em cache do apt) e situação da assinatura Proxmox de cada nó."
}
func (atualizacoesAssinatura) DefaultCron() string { return "0 7 * * *" }
func (atualizacoesAssinatura) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		integer("updates_warn", "Atualizações pendentes — aviso acima de", "pacotes", 20, 0, 5000, ""),
		integer("due_days", "Assinatura vence em até", "dias", 30, 1, 365, ""),
		boolean("alert_no_subscription", "Alertar nós sem assinatura", false, "Por padrão, nó sem assinatura é apenas informativo."),
	}
}

type aptUpdate struct {
	Package string `json:"Package"`
}

type subscription struct {
	Status      string `json:"status"`
	Level       string `json:"level"`
	ProductName string `json:"productname"`
	NextDueDate string `json:"nextduedate"`
	Message     string `json:"message"`
}

func (atualizacoesAssinatura) Run(ctx context.Context, e *Env) ([]Finding, error) {
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, n := range onlineNodes(nodes) {
		ups, err := getList[aptUpdate](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/apt/update", nil)
		if err == nil {
			out = append(out, evalUpdates(e, n.Node, len(ups))...)
		} else {
			out = append(out, e.unread(n.Node, "as atualizações", err, "atualizacoes"))
		}
		sub, err := getObject[subscription](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/subscription", nil)
		if err == nil {
			out = append(out, evalSubscription(e, n.Node, sub)...)
		} else {
			out = append(out, e.unread(n.Node, "a assinatura", err, "assinatura_vencimento", "sem_assinatura", "assinatura_invalida"))
		}
	}
	return out, nil
}

func evalUpdates(e *Env, node string, count int) []Finding {
	if count == 0 {
		return nil
	}
	lim := e.Thresholds.Int("updates_warn")
	sev := SeverityInfo
	if count > lim {
		sev = SeverityWarning
	}
	return []Finding{e.finding(node, "apt", "atualizacoes", sev, fmt.Sprintf("%d", count), fmt.Sprintf("%d", lim),
		fmt.Sprintf("Nó %s tem %d pacote(s) com atualização pendente", node, count))}
}

func evalSubscription(e *Env, node string, s *subscription) []Finding {
	st := strings.ToLower(strings.TrimSpace(s.Status))
	switch st {
	case "active":
		if s.NextDueDate == "" {
			return nil
		}
		due, err := time.Parse("2006-01-02", s.NextDueDate)
		if err != nil {
			return nil
		}
		days := due.Sub(e.Now).Hours() / 24
		if days <= e.Thresholds.Num("due_days") {
			sev := SeverityWarning
			if days < 0 {
				sev = SeverityCritical
			}
			return []Finding{e.finding(node, "assinatura", "assinatura_vencimento", sev, fmt.Sprintf("%.0f dias", days), fmt.Sprintf("%d dias", e.Thresholds.Int("due_days")),
				fmt.Sprintf("Assinatura do nó %s vence em %s (%.0f dias)", node, due.Format("02/01/2006"), days))}
		}
		return nil
	case "notfound", "new", "":
		sev := SeverityInfo
		if e.Thresholds.Bool("alert_no_subscription") {
			sev = SeverityWarning
		}
		return []Finding{e.finding(node, "assinatura", "sem_assinatura", sev, "sem assinatura", "active",
			fmt.Sprintf("Nó %s sem assinatura Proxmox (repositório enterprise indisponível)", node))}
	default: // expired, invalid, suspended
		return []Finding{e.finding(node, "assinatura", "assinatura_invalida", SeverityWarning, st, "active",
			fmt.Sprintf("Assinatura do nó %s está %s", node, st))}
	}
}

// ----------------------------------------------------------- tarefas-falhas

type tarefasFalhas struct{}

func (tarefasFalhas) ID() string       { return "tarefas-falhas" }
func (tarefasFalhas) Name() string     { return "Tarefas com falha" }
func (tarefasFalhas) Category() string { return "operacao" }
func (tarefasFalhas) Description() string {
	return "Tarefas do cluster que terminaram com erro na janela configurada, agrupadas por nó e tipo."
}
func (tarefasFalhas) DefaultCron() string { return "0 * * * *" }
func (tarefasFalhas) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		integer("hours", "Janela", "horas", 24, 1, 720, ""),
		integer("crit_count", "Falhas do mesmo tipo — crítico a partir de", "", 5, 1, 1000, ""),
		boolean("exclude_vzdump", "Ignorar vzdump (coberto pelo robô de backups)", true, ""),
		boolean("include_warnings", "Incluir tarefas que terminaram com avisos", false, ""),
	}
}

func (tarefasFalhas) Run(ctx context.Context, e *Env) ([]Finding, error) {
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return nil, err
	}
	since := e.Now.Add(-time.Duration(e.Thresholds.Int("hours")) * time.Hour)
	var out []Finding
	var tasks []pveTask
	for _, n := range onlineNodes(nodes) {
		list, err := nodeTasks(ctx, e.PVE, n.Node, since, "")
		if err != nil {
			out = append(out, e.unread(n.Node, "as tarefas", err, "tarefa_falha"))
		}
		tasks = append(tasks, list...)
	}
	return append(out, evalTasks(e, tasks)...), nil
}

func evalTasks(e *Env, tasks []pveTask) []Finding {
	t := e.Thresholds
	since := float64(e.Now.Add(-time.Duration(t.Int("hours")) * time.Hour).Unix())
	type agg struct {
		node, typ  string
		count      int
		warnOnly   bool
		ids        map[string]bool
		last       float64
		lastStatus string
	}
	groups := map[string]*agg{}
	for _, task := range tasks {
		if task.StartTime.V < since || (t.Bool("exclude_vzdump") && task.Type == "vzdump") {
			continue
		}
		failed, warns := taskFailed(task)
		if !failed && !(warns && t.Bool("include_warnings")) {
			continue
		}
		key := task.Node + "|" + task.Type
		g := groups[key]
		if g == nil {
			g = &agg{node: task.Node, typ: task.Type, warnOnly: true, ids: map[string]bool{}}
			groups[key] = g
		}
		g.count++
		if failed {
			g.warnOnly = false
		}
		if task.ID != "" {
			g.ids[string(task.ID)] = true
		}
		if task.StartTime.V >= g.last {
			g.last, g.lastStatus = task.StartTime.V, task.Status
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []Finding
	for _, k := range keys {
		g := groups[k]
		sev := SeverityWarning
		if g.warnOnly {
			sev = SeverityInfo
		} else if g.count >= t.Int("crit_count") {
			sev = SeverityCritical
		}
		ids := make([]string, 0, len(g.ids))
		for id := range g.ids {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		msg := fmt.Sprintf("%d tarefa(s) %s com falha no nó %s nas últimas %dh", g.count, g.typ, g.node, t.Int("hours"))
		if len(ids) > 0 {
			if len(ids) > 5 {
				ids = append(ids[:5], "…")
			}
			msg += " (" + strings.Join(ids, ", ") + ")"
		}
		msg += " — último erro: " + truncate(g.lastStatus, 120)
		f := e.finding(g.node, g.typ, "tarefa_falha", sev, fmt.Sprintf("%d", g.count), fmt.Sprintf("%d", t.Int("crit_count")), msg)
		// A failure that already happened is announced once (and again if the
		// count reaches critical), not every few hours until it leaves the window.
		f.NoRenotify = true
		out = append(out, f)
	}
	return out
}

// ----------------------------------------------------------- higiene-guests

type higieneGuests struct{}

func (higieneGuests) ID() string       { return "higiene-guests" }
func (higieneGuests) Name() string     { return "Higiene dos guests" }
func (higieneGuests) Category() string { return "operacao" }
func (higieneGuests) Description() string {
	return "Guests travados (lock), snapshots antigos, QEMU guest agent desabilitado e guests com início automático que estão parados."
}
func (higieneGuests) DefaultCron() string { return "0 6 * * *" }
func (higieneGuests) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		integer("snapshot_age_days", "Snapshot antigo a partir de", "dias", 14, 1, 3650, ""),
		boolean("check_agent", "Informar VMs sem QEMU guest agent", true, ""),
		boolean("check_onboot", "Alertar guests com onboot=1 parados", true, ""),
		integer("max_guests", "Máximo de guests inspecionados", "", 100, 1, 2000, ""),
	}
}

type guestConfig struct {
	Agent  flexStr `json:"agent"`
	OnBoot flexNum `json:"onboot"`
}

type snapshotEntry struct {
	Name     string  `json:"name"`
	SnapTime flexNum `json:"snaptime"`
}

type guestDetail struct {
	Res       pveResource
	Config    *guestConfig
	Snapshots []snapshotEntry
}

// guestLockGrace is how long a lock may last before it is worth a message:
// migrations, snapshots and clones hold one while they run.
const guestLockGrace = time.Hour

// guestInspectReserve is the time kept in hand before the run deadline, so a
// large cluster ends with a partial report instead of a timeout.
const guestInspectReserve = 30 * time.Second

func (higieneGuests) Run(ctx context.Context, e *Env) ([]Finding, error) {
	res, err := getList[pveResource](ctx, e.PVE, "/cluster/resources", map[string]string{"type": "vm"})
	if err != nil {
		return nil, err
	}
	var guests []pveResource
	for _, r := range res {
		if (r.Type == "qemu" || r.Type == "lxc") && r.Template.V == 0 && r.VMID.V > 0 && r.Node != "" {
			guests = append(guests, r)
		}
	}
	sort.Slice(guests, func(i, j int) bool { return guests[i].VMID.V < guests[j].VMID.V })
	limit := e.Thresholds.Int("max_guests")
	deadline, hasDeadline := ctx.Deadline()
	var details []guestDetail
	skipped, outOfTime := 0, false
	for i, g := range guests {
		d := guestDetail{Res: g}
		id := fmt.Sprintf("%d", int(g.VMID.V))
		if !outOfTime && hasDeadline && time.Until(deadline) < guestInspectReserve {
			outOfTime = true
		}
		if i >= limit || outOfTime {
			// Only the lock (already in the listing) is checked for these.
			skipped++
			e.unknown(g.Node, id, "snapshot_antigo", "onboot_parado")
			details = append(details, d)
			continue
		}
		base := "/nodes/" + seg(g.Node) + "/" + g.Type + "/" + id
		if cfg, err := getObject[guestConfig](ctx, e.PVE, base+"/config", nil); err == nil {
			d.Config = cfg
		} else {
			e.unknown(g.Node, id, "onboot_parado")
		}
		if snaps, err := getList[snapshotEntry](ctx, e.PVE, base+"/snapshot", nil); err == nil {
			d.Snapshots = snaps
		} else {
			e.unknown(g.Node, id, "snapshot_antigo")
		}
		details = append(details, d)
	}
	out := evalGuests(e, details)
	if skipped > 0 {
		why := fmt.Sprintf("o limite configurado é de %d guests", limit)
		if outOfTime {
			why = "o tempo da execução acabou"
		}
		out = append(out, e.finding("", "guests", "inspecao_parcial", SeverityInfo, fmt.Sprintf("%d de %d", len(guests)-skipped, len(guests)), "",
			fmt.Sprintf("%d de %d guests tiveram só o lock verificado (snapshots, agente e onboot não): %s", skipped, len(guests), why)))
	}
	return out, nil
}

func agentEnabled(v flexStr) bool {
	s := strings.TrimSpace(string(v))
	if s == "" {
		return false
	}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "1" || part == "enabled=1" || part == "enabled=true" {
			return true
		}
	}
	return false
}

func evalGuests(e *Env, details []guestDetail) []Finding {
	t := e.Thresholds
	var out []Finding
	maxAge := t.Num("snapshot_age_days")
	for _, d := range details {
		g := d.Res
		id := int(g.VMID.V)
		label := guestLabel(g.Type, id, g.Name)
		res := fmt.Sprintf("%d", id)
		if g.Lock != "" {
			sev := SeverityWarning
			if g.Lock == "backup" {
				sev = SeverityInfo // held while a backup runs
			}
			f := e.finding(g.Node, res, "lock", sev, g.Lock, "sem lock",
				fmt.Sprintf("%s está com lock \"%s\"", label, g.Lock))
			// Reported now, announced only if it is still there later.
			f.NotifyAfter = guestLockGrace
			out = append(out, f)
		}
		var oldNames []string
		oldest := 0.0
		for _, s := range d.Snapshots {
			if s.Name == "current" || !s.SnapTime.Valid || s.SnapTime.V <= 0 {
				continue
			}
			age := e.Now.Sub(time.Unix(int64(s.SnapTime.V), 0)).Hours() / 24
			if age >= maxAge {
				oldNames = append(oldNames, s.Name)
				if age > oldest {
					oldest = age
				}
			}
		}
		if len(oldNames) > 0 {
			sort.Strings(oldNames)
			out = append(out, e.finding(g.Node, res, "snapshot_antigo", SeverityWarning, fmt.Sprintf("%.0f dias", oldest), fmt.Sprintf("%s dias", fmtNum(maxAge)),
				fmt.Sprintf("%s tem %d snapshot(s) com mais de %s dias (%s); snapshots antigos crescem e degradam o desempenho", label, len(oldNames), fmtNum(maxAge), truncate(strings.Join(oldNames, ", "), 120))))
		}
		if d.Config == nil {
			continue
		}
		if t.Bool("check_agent") && g.Type == "qemu" && !agentEnabled(d.Config.Agent) {
			out = append(out, e.finding(g.Node, res, "agente", SeverityInfo, "desabilitado", "habilitado",
				fmt.Sprintf("%s não tem o QEMU guest agent habilitado (sem IP, freeze de FS no backup e desligamento limpo)", label)))
		}
		if t.Bool("check_onboot") && d.Config.OnBoot.V == 1 && g.Status == "stopped" {
			out = append(out, e.finding(g.Node, res, "onboot_parado", SeverityWarning, "stopped", "running",
				fmt.Sprintf("%s está configurado para iniciar com o nó (onboot=1) mas está parado", label)))
		}
	}
	return out
}
