package robots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/luthermonson/go-proxmox"
)

// fakePVE answers GETs from canned JSON keyed by path (the "data" payload).
type fakePVE struct {
	routes map[string]string
	errs   map[string]error
	calls  []string
}

func (f *fakePVE) Get(ctx context.Context, path string, v any) error {
	return f.GetWithParams(ctx, path, nil, v)
}

func (f *fakePVE) GetWithParams(_ context.Context, path string, _ any, v any) error {
	f.calls = append(f.calls, path)
	if err, ok := f.errs[path]; ok {
		return err
	}
	body, ok := f.routes[path]
	if !ok {
		body = "null"
	}
	return json.Unmarshal([]byte(body), v)
}

// proxmoxErrNotAuthorized is what the PVE client returns for a missing privilege.
var proxmoxErrNotAuthorized = proxmox.ErrNotAuthorized

var testNow = time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)

func env(r Robot, pve PVE, overrides map[string]any) *Env {
	return &Env{
		Conn:       ConnectionRef{ID: "c1", Name: "cluster-a"},
		PVE:        pve,
		Thresholds: MergeThresholds(r.ThresholdSchema(), overrides),
		Now:        testNow,
	}
}

func checks(fs []Finding) map[string]Severity {
	out := map[string]Severity{}
	for _, f := range fs {
		key := f.Check
		if f.Resource != "" {
			key += ":" + f.Resource
		}
		if f.Node != "" {
			key = f.Node + "/" + key
		}
		out[key] = f.Severity
	}
	return out
}

func keys(m map[string]Severity) string {
	ks := make([]string, 0, len(m))
	for k, v := range m {
		ks = append(ks, k+"="+string(v))
	}
	sort.Strings(ks)
	return strings.Join(ks, " ")
}

// ------------------------------------------------------------------- cron

func TestValidateCron(t *testing.T) {
	ok := []string{"*/5 * * * *", "0 7 * * *", "0 * * * *", "*/15 * * * *", "30 2 * * 1-5", "0 */6 * * *"}
	for _, e := range ok {
		if err := ValidateCron(e); err != nil {
			t.Errorf("%q should be valid: %v", e, err)
		}
	}
	bad := []string{"", "* * * *", "* * * * * *", "@hourly", "@every 5m", "* * * * *", "*/2 * * * *", "0,1 * * * *", "61 * * * *", "abc * * * *"}
	for _, e := range bad {
		if err := ValidateCron(e); err == nil {
			t.Errorf("%q should be invalid", e)
		}
	}
}

func TestDueAtAndNextRun(t *testing.T) {
	sched, err := ParseCron("*/15 * * * *")
	if err != nil {
		t.Fatal(err)
	}
	if !dueAt(sched, time.Date(2026, 1, 1, 10, 30, 0, 0, time.UTC)) {
		t.Error("10:30 should be due")
	}
	if dueAt(sched, time.Date(2026, 1, 1, 10, 31, 0, 0, time.UTC)) {
		t.Error("10:31 should not be due")
	}
	n := NextRun("0 7 * * *", time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC))
	if n == nil || !n.Equal(time.Date(2026, 1, 2, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("next run = %v", n)
	}
}

// ------------------------------------------------------------- thresholds

func TestMergeThresholds(t *testing.T) {
	schema := saudeNos{}.ThresholdSchema()
	th := MergeThresholds(schema, map[string]any{"cpu_warn": 70.0, "unknown": 1.0, "mem_crit": "lots"})
	if th.Num("cpu_warn") != 70 {
		t.Errorf("cpu_warn = %v", th["cpu_warn"])
	}
	if th.Num("mem_crit") != 95 {
		t.Errorf("bad saved value must fall back to default, got %v", th["mem_crit"])
	}
	if _, ok := th["unknown"]; ok {
		t.Error("unknown keys must be dropped")
	}
	if th.Num("swap_warn") != 50 {
		t.Errorf("defaults must be present, swap_warn = %v", th["swap_warn"])
	}
}

func TestValidateThresholds(t *testing.T) {
	schema := saudeNos{}.ThresholdSchema()
	if _, err := ValidateThresholds(schema, map[string]any{"cpu_warn": json.Number("90")}); err != nil {
		t.Errorf("valid input rejected: %v", err)
	}
	cases := []map[string]any{
		{"nope": 1.0},
		{"cpu_warn": 150.0},
		{"cpu_warn": "x"},
		{"cpu_warn": 99.0}, // above cpu_crit (95)
	}
	for _, c := range cases {
		if _, err := ValidateThresholds(schema, c); err == nil {
			t.Errorf("%v should be rejected", c)
		}
	}
	if _, err := ValidateThresholds(relogio{}.ThresholdSchema(), map[string]any{"drift_warn": 2.5}); err == nil {
		t.Error("integer threshold must reject fractions")
	}
	if _, err := ValidateThresholds(discos{}.ThresholdSchema(), map[string]any{"report_unknown_smart": 1.0}); err == nil {
		t.Error("boolean threshold must reject numbers")
	}
	// Inverted pair (lower is worse): crit must not exceed warn.
	if _, err := ValidateThresholds(discos{}.ThresholdSchema(), map[string]any{"wearout_crit": 30.0}); err == nil {
		t.Error("wearout_crit above wearout_warn should be rejected")
	}
}

func TestAllRobotsHaveValidDefaults(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range All() {
		if seen[r.ID()] {
			t.Errorf("duplicate id %s", r.ID())
		}
		seen[r.ID()] = true
		if err := ValidateCron(r.DefaultCron()); err != nil {
			t.Errorf("%s default cron: %v", r.ID(), err)
		}
		if _, err := ValidateThresholds(r.ThresholdSchema(), map[string]any{}); err != nil {
			t.Errorf("%s default thresholds: %v", r.ID(), err)
		}
		if categoryLabels[r.Category()] == "" {
			t.Errorf("%s unknown category %s", r.ID(), r.Category())
		}
	}
	if r, ok := Lookup("health-check"); !ok || r.ID() != "saude-nos" {
		t.Error("health-check must alias saude-nos")
	}
}

// ------------------------------------------------------------------ dedup

func fnd(fp string, sev Severity) Finding {
	return Finding{ConnectionID: "c1", Check: "cpu", Severity: sev, Message: "m " + fp, Fingerprint: fp}
}

func TestDedupNewAndQuiet(t *testing.T) {
	now := testNow
	d := Dedup(nil, []Finding{fnd("a", SeverityWarning), fnd("b", SeverityInfo)}, nil, nil, SeverityWarning, now)
	if len(d.Notify) != 1 || d.Notify[0].Fingerprint != "a" {
		t.Fatalf("new warning must be notified, info never: %+v", d.Notify)
	}
	if len(d.Upserts) != 1 || d.Upserts[0].LastNotifiedAt == nil {
		t.Fatalf("upserts = %+v", d.Upserts)
	}
	notified := now.Add(-time.Hour)
	prev := map[string]AlertState{"a": {Fingerprint: "a", ConnectionID: "c1", Severity: SeverityWarning, LastNotifiedAt: &notified, FirstSeenAt: now.Add(-2 * time.Hour)}}
	d = Dedup(prev, []Finding{fnd("a", SeverityWarning)}, nil, nil, SeverityWarning, now)
	if len(d.Notify) != 0 {
		t.Error("an alert notified 1h ago must stay quiet")
	}
	if !d.Upserts[0].FirstSeenAt.Equal(now.Add(-2 * time.Hour)) {
		t.Error("first_seen must be kept")
	}
}

func TestDedupRenotifyAndEscalation(t *testing.T) {
	now := testNow
	old := now.Add(-7 * time.Hour)
	prev := map[string]AlertState{"a": {Fingerprint: "a", ConnectionID: "c1", Severity: SeverityWarning, LastNotifiedAt: &old}}
	if d := Dedup(prev, []Finding{fnd("a", SeverityWarning)}, nil, nil, SeverityWarning, now); len(d.Notify) != 1 {
		t.Error("must re-notify after 6h")
	}
	recent := now.Add(-10 * time.Minute)
	prev["a"] = AlertState{Fingerprint: "a", ConnectionID: "c1", Severity: SeverityWarning, LastNotifiedAt: &recent}
	if d := Dedup(prev, []Finding{fnd("a", SeverityCritical)}, nil, nil, SeverityWarning, now); len(d.Notify) != 1 {
		t.Error("escalation to critical must notify")
	}
	// Below the minimum severity: tracked, not notified; later escalation notifies.
	d := Dedup(nil, []Finding{fnd("a", SeverityWarning)}, nil, nil, SeverityCritical, now)
	if len(d.Notify) != 0 || len(d.Upserts) != 1 || d.Upserts[0].LastNotifiedAt != nil {
		t.Errorf("warning under min=critical must be tracked silently: %+v", d)
	}
	prev = map[string]AlertState{"a": d.Upserts[0]}
	if d := Dedup(prev, []Finding{fnd("a", SeverityCritical)}, nil, nil, SeverityCritical, now); len(d.Notify) != 1 {
		t.Error("escalation past min severity must notify")
	}
}

func TestDedupResolved(t *testing.T) {
	now := testNow
	n := now.Add(-time.Hour)
	prev := map[string]AlertState{
		"a":    {Fingerprint: "a", ConnectionID: "c1", Check: "cpu", Severity: SeverityWarning, LastNotifiedAt: &n},
		"b":    {Fingerprint: "b", ConnectionID: "c2", Check: "cpu", Severity: SeverityWarning, LastNotifiedAt: &n},
		"comm": {Fingerprint: "comm", ConnectionID: "c3", Check: CheckCommunication, Severity: SeverityCritical, LastNotifiedAt: &n},
		"q":    {Fingerprint: "q", ConnectionID: "c1", Check: "mem", Severity: SeverityWarning},
		"gone": {Fingerprint: "gone", ConnectionID: "c1", Resolved: true},
	}
	// c2 failed this run: its alerts are unknown, not resolved.
	d := Dedup(prev, nil, map[string]bool{"c2": true}, nil, SeverityWarning, now)
	got := map[string]bool{}
	for _, r := range d.Resolved {
		got[r.Fingerprint] = true
	}
	if !got["a"] || got["b"] || !got["comm"] || !got["q"] || got["gone"] {
		t.Errorf("resolved = %v", got)
	}
	if len(d.ResolvedNotify) != 2 {
		t.Errorf("only notified alerts get a resolved message, got %d", len(d.ResolvedNotify))
	}
	// A resolved alert that comes back is new again.
	d = Dedup(map[string]AlertState{"gone": {Fingerprint: "gone", Resolved: true, LastNotifiedAt: &n}}, []Finding{fnd("gone", SeverityWarning)}, nil, nil, SeverityWarning, now)
	if len(d.Notify) != 1 {
		t.Error("reopened alert must notify")
	}
}

func TestFingerprintStableAcrossValues(t *testing.T) {
	a := Finding{ConnectionID: "c1", Node: "pve1", Check: "cpu", Value: "91%", Severity: SeverityWarning}
	b := a
	b.Value, b.Severity, b.Message = "97%", SeverityCritical, "other"
	if ComputeFingerprint("saude-nos", a) != ComputeFingerprint("saude-nos", b) {
		t.Error("fingerprint must ignore value/severity/message")
	}
	b.Node = "pve2"
	if ComputeFingerprint("saude-nos", a) == ComputeFingerprint("saude-nos", b) {
		t.Error("fingerprint must depend on the node")
	}
}

// ----------------------------------------------------------------- robots

func TestSaudeNos(t *testing.T) {
	pve := &fakePVE{routes: map[string]string{
		"/nodes": `[{"node":"pve1","status":"online","maxcpu":8},{"node":"pve2","status":"offline"},{"node":"pve3","status":"online","maxcpu":4}]`,
		"/nodes/pve1/status": `{"cpu":0.97,"wait":0.12,"loadavg":["9.10","12.40","8.00"],"cpuinfo":{"cpus":8},
			"memory":{"total":100,"used":50},"swap":{"total":100,"used":85},"rootfs":{"total":100,"used":82}}`,
		"/nodes/pve3/status": `{"cpu":0.10,"wait":0.001,"loadavg":["0.1","0.2","0.3"],"cpuinfo":{"cpus":4},
			"memory":{"total":100,"used":40},"swap":{"total":0,"used":0},"rootfs":{"total":100,"used":10}}`,
	}}
	r := saudeNos{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	got := checks(fs)
	want := map[string]Severity{
		"pve2/offline": SeverityCritical,
		"pve1/cpu":     SeverityCritical,
		"pve1/iowait":  SeverityWarning,
		"pve1/swap":    SeverityCritical,
		"pve1/rootfs":  SeverityWarning,
		"pve1/load":    SeverityWarning, // 12.4 / 8 = 1.55 per CPU
	}
	if keys(got) != keys(want) {
		t.Errorf("got  %s\nwant %s", keys(got), keys(want))
	}
	for _, c := range pve.calls {
		if c == "/nodes/pve2/status" {
			t.Error("offline node status must not be queried")
		}
	}
}

func TestQuorum(t *testing.T) {
	pve := &fakePVE{routes: map[string]string{
		"/cluster/status": `[{"type":"cluster","name":"prod","quorate":0,"nodes":3},
			{"type":"node","name":"pve1","online":1},{"type":"node","name":"pve2","online":0},{"type":"node","name":"pve3","online":1}]`,
		"/nodes":              `[{"node":"pve1","status":"online"},{"node":"pve2","status":"offline"},{"node":"pve3","status":"online"}]`,
		"/nodes/pve1/version": `{"version":"8.2.4","release":"8.2"}`,
		"/nodes/pve3/version": `{"version":"8.1.10","release":"8.1"}`,
	}}
	r := quorumCluster{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	got := checks(fs)
	// The offline member is informational by default: "Saúde dos nós" alerts it.
	if got["quorum:prod"] != SeverityCritical || got["pve2/membro_offline"] != SeverityInfo || got["versoes:pve-manager"] != SeverityWarning || len(got) != 3 {
		t.Errorf("got %s", keys(got))
	}
	fs, _ = r.Run(context.Background(), env(r, pve, map[string]any{"alert_member_offline": true}))
	if got := checks(fs); got["pve2/membro_offline"] != SeverityCritical {
		t.Errorf("opt-in member alert: got %s", keys(got))
	}
}

func TestDiscos(t *testing.T) {
	pve := &fakePVE{routes: map[string]string{
		"/nodes": `[{"node":"pve1","status":"online"}]`,
		"/nodes/pve1/disks/list": `[
			{"devpath":"/dev/sda","model":"Samsung SSD 870","health":"PASSED","wearout":8,"type":"ssd"},
			{"devpath":"/dev/sdb","model":"WD Red","health":"FAILED","wearout":"N/A","type":"hdd"},
			{"devpath":"/dev/nvme0n1","model":"Kingston","health":"OK","wearout":"18","type":"nvme"},
			{"devpath":"/dev/sdc","health":"UNKNOWN","wearout":"N/A"},
			{"devpath":"/dev/sdd","health":"PASSED","wearout":97}]`,
		"/nodes/pve1/disks/zfs": `[{"name":"rpool","health":"ONLINE"},{"name":"tank","health":"DEGRADED"}]`,
	}}
	r := discos{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Severity{
		"pve1/desgaste:/dev/sda":     SeverityCritical,
		"pve1/smart:/dev/sdb":        SeverityCritical,
		"pve1/desgaste:/dev/nvme0n1": SeverityWarning,
		"pve1/zfs:zfs:tank":          SeverityCritical,
	}
	if got := checks(fs); keys(got) != keys(want) {
		t.Errorf("got  %s\nwant %s", keys(got), keys(want))
	}
}

func TestCertificados(t *testing.T) {
	day := int64(86400)
	now := testNow.Unix()
	pve := &fakePVE{routes: map[string]string{
		"/nodes": `[{"node":"pve1","status":"online"}]`,
		"/nodes/pve1/certificates/info": fmt.Sprintf(`[
			{"filename":"pve-root-ca.pem","notafter":%d},
			{"filename":"pve-ssl.pem","notafter":%d},
			{"filename":"pveproxy-ssl.pem","notafter":%d},
			{"filename":"old.pem","notafter":%d}]`, now+3650*day, now+10*day, now+3*day, now-day),
	}}
	r := certificados{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Severity{
		"pve1/expira:pve-ssl.pem":      SeverityWarning,
		"pve1/expira:pveproxy-ssl.pem": SeverityCritical,
		"pve1/expirado:old.pem":        SeverityCritical,
	}
	if got := checks(fs); keys(got) != keys(want) {
		t.Errorf("got  %s\nwant %s", keys(got), keys(want))
	}
}

func TestStorageUsageInactiveAndTrend(t *testing.T) {
	gib := 1024.0 * 1024 * 1024
	var pts []string
	// 100 GiB storage growing 2 GiB/day, at 90 GiB now: ~5 days left.
	for i := 0; i < 7; i++ {
		ts := testNow.Add(time.Duration(i-6) * 24 * time.Hour).Unix()
		pts = append(pts, fmt.Sprintf(`{"time":%d,"used":%f,"total":%f}`, ts, (78+2*float64(i))*gib, 100*gib))
	}
	pve := &fakePVE{routes: map[string]string{
		"/nodes": `[{"node":"pve1","status":"online"},{"node":"pve2","status":"online"}]`,
		"/nodes/pve1/storage": fmt.Sprintf(`[
			{"storage":"local","active":1,"enabled":1,"shared":0,"total":%f,"used":%f},
			{"storage":"nfs","active":1,"enabled":1,"shared":1,"total":100,"used":95},
			{"storage":"off","active":0,"enabled":0,"shared":0,"total":0,"used":0}]`, 100*gib, 90*gib),
		"/nodes/pve2/storage": `[
			{"storage":"nfs","active":1,"enabled":1,"shared":1,"total":100,"used":95},
			{"storage":"iscsi","active":0,"enabled":1,"shared":0}]`,
		"/nodes/pve1/storage/local/rrddata": "[" + strings.Join(pts, ",") + "]",
	}}
	r := storageRobot{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Severity{
		"pve1/uso:local":            SeverityCritical, // 90% >= 90
		"uso:nfs":                   SeverityCritical, // shared, reported once without node
		"pve2/inativo:iscsi":        SeverityCritical,
		"pve1/previsao_cheio:local": SeverityWarning, // ~5 days
	}
	if got := checks(fs); keys(got) != keys(want) {
		t.Errorf("got  %s\nwant %s", keys(got), keys(want))
	}
}

func TestBackups(t *testing.T) {
	day := int64(86400)
	now := testNow.Unix()
	pve := &fakePVE{routes: map[string]string{
		"/cluster/backup-info/not-backed-up": `[{"vmid":300,"name":"scratch","type":"qemu"}]`,
		"/nodes":                             `[{"node":"pve1","status":"online"}]`,
		"/nodes/pve1/tasks": fmt.Sprintf(`[
			{"upid":"u1","node":"pve1","type":"vzdump","id":"100","status":"job errors","starttime":%d},
			{"upid":"u2","node":"pve1","type":"vzdump","id":"101","status":"OK","starttime":%d},
			{"upid":"u3","node":"pve1","type":"vzdump","id":"102","status":"job errors","starttime":%d},
			{"upid":"u4","node":"pve1","type":"qmstart","id":"100","status":"error","starttime":%d}]`,
			now-3600, now-3600, now-3*day, now-60),
		"/cluster/resources": `[
			{"type":"qemu","vmid":100,"name":"web","node":"pve1","status":"running"},
			{"type":"qemu","vmid":101,"name":"db","node":"pve1","status":"running"},
			{"type":"lxc","vmid":200,"name":"dns","node":"pve1","status":"running"},
			{"type":"qemu","vmid":300,"name":"scratch","node":"pve1","status":"stopped"},
			{"type":"qemu","vmid":900,"name":"tpl","node":"pve1","template":1},
			{"type":"storage","storage":"pbs","node":"pve1","content":"backup","status":"available","shared":1},
			{"type":"storage","storage":"pbs","node":"pve2","content":"backup","status":"available","shared":1},
			{"type":"storage","storage":"local","node":"pve1","content":"iso,vztmpl","status":"available"}]`,
		"/nodes/pve1/storage/pbs/content": fmt.Sprintf(`[
			{"volid":"pbs:backup/vm/100/a","vmid":100,"ctime":%d},
			{"volid":"pbs:backup/vm/100/b","vmid":100,"ctime":%d},
			{"volid":"pbs:backup/vm/101/a","vmid":101,"ctime":%d}]`, now-10*day, now-8*day, now-3*day),
	}}
	r := backups{}
	fs, err := r.Run(context.Background(), env(r, pve, map[string]any{"age_warn_days": 2.0, "age_crit_days": 7.0}))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Severity{
		"sem_job:300":            SeverityWarning,
		"pve1/vzdump_falha:100":  SeverityCritical,
		"pve1/backup_antigo:100": SeverityCritical, // newest is 8 days old
		"pve1/backup_antigo:101": SeverityWarning,  // 3 days
		"pve1/sem_backup:200":    SeverityWarning,
	}
	if got := checks(fs); keys(got) != keys(want) {
		t.Errorf("got  %s\nwant %s", keys(got), keys(want))
	}
	n := 0
	for _, c := range pve.calls {
		if strings.HasSuffix(c, "/content") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("shared backup storage must be listed once, got %d", n)
	}
}

func TestTarefasFalhas(t *testing.T) {
	now := testNow.Unix()
	var tasks []string
	for i := 0; i < 5; i++ {
		tasks = append(tasks, fmt.Sprintf(`{"node":"pve1","type":"qmstart","id":"%d","status":"start failed","starttime":%d}`, 100+i, now-int64(i*60)))
	}
	tasks = append(tasks,
		fmt.Sprintf(`{"node":"pve2","type":"vzmigrate","id":"200","status":"migration aborted","starttime":%d}`, now-100),
		fmt.Sprintf(`{"node":"pve2","type":"vzdump","id":"200","status":"job errors","starttime":%d}`, now-100),
		fmt.Sprintf(`{"node":"pve2","type":"aptupdate","status":"WARNINGS: 2","starttime":%d}`, now-100),
		fmt.Sprintf(`{"node":"pve2","type":"qmstart","id":"201","status":"error","starttime":%d}`, now-48*3600),
		fmt.Sprintf(`{"node":"pve2","type":"qmstop","id":"202","status":"OK","starttime":%d}`, now-100),
	)
	// Every node's archive answers the same list here; each task names its node.
	all := "[" + strings.Join(tasks, ",") + "]"
	pve := &fakePVE{routes: map[string]string{
		"/nodes":            `[{"node":"pve1","status":"online"},{"node":"pve2","status":"offline"}]`,
		"/nodes/pve1/tasks": all,
	}}
	r := tarefasFalhas{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Severity{
		"pve1/tarefa_falha:qmstart":   SeverityCritical, // 5 >= crit_count
		"pve2/tarefa_falha:vzmigrate": SeverityWarning,
	}
	if got := checks(fs); keys(got) != keys(want) {
		t.Errorf("got  %s\nwant %s", keys(got), keys(want))
	}
}

func TestHigieneGuests(t *testing.T) {
	day := int64(86400)
	now := testNow.Unix()
	pve := &fakePVE{routes: map[string]string{
		"/cluster/resources": `[
			{"type":"qemu","vmid":100,"name":"web","node":"pve1","status":"running","lock":"migrate"},
			{"type":"qemu","vmid":101,"name":"db","node":"pve1","status":"stopped"},
			{"type":"lxc","vmid":200,"name":"dns","node":"pve1","status":"running","lock":"backup"},
			{"type":"node","node":"pve1","status":"online"}]`,
		"/nodes/pve1/qemu/100/config":   `{"agent":"1","onboot":1}`,
		"/nodes/pve1/qemu/101/config":   `{"onboot":1}`,
		"/nodes/pve1/lxc/200/config":    `{"onboot":0}`,
		"/nodes/pve1/qemu/100/snapshot": fmt.Sprintf(`[{"name":"antes-upgrade","snaptime":%d},{"name":"recente","snaptime":%d},{"name":"current"}]`, now-40*day, now-day),
		"/nodes/pve1/qemu/101/snapshot": `[{"name":"current"}]`,
		"/nodes/pve1/lxc/200/snapshot":  `[{"name":"current"}]`,
	}}
	r := higieneGuests{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Severity{
		"pve1/lock:100":            SeverityWarning,
		"pve1/lock:200":            SeverityInfo,
		"pve1/snapshot_antigo:100": SeverityWarning,
		"pve1/agente:101":          SeverityInfo,
		"pve1/onboot_parado:101":   SeverityWarning,
	}
	if got := checks(fs); keys(got) != keys(want) {
		t.Errorf("got  %s\nwant %s", keys(got), keys(want))
	}
}

func TestAtualizacoesAssinatura(t *testing.T) {
	var pkgs []string
	for i := 0; i < 25; i++ {
		pkgs = append(pkgs, fmt.Sprintf(`{"Package":"pkg%d"}`, i))
	}
	pve := &fakePVE{routes: map[string]string{
		"/nodes":                   `[{"node":"pve1","status":"online"},{"node":"pve2","status":"online"}]`,
		"/nodes/pve1/apt/update":   "[" + strings.Join(pkgs, ",") + "]",
		"/nodes/pve2/apt/update":   `[{"Package":"a"}]`,
		"/nodes/pve1/subscription": `{"status":"notfound","message":"There is no subscription key"}`,
		"/nodes/pve2/subscription": `{"status":"active","nextduedate":"2026-10-20","key":"pve2c-secret"}`,
	}}
	r := atualizacoesAssinatura{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Severity{
		"pve1/atualizacoes:apt":                 SeverityWarning,
		"pve2/atualizacoes:apt":                 SeverityInfo,
		"pve1/sem_assinatura:assinatura":        SeverityInfo,
		"pve2/assinatura_vencimento:assinatura": SeverityWarning,
	}
	if got := checks(fs); keys(got) != keys(want) {
		t.Errorf("got  %s\nwant %s", keys(got), keys(want))
	}
	for _, f := range fs {
		if strings.Contains(f.Message, "secret") {
			t.Error("subscription key leaked into a message")
		}
	}
}

func TestHAReplicacaoAndCeph(t *testing.T) {
	pve := &fakePVE{routes: map[string]string{
		"/cluster/ha/status/current": `[
			{"id":"quorum","type":"quorum","status":"OK","quorate":1},
			{"id":"lrm:pve2","type":"lrm","node":"pve2","status":"old timestamp - dead?"},
			{"id":"service:vm:100","type":"service","sid":"vm:100","node":"pve1","state":"error"},
			{"id":"service:vm:101","type":"service","sid":"vm:101","node":"pve1","state":"started"}]`,
		"/nodes":                  `[{"node":"pve1","status":"online"}]`,
		"/nodes/pve1/replication": `[{"id":"100-0","guest":100,"target":"pve2","fail_count":4,"error":"no route to host"},{"id":"101-0","guest":101,"target":"pve2","fail_count":0}]`,
	}}
	r := haReplicacao{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Severity{
		"pve2/ha_lrm:lrm:pve2":             SeverityWarning,
		"pve1/ha_servico:vm:100":           SeverityCritical,
		"pve1/replicacao:replicacao:100-0": SeverityCritical,
	}
	if got := checks(fs); keys(got) != keys(want) {
		t.Errorf("got  %s\nwant %s", keys(got), keys(want))
	}

	// Ceph absent: the endpoint errors and the robot stays silent.
	c := ceph{}
	pve2 := &fakePVE{routes: map[string]string{"/nodes": `[{"node":"pve1","status":"online"}]`},
		errs: map[string]error{"/cluster/ceph/status": errors.New("500 Internal Server Error")}}
	if fs, err := c.Run(context.Background(), env(c, pve2, nil)); err != nil || len(fs) != 0 {
		t.Errorf("no ceph must be silent: %v %v", fs, err)
	}
	pve3 := &fakePVE{routes: map[string]string{"/cluster/ceph/status": `{"health":{"status":"HEALTH_WARN","checks":{
		"OSD_DOWN":{"severity":"HEALTH_WARN","summary":{"message":"1 osds down"}},
		"PG_DAMAGED":{"severity":"HEALTH_ERR","summary":{"message":"Possible data damage"}},
		"MUTED":{"severity":"HEALTH_WARN","muted":true,"summary":{"message":"x"}}}}}`}}
	fs, err = c.Run(context.Background(), env(c, pve3, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got := checks(fs); got["ceph:ceph:OSD_DOWN"] != SeverityWarning || got["ceph:ceph:PG_DAMAGED"] != SeverityCritical || len(got) != 2 {
		t.Errorf("ceph got %s", keys(got))
	}
}

func TestRelogioDrift(t *testing.T) {
	r := relogio{}
	e := env(r, nil, nil)
	if _, ok := evalDrift(e, "pve1", float64(testNow.Unix())+2, testNow); ok {
		t.Error("2s drift is fine")
	}
	f, ok := evalDrift(e, "pve1", float64(testNow.Unix())-45, testNow)
	if !ok || f.Severity != SeverityCritical || !strings.Contains(f.Message, "atrasado") {
		t.Errorf("45s behind must be critical: %+v", f)
	}
}

// ----------------------------------------------------------------- runner

func TestRunnerCommunicationFailureDoesNotAbort(t *testing.T) {
	good := &fakePVE{routes: map[string]string{"/nodes": `[{"node":"pve1","status":"offline"}]`}}
	bad := &fakePVE{errs: map[string]error{"/nodes": errors.New("dial tcp: connection refused")}}
	targets := []Target{
		{Ref: ConnectionRef{ID: "c1", Name: "a"}, PVE: good},
		{Ref: ConnectionRef{ID: "c2", Name: "b"}, PVE: bad},
		{Ref: ConnectionRef{ID: "c3", Name: "c"}, Err: errors.New("token inválido")},
	}
	r := saudeNos{}
	res := runRobot(context.Background(), r, targets, DefaultThresholds(r.ThresholdSchema()), testNow)
	if len(res.Connections) != 3 || res.Connections[0].Status != "ok" || res.Connections[1].Status != "error" || res.Connections[2].Status != "error" {
		t.Fatalf("connections = %+v", res.Connections)
	}
	if !res.FailedConns["c2"] || !res.FailedConns["c3"] || res.FailedConns["c1"] {
		t.Errorf("failed = %v", res.FailedConns)
	}
	comm := 0
	for _, f := range res.Findings {
		if f.Fingerprint == "" {
			t.Error("findings must be fingerprinted")
		}
		if f.Check == CheckCommunication {
			comm++
			if f.Severity != SeverityCritical || !strings.Contains(f.Message, "Falha de comunicação") {
				t.Errorf("bad comm finding %+v", f)
			}
		}
	}
	if comm != 2 {
		t.Errorf("want 2 communication findings, got %d", comm)
	}
	if res.Findings[0].Severity != SeverityCritical {
		t.Error("findings must be sorted by severity")
	}
	if s := summarize(res.Findings); statusFor(s) != StatusAlert || s.Critical != 3 {
		t.Errorf("summary = %+v", s)
	}
}

func TestSlackMessage(t *testing.T) {
	var fs []Finding
	for i := 0; i < 12; i++ {
		fs = append(fs, Finding{ConnectionName: "prod", Node: "pve1", Check: "x", Severity: SeverityWarning, Message: fmt.Sprintf("alerta <%d>", i)})
	}
	fs = append(fs, Finding{ConnectionName: "prod", Severity: SeverityCritical, Message: "grave"})
	msg := BuildSlackMessage("Saúde dos nós", fs, []AlertState{{ConnectionName: "prod", Node: "pve2", Message: "CPU normalizou"}}, summarize(fs))
	if !strings.Contains(msg, "1 crítico(s), 12 aviso(s)") || !strings.Contains(msg, "e mais 3 alerta(s)") || !strings.Contains(msg, "Resolvidos (1)") {
		t.Errorf("message:\n%s", msg)
	}
	if strings.Contains(msg, "<0>") || !strings.Contains(msg, "&lt;0&gt;") {
		t.Error("PVE text must be escaped for Slack")
	}
	if !strings.HasPrefix(strings.Split(msg, "\n")[1], "• [CRÍTICO]") {
		t.Error("critical findings come first")
	}
}

func TestLegacyReportDecoding(t *testing.T) {
	e := &Execution{RobotID: "saude-nos", rawResult: json.RawMessage(`{"robot_id":"health-check","alerts":[{"node":"pve1","metric":"cpu_usage","value":"91%","threshold":"80%","severity":"warning","message":"CPU usage above 80%"},{"node":"pve1","metric":"status","severity":"error","message":"down"}]}`)}
	r := decodeReport(e)
	if r == nil || !r.Legacy || len(r.Findings) != 2 || r.Summary.Critical != 1 || r.Summary.Warning != 1 {
		t.Fatalf("legacy report = %+v", r)
	}
	e2 := &Execution{rawResult: json.RawMessage(`{"robot_id":"saude-nos","findings":[],"summary":{"total":0}}`)}
	if r := decodeReport(e2); r == nil || r.Legacy {
		t.Errorf("new report decoded as legacy: %+v", r)
	}
}

// ------------------------------------------------- unknown scopes and timing

func TestDedupKeepsUnknownAlertsOpen(t *testing.T) {
	now := testNow
	n := now.Add(-time.Hour)
	prev := map[string]AlertState{
		"smart": {Fingerprint: "smart", ConnectionID: "c1", Node: "pve1", Resource: "/dev/sda", Check: "smart", Severity: SeverityCritical, LastNotifiedAt: &n},
		"cpu":   {Fingerprint: "cpu", ConnectionID: "c1", Node: "pve1", Check: "cpu", Severity: SeverityWarning, LastNotifiedAt: &n},
		"other": {Fingerprint: "other", ConnectionID: "c1", Node: "pve2", Resource: "/dev/sdb", Check: "smart", Severity: SeverityCritical, LastNotifiedAt: &n},
	}
	// The disks of pve1 could not be read: its SMART alert is neither
	// confirmed nor resolved; everything else resolves normally.
	unknown := []Scope{{ConnectionID: "c1", Node: "pve1", Checks: []string{"smart", "desgaste"}}}
	d := Dedup(prev, nil, nil, unknown, SeverityWarning, now)
	got := []string{}
	for _, a := range d.Resolved {
		got = append(got, a.Fingerprint)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != "cpu,other" {
		t.Errorf("resolved %v, want cpu and other only", got)
	}
}

func TestDedupNotifyAfterAndNoRenotify(t *testing.T) {
	now := testNow
	lock := fnd("lock", SeverityWarning)
	lock.NotifyAfter = time.Hour
	// First sighting: reported, not announced.
	d := Dedup(nil, []Finding{lock}, nil, nil, SeverityWarning, now)
	if len(d.Notify) != 0 || len(d.Upserts) != 1 || d.Upserts[0].LastNotifiedAt != nil {
		t.Fatalf("a fresh lock must stay quiet: %+v", d)
	}
	// Still there two hours later: announced.
	prev := map[string]AlertState{"lock": {Fingerprint: "lock", Severity: SeverityWarning, FirstSeenAt: now.Add(-2 * time.Hour)}}
	if d := Dedup(prev, []Finding{lock}, nil, nil, SeverityWarning, now); len(d.Notify) != 1 {
		t.Error("a lock that persists must be announced")
	}
	// Gone before being announced: resolved without a message.
	if d := Dedup(map[string]AlertState{"lock": {Fingerprint: "lock", Severity: SeverityWarning, FirstSeenAt: now}}, nil, nil, nil, SeverityWarning, now); len(d.Resolved) != 1 || len(d.ResolvedNotify) != 0 {
		t.Errorf("unannounced alert must resolve silently: %+v", d)
	}

	// A past event is not repeated on the timer, but an escalation is.
	old := now.Add(-RenotifyAfter - time.Minute)
	prev = map[string]AlertState{"task": {Fingerprint: "task", Severity: SeverityWarning, FirstSeenAt: old, LastNotifiedAt: &old}}
	task := fnd("task", SeverityWarning)
	task.NoRenotify = true
	if d := Dedup(prev, []Finding{task}, nil, nil, SeverityWarning, now); len(d.Notify) != 0 {
		t.Error("NoRenotify finding must not be repeated")
	}
	task.Severity = SeverityCritical
	if d := Dedup(prev, []Finding{task}, nil, nil, SeverityWarning, now); len(d.Notify) != 1 {
		t.Error("escalation must still notify")
	}
}

func TestSaudeNosUsesRecentAverage(t *testing.T) {
	now := testNow.Unix()
	pve := &fakePVE{routes: map[string]string{
		"/nodes": `[{"node":"pve1","status":"online","maxcpu":8}]`,
		// The instant sample is a spike; the last ten minutes are calm.
		"/nodes/pve1/status": `{"cpu":0.99,"wait":0.40,"loadavg":["0.1","0.2","0.3"],"cpuinfo":{"cpus":8},"memory":{"total":100,"used":10}}`,
		"/nodes/pve1/rrddata": fmt.Sprintf(`[
			{"time":%d,"cpu":0.99,"iowait":0.5},
			{"time":%d,"cpu":0.20,"iowait":0.01},
			{"time":%d,"cpu":0.30,"iowait":0.02},
			{"time":%d,"cpu":null,"iowait":null}]`, now-3000, now-300, now-120, now-60),
	}}
	r := saudeNos{}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 0 {
		t.Errorf("a spike over a calm average must not alert: %s", keys(checks(fs)))
	}
	// A sustained load does alert.
	pve.routes["/nodes/pve1/rrddata"] = fmt.Sprintf(`[{"time":%d,"cpu":0.96,"iowait":0.01},{"time":%d,"cpu":0.98,"iowait":0.01}]`, now-300, now-60)
	fs, _ = r.Run(context.Background(), env(r, pve, nil))
	if got := checks(fs); got["pve1/cpu"] != SeverityCritical || len(got) != 1 {
		t.Errorf("sustained cpu: got %s", keys(got))
	}
}

func TestReadFailuresAreReportedAndKeepAlertsOpen(t *testing.T) {
	boom := errors.New("context deadline exceeded")
	covers := func(e *Env, node, check string) bool {
		return coveredBy(e.Unknown, AlertState{ConnectionID: e.Conn.ID, Node: node, Check: check})
	}

	// Disks: a failed read is a warning and SMART alerts of that node stay open.
	d := discos{}
	e := env(d, &fakePVE{routes: map[string]string{"/nodes": `[{"node":"pve1","status":"online"}]`},
		errs: map[string]error{"/nodes/pve1/disks/list": boom}}, nil)
	fs, err := d.Run(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	if got := checks(fs); got["pve1/consulta:os discos"] != SeverityWarning || len(got) != 1 {
		t.Errorf("discos: got %s", keys(got))
	}
	if !covers(e, "pve1", "smart") || covers(e, "pve2", "smart") || covers(e, "pve1", "zfs") {
		t.Errorf("discos: wrong unknown scopes %+v", e.Unknown)
	}

	// Ceph: a timeout is not "no Ceph".
	c := ceph{}
	e = env(c, &fakePVE{errs: map[string]error{"/cluster/ceph/status": boom}}, nil)
	fs, _ = c.Run(context.Background(), e)
	if got := checks(fs); got["consulta:o status do Ceph"] != SeverityWarning || !covers(e, "", "ceph") {
		t.Errorf("ceph: got %s, unknown %+v", keys(got), e.Unknown)
	}

	// Clock: a failed read leaves the drift alert alone, without a finding.
	rl := relogio{}
	e = env(rl, &fakePVE{routes: map[string]string{"/nodes": `[{"node":"pve1","status":"online"}]`},
		errs: map[string]error{"/nodes/pve1/time": boom}}, nil)
	if fs, _ := rl.Run(context.Background(), e); len(fs) != 0 || !covers(e, "pve1", "drift") {
		t.Errorf("relogio: findings %v unknown %+v", fs, e.Unknown)
	}

	// A missing privilege is informational, not a warning.
	a := atualizacoesAssinatura{}
	e = env(a, &fakePVE{routes: map[string]string{"/nodes": `[{"node":"pve1","status":"online"}]`, "/nodes/pve1/subscription": `{"status":"active"}`},
		errs: map[string]error{"/nodes/pve1/apt/update": fmt.Errorf("x: %w", proxmoxErrNotAuthorized)}}, nil)
	fs, _ = a.Run(context.Background(), e)
	if got := checks(fs); got["pve1/permissao:as atualizações"] != SeverityInfo || len(got) != 1 {
		t.Errorf("permission: got %s", keys(got))
	}
}

func TestHALRMIgnoredWithoutServices(t *testing.T) {
	r := haReplicacao{}
	pve := &fakePVE{routes: map[string]string{
		"/cluster/ha/status/current": `[{"id":"quorum","type":"quorum","status":"OK"},{"id":"lrm:pve1","type":"lrm","node":"pve1","status":"old timestamp - dead?"}]`,
		"/nodes":                     `[{"node":"pve1","status":"online"}]`,
	}}
	fs, err := r.Run(context.Background(), env(r, pve, nil))
	if err != nil || len(fs) != 0 {
		t.Errorf("idle LRM without HA resources must be silent: %s %v", keys(checks(fs)), err)
	}
}

func TestBackupsAgeNeedsEveryStorage(t *testing.T) {
	day := int64(86400)
	now := testNow.Unix()
	pve := &fakePVE{
		routes: map[string]string{
			"/nodes": `[{"node":"pve1","status":"online"}]`,
			"/cluster/resources": `[
				{"type":"qemu","vmid":100,"name":"web","node":"pve1","status":"running"},
				{"type":"storage","storage":"old","node":"pve1","content":"backup","status":"available"},
				{"type":"storage","storage":"pbs","node":"pve1","content":"backup","status":"available"}]`,
			// Only an old copy is visible; the recent ones live on the storage that failed.
			"/nodes/pve1/storage/old/content": fmt.Sprintf(`[{"volid":"old:backup/a","vmid":100,"ctime":%d}]`, now-40*day),
		},
		errs: map[string]error{"/nodes/pve1/storage/pbs/content": errors.New("timeout")},
	}
	r := backups{}
	e := env(r, pve, map[string]any{"check_not_backed_up": false})
	fs, err := r.Run(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	got := checks(fs)
	if _, bad := got["pve1/backup_antigo:100"]; bad {
		t.Errorf("age must not be graded from a partial scan: %s", keys(got))
	}
	if got["idade_nao_avaliada:storages"] != SeverityInfo {
		t.Errorf("partial scan must be reported: %s", keys(got))
	}
	if !coveredBy(e.Unknown, AlertState{ConnectionID: "c1", Node: "pve1", Resource: "100", Check: "backup_antigo"}) {
		t.Errorf("backup age alerts must stay open: %+v", e.Unknown)
	}
}

func TestHigieneGuestsReportsPartialInspection(t *testing.T) {
	pve := &fakePVE{routes: map[string]string{
		"/cluster/resources": `[
			{"type":"qemu","vmid":100,"name":"a","node":"pve1","status":"running","lock":"migrate"},
			{"type":"qemu","vmid":101,"name":"b","node":"pve1","status":"running"}]`,
		"/nodes/pve1/qemu/100/config": `{"agent":"1"}`,
	}}
	r := higieneGuests{}
	e := env(r, pve, map[string]any{"max_guests": 1.0})
	fs, err := r.Run(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	got := checks(fs)
	if got["inspecao_parcial:guests"] != SeverityInfo || got["pve1/lock:100"] != SeverityWarning {
		t.Errorf("got %s", keys(got))
	}
	for _, f := range fs {
		if f.Check == "lock" && f.NotifyAfter != guestLockGrace {
			t.Error("lock must wait before notifying")
		}
	}
	if !coveredBy(e.Unknown, AlertState{ConnectionID: "c1", Node: "pve1", Resource: "101", Check: "snapshot_antigo"}) {
		t.Errorf("skipped guest alerts must stay open: %+v", e.Unknown)
	}
}
