package robots

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ------------------------------------------------------------------ backups

type backups struct{}

func (backups) ID() string       { return "backups" }
func (backups) Name() string     { return "Backups" }
func (backups) Category() string { return "protecao" }
func (backups) Description() string {
	return "Guests sem job de backup, tarefas vzdump com falha e guests cujo backup mais recente está antigo (lê o conteúdo dos storages de backup)."
}
func (backups) DefaultCron() string { return "0 */6 * * *" }
func (backups) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		boolean("check_not_backed_up", "Alertar guests sem job de backup", true, ""),
		integer("failed_hours", "Janela de falhas do vzdump", "horas", 24, 1, 720, ""),
		boolean("check_backup_age", "Verificar idade do último backup", true, "Lista o conteúdo de cada storage de backup (uma requisição por storage)."),
		// A backstop for backups that silently stopped; failed runs are caught
		// right away by the vzdump check. The defaults leave room for weekly jobs.
		integer("age_warn_days", "Idade do último backup — aviso", "dias", 8, 1, 365, "age_crit_days"),
		integer("age_crit_days", "Idade do último backup — crítico", "dias", 15, 1, 365, ""),
		integer("max_backup_storages", "Máximo de storages de backup consultados", "", 10, 1, 100, ""),
	}
}

type notBackedUp struct {
	VMID flexNum `json:"vmid"`
	Name string  `json:"name"`
	Type string  `json:"type"`
}

type backupVolume struct {
	VolID string  `json:"volid"`
	VMID  flexNum `json:"vmid"`
	CTime flexNum `json:"ctime"`
}

type backupData struct {
	NotBackedUp []notBackedUp
	Tasks       []pveTask
	Guests      []pveResource
	// Newest backup ctime per vmid, from the scanned storages.
	Newest map[int]float64
	// Complete is true when every backup storage was scanned. Only then is the
	// newest backup of a guest really known: with a storage missing, an older
	// copy elsewhere would look like the latest one.
	Complete bool
	Scanned  int
	// Storages is how many backup storages exist.
	Storages int
	// JobsKnown is true when NotBackedUp was read, so a guest absent from it
	// is known to be covered by a job.
	JobsKnown bool
}

func (r backups) Run(ctx context.Context, e *Env) ([]Finding, error) {
	t := e.Thresholds
	d := backupData{Newest: map[int]float64{}}
	var out []Finding
	var errs []string
	if t.Bool("check_not_backed_up") {
		nb, err := getList[notBackedUp](ctx, e.PVE, "/cluster/backup-info/not-backed-up", nil)
		if err != nil {
			errs = append(errs, err.Error())
			out = append(out, e.unread("", "os guests sem job de backup", err, "sem_job"))
		} else {
			d.NotBackedUp, d.JobsKnown = nb, true
		}
	}

	// Failed vzdump runs, from each node's task archive.
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return nil, err
	}
	since := e.Now.Add(-time.Duration(t.Int("failed_hours")) * time.Hour)
	for _, n := range onlineNodes(nodes) {
		tasks, err := nodeTasks(ctx, e.PVE, n.Node, since, "vzdump")
		if err != nil {
			errs = append(errs, err.Error())
			out = append(out, e.unread(n.Node, "as tarefas de backup", err, "vzdump_falha"))
		}
		d.Tasks = append(d.Tasks, tasks...)
	}

	if t.Bool("check_backup_age") {
		res, err := getList[pveResource](ctx, e.PVE, "/cluster/resources", nil)
		if err != nil {
			return nil, err
		}
		type target struct{ node, storage string }
		var targets []target
		sharedSeen := map[string]bool{}
		for _, x := range res {
			switch x.Type {
			case "qemu", "lxc":
				if x.Template.V == 0 {
					d.Guests = append(d.Guests, x)
				}
			case "storage":
				if !hasContent(x.Content, "backup") || x.Status != "available" {
					continue
				}
				if x.Shared.V != 0 {
					if sharedSeen[x.Storage] {
						continue
					}
					sharedSeen[x.Storage] = true
				}
				targets = append(targets, target{x.Node, x.Storage})
			}
		}
		sort.Slice(targets, func(i, j int) bool {
			return targets[i].storage+targets[i].node < targets[j].storage+targets[j].node
		})
		d.Storages = len(targets)
		d.Complete = len(targets) > 0
		for i, tg := range targets {
			if i >= t.Int("max_backup_storages") {
				d.Complete = false
				break
			}
			vols, err := getList[backupVolume](ctx, e.PVE, "/nodes/"+seg(tg.node)+"/storage/"+seg(tg.storage)+"/content",
				map[string]string{"content": "backup"})
			if err != nil {
				d.Complete = false
				out = append(out, e.unread(tg.node, "os backups do storage "+tg.storage, err))
				continue
			}
			d.Scanned++
			for _, v := range vols {
				id := int(v.VMID.V)
				if id > 0 && v.CTime.V > d.Newest[id] {
					d.Newest[id] = v.CTime.V
				}
			}
		}
		if !d.Complete && d.Storages > 0 {
			e.unknown("", "", "backup_antigo", "sem_backup")
			if d.Scanned > 0 || d.Storages > t.Int("max_backup_storages") {
				out = append(out, e.finding("", "storages", "idade_nao_avaliada", SeverityInfo, fmt.Sprintf("%d de %d", d.Scanned, d.Storages), "",
					fmt.Sprintf("A idade dos backups não foi avaliada: só %d de %d storages de backup foram lidos (limite configurado: %d)",
						d.Scanned, d.Storages, t.Int("max_backup_storages"))))
			}
		}
	}
	out = append(out, evalBackups(e, d)...)
	if len(errs) > 0 && len(d.Tasks) == 0 && len(d.NotBackedUp) == 0 && d.Scanned == 0 {
		return out, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return out, nil
}

func hasContent(content, want string) bool {
	for _, c := range strings.Split(content, ",") {
		if strings.TrimSpace(c) == want {
			return true
		}
	}
	return false
}

func evalBackups(e *Env, d backupData) []Finding {
	t := e.Thresholds
	var out []Finding
	unprotected := map[int]bool{}
	for _, g := range d.NotBackedUp {
		id := int(g.VMID.V)
		if id <= 0 {
			continue
		}
		unprotected[id] = true
		out = append(out, e.finding("", fmt.Sprintf("%d", id), "sem_job", SeverityWarning, "sem job", "job de backup",
			fmt.Sprintf("%s não está em nenhum job de backup", guestLabel(g.Type, id, g.Name))))
	}

	// Failed vzdump tasks in the window, grouped per node+guest.
	since := float64(e.Now.Add(-time.Duration(t.Int("failed_hours")) * time.Hour).Unix())
	type agg struct {
		node, id   string
		count      int
		warnOnly   bool
		last       float64
		lastStatus string
	}
	groups := map[string]*agg{}
	for _, task := range d.Tasks {
		if task.Type != "vzdump" || task.StartTime.V < since {
			continue
		}
		failed, warns := taskFailed(task)
		if !failed && !warns {
			continue
		}
		key := task.Node + "|" + string(task.ID)
		g := groups[key]
		if g == nil {
			g = &agg{node: task.Node, id: string(task.ID), warnOnly: true}
			groups[key] = g
		}
		g.count++
		if failed {
			g.warnOnly = false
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
	for _, k := range keys {
		g := groups[k]
		what := "job de backup"
		res := "vzdump"
		if g.id != "" {
			what = "backup do guest " + g.id
			res = g.id
		}
		sev := SeverityCritical
		verb := "falhou"
		if g.warnOnly {
			sev, verb = SeverityWarning, "terminou com avisos"
		}
		f := e.finding(g.node, res, "vzdump_falha", sev, fmt.Sprintf("%d", g.count), "0",
			fmt.Sprintf("%s no nó %s %s %d vez(es) nas últimas %dh (último: %s)", capitalize(what), g.node, verb, g.count, t.Int("failed_hours"), truncate(g.lastStatus, 120)))
		f.NoRenotify = true
		out = append(out, f)
	}

	// Age of the newest backup: only when every backup storage was read.
	if d.Complete {
		for _, g := range d.Guests {
			id := int(g.VMID.V)
			if id <= 0 || unprotected[id] {
				continue
			}
			label := guestLabel(g.Type, id, g.Name)
			newest, ok := d.Newest[id]
			if !ok {
				msg := fmt.Sprintf("Nenhum backup de %s foi encontrado nos storages", label)
				if d.JobsKnown {
					msg = fmt.Sprintf("%s tem job de backup mas nenhum backup foi encontrado nos storages", label)
				}
				out = append(out, e.finding(g.Node, fmt.Sprintf("%d", id), "sem_backup", SeverityWarning, "nenhum", "", msg))
				continue
			}
			ageDays := e.Now.Sub(time.Unix(int64(newest), 0)).Hours() / 24
			if sev, lim := sevFor(ageDays, t.Num("age_warn_days"), t.Num("age_crit_days")); sev != "" {
				out = append(out, e.finding(g.Node, fmt.Sprintf("%d", id), "backup_antigo", sev, fmt.Sprintf("%.1f dias", ageDays), fmt.Sprintf("%s dias", fmtNum(lim)),
					fmt.Sprintf("Último backup de %s tem %.1f dias", label, ageDays)))
			}
		}
	}
	return out
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// ------------------------------------------------------------ ha-replicacao

type haReplicacao struct{}

func (haReplicacao) ID() string       { return "ha-replicacao" }
func (haReplicacao) Name() string     { return "HA e replicação" }
func (haReplicacao) Category() string { return "protecao" }
func (haReplicacao) Description() string {
	return "Recursos de HA em erro, fence ou recuperação, LRM sem atualizar e jobs de replicação com falha."
}
func (haReplicacao) DefaultCron() string { return "*/10 * * * *" }
func (haReplicacao) ThresholdSchema() []ThresholdField {
	return []ThresholdField{
		integer("repl_fail_crit", "Falhas seguidas de replicação — crítico", "", 3, 1, 100, ""),
	}
}

type haStatus struct {
	ID      string  `json:"id"`
	Type    string  `json:"type"`
	Status  string  `json:"status"`
	Node    string  `json:"node"`
	SID     string  `json:"sid"`
	State   string  `json:"state"`
	Quorate flexNum `json:"quorate"`
}

type replJob struct {
	ID        string  `json:"id"`
	Guest     flexNum `json:"guest"`
	Target    string  `json:"target"`
	Source    string  `json:"source"`
	FailCount flexNum `json:"fail_count"`
	Error     string  `json:"error"`
}

func (haReplicacao) Run(ctx context.Context, e *Env) ([]Finding, error) {
	var out []Finding
	ha, haErr := getList[haStatus](ctx, e.PVE, "/cluster/ha/status/current", nil)
	// HA is optional (a cluster without it answers an empty list), but a read
	// that failed must not close the open HA alerts.
	if haErr != nil && !featureAbsent(haErr) {
		out = append(out, e.unread("", "o estado do HA", haErr, "ha_quorum", "ha_lrm", "ha_servico"))
	}
	nodes, err := listNodes(ctx, e.PVE)
	if err != nil {
		return nil, err
	}
	repl := map[string]replJob{}
	for _, n := range onlineNodes(nodes) {
		jobs, err := getList[replJob](ctx, e.PVE, "/nodes/"+seg(n.Node)+"/replication", nil)
		if err != nil {
			if !featureAbsent(err) {
				out = append(out, e.unread(n.Node, "os jobs de replicação", err, "replicacao"))
			}
			continue
		}
		for _, j := range jobs {
			if j.Source == "" {
				j.Source = n.Node
			}
			repl[j.ID] = j
		}
	}
	jobs := make([]replJob, 0, len(repl))
	for _, j := range repl {
		jobs = append(jobs, j)
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].ID < jobs[j].ID })
	return append(out, evalHA(e, ha, jobs)...), nil
}

func evalHA(e *Env, ha []haStatus, jobs []replJob) []Finding {
	var out []Finding
	// An LRM with nothing to manage stops refreshing its timestamp, which is
	// normal: it only matters when HA resources exist.
	services := 0
	for _, s := range ha {
		if s.Type == "service" {
			services++
		}
	}
	for _, s := range ha {
		switch s.Type {
		case "quorum":
			if st := strings.ToUpper(strings.TrimSpace(s.Status)); st != "" && st != "OK" {
				out = append(out, e.finding(s.Node, "ha:quorum", "ha_quorum", SeverityCritical, s.Status, "OK",
					"Gerenciador de HA sem quórum: "+s.Status))
			}
		case "lrm":
			low := strings.ToLower(s.Status)
			if services > 0 && (strings.Contains(low, "old timestamp") || strings.Contains(low, "dead")) {
				out = append(out, e.finding(s.Node, "lrm:"+s.Node, "ha_lrm", SeverityWarning, s.Status, "active/idle",
					fmt.Sprintf("LRM do nó %s não está atualizando (%s)", s.Node, s.Status)))
			}
		case "service":
			sid := s.SID
			if sid == "" {
				sid = strings.TrimPrefix(s.ID, "service:")
			}
			switch strings.ToLower(s.State) {
			case "error":
				out = append(out, e.finding(s.Node, sid, "ha_servico", SeverityCritical, s.State, "started",
					fmt.Sprintf("Recurso de HA %s está em erro (nó %s)", sid, s.Node)))
			case "fence", "recovery":
				out = append(out, e.finding(s.Node, sid, "ha_servico", SeverityCritical, s.State, "started",
					fmt.Sprintf("Recurso de HA %s em %s: o nó %s pode ter falhado", sid, s.State, s.Node)))
			}
		}
	}
	crit := e.Thresholds.Num("repl_fail_crit")
	for _, j := range jobs {
		if j.FailCount.V <= 0 && j.Error == "" {
			continue
		}
		sev := SeverityWarning
		if j.FailCount.V >= crit {
			sev = SeverityCritical
		}
		msg := fmt.Sprintf("Replicação %s (guest %d → %s) com %d falha(s)", j.ID, int(j.Guest.V), j.Target, int(j.FailCount.V))
		if j.Error != "" {
			msg += ": " + truncate(j.Error, 160)
		}
		out = append(out, e.finding(j.Source, "replicacao:"+j.ID, "replicacao", sev, fmt.Sprintf("%d", int(j.FailCount.V)), fmt.Sprintf("%s", fmtNum(crit)), msg))
	}
	return out
}
