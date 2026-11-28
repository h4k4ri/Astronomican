// Package pveactions is the single, audited code path for every Proxmox VE
// API call that changes state. Actions are declared in a registry (method,
// path template, permission, typed parameters); the engine validates input,
// enforces RBAC and confirmation for destructive actions, executes through
// proxmox.WriteClient and writes an audit record.
package pveactions

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
)

type ParamType string

const (
	TString ParamType = "string"
	TInt    ParamType = "int"
	TBool   ParamType = "bool"
	TEnum   ParamType = "enum"
	TList   ParamType = "list" // list of strings
)

type Param struct {
	Name     string    `json:"name"`
	Type     ParamType `json:"type"`
	Required bool      `json:"required,omitempty"`
	Enum     []string  `json:"enum,omitempty"`
	Secret   bool      `json:"secret,omitempty"`
	Help     string    `json:"help,omitempty"`
	pattern  *regexp.Regexp
}

type Action struct {
	Key         string   `json:"key"`
	Group       string   `json:"group"`
	Label       string   `json:"label"`
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Permission  string   `json:"permission"`
	Destructive bool     `json:"destructive,omitempty"`
	Params      []Param  `json:"params,omitempty"`
	OpenParams  bool     `json:"open_params,omitempty"`
	PathParams  []string `json:"path_params"`
	// Fixed parameters always sent and not overridable by the caller.
	Fixed map[string]any `json:"fixed,omitempty"`
	deny  map[string]bool
}

// Path parameter validators. Values are URL-escaped when substituted.
var pathParamPatterns = map[string]*regexp.Regexp{
	"node":     regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,62}$`),
	"vmid":     regexp.MustCompile(`^[1-9][0-9]{0,8}$`),
	"snapname": regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,39}$`),
	"storage":  regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._-]{0,99}$`),
	"volume":   regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@+-]{0,250}$`),
	"iface":    regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._-]{0,20}$`),
	"pos":      regexp.MustCompile(`^[0-9]{1,5}$`),
	"group":    regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,62}$`),
	"name":     regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$`),
	"cidr":     regexp.MustCompile(`^[a-zA-Z0-9:._/-]{1,64}$`),
	"sid":      regexp.MustCompile(`^((vm|ct):)?[1-9][0-9]{0,8}$`),
	"zone":     regexp.MustCompile(`^[a-z][a-z0-9]{0,7}$`),
	"vnet":     regexp.MustCompile(`^[a-z][a-z0-9]{0,7}$`),
	"subnet":   regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`),
	"id":       regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,63}$`),
	"osdid":    regexp.MustCompile(`^[0-9]{1,6}$`),
	"monid":    regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$`),
	"flag":     regexp.MustCompile(`^(nobackfill|nodeep-scrub|nodown|noin|noout|norebalance|norecover|noscrub|notieragent|noup|pause)$`),
	"service":  regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._@-]{0,62}$`),
}

var pathParamRe = regexp.MustCompile(`\{([a-z]+)\}`)

// --- parameter constructors ---

func str(name string) Param    { return Param{Name: name, Type: TString} }
func strReq(name string) Param { return Param{Name: name, Type: TString, Required: true} }
func intP(name string) Param   { return Param{Name: name, Type: TInt} }
func intReq(name string) Param { return Param{Name: name, Type: TInt, Required: true} }
func boolP(name string) Param  { return Param{Name: name, Type: TBool} }
func enum(name string, v ...string) Param {
	return Param{Name: name, Type: TEnum, Enum: v}
}
func secret(name string, required bool) Param {
	return Param{Name: name, Type: TString, Required: required, Secret: true}
}
func pattern(p Param, re string) Param { p.pattern = regexp.MustCompile(re); return p }

const sizeRe = `^\+?[0-9]+(\.[0-9]+)?[KMGT]?$`

// --- registry ---

var registry = map[string]*Action{}

type opt func(*Action)

func destructive() opt { return func(a *Action) { a.Destructive = true } }
func open(deny ...string) opt {
	return func(a *Action) {
		a.OpenParams = true
		a.deny = map[string]bool{}
		for _, d := range deny {
			a.deny[d] = true
		}
	}
}
func params(p ...Param) opt      { return func(a *Action) { a.Params = append(a.Params, p...) } }
func fixed(m map[string]any) opt { return func(a *Action) { a.Fixed = m } }

func reg(key, group, label, method, path, perm string, opts ...opt) {
	if _, dup := registry[key]; dup {
		panic("duplicate action " + key)
	}
	a := &Action{Key: key, Group: group, Label: label, Method: method, Path: path, Permission: perm}
	for _, m := range pathParamRe.FindAllStringSubmatch(path, -1) {
		if _, ok := pathParamPatterns[m[1]]; !ok {
			panic("no validator for path param " + m[1] + " in " + key)
		}
		a.PathParams = append(a.PathParams, m[1])
	}
	for _, o := range opts {
		o(a)
	}
	registry[key] = a
}

// Get returns an action by key.
func Get(key string) (*Action, bool) {
	a, ok := registry[key]
	return a, ok
}

// All returns every action sorted by key.
func All() []*Action {
	out := make([]*Action, 0, len(registry))
	for _, a := range registry {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

const (
	post = http.MethodPost
	put  = http.MethodPut
	del  = http.MethodDelete
	get  = http.MethodGet
)

// Guest (QEMU / LXC) actions share most of their shape.
func registerGuest(kind, prefix, perm string) {
	base := "/nodes/{node}/" + kind + "/{vmid}"
	g := map[string]string{"qemu": "Máquinas virtuais", "lxc": "Containers"}[kind]
	denyConfig := []string{"args", "hookscript", "lxc"}

	reg(prefix+".create", g, "Criar", post, "/nodes/{node}/"+kind, perm+".write", open(denyConfig...), params(intReq("vmid")))
	reg(prefix+".delete", g, "Excluir", del, base, perm+".delete", destructive(),
		params(boolP("purge"), boolP("destroy-unreferenced-disks")))
	reg(prefix+".config.update", g, "Editar configuração", put, base+"/config", perm+".write", open(denyConfig...))
	reg(prefix+".start", g, "Ligar", post, base+"/status/start", perm+".execute")
	reg(prefix+".stop", g, "Desligar à força", post, base+"/status/stop", perm+".execute", destructive(), params(intP("timeout")))
	reg(prefix+".shutdown", g, "Desligar", post, base+"/status/shutdown", perm+".execute", params(intP("timeout"), boolP("forceStop")))
	reg(prefix+".reboot", g, "Reiniciar", post, base+"/status/reboot", perm+".execute", params(intP("timeout")))
	reg(prefix+".suspend", g, "Suspender", post, base+"/status/suspend", perm+".execute")
	reg(prefix+".resume", g, "Retomar", post, base+"/status/resume", perm+".execute")
	reg(prefix+".template", g, "Converter em template", post, base+"/template", perm+".write", destructive())
	reg(prefix+".snapshot.create", g, "Criar snapshot", post, base+"/snapshot", perm+".write",
		params(pattern(strReq("snapname"), `^[a-zA-Z][a-zA-Z0-9_-]{0,39}$`), str("description")))
	reg(prefix+".snapshot.update", g, "Editar snapshot", put, base+"/snapshot/{snapname}/config", perm+".write", params(str("description")))
	reg(prefix+".snapshot.rollback", g, "Restaurar snapshot", post, base+"/snapshot/{snapname}/rollback", perm+".execute", destructive(), params(boolP("start")))
	reg(prefix+".snapshot.delete", g, "Excluir snapshot", del, base+"/snapshot/{snapname}", perm+".delete", destructive(), params(boolP("force")))

	if kind == "qemu" {
		reg(prefix+".reset", g, "Reset", post, base+"/status/reset", perm+".execute", destructive())
		reg(prefix+".clone", g, "Clonar", post, base+"/clone", perm+".write",
			params(intReq("newid"), str("name"), str("description"), str("target"), boolP("full"), str("storage"),
				enum("format", "raw", "qcow2", "vmdk"), str("pool"), str("snapname")))
		reg(prefix+".migrate", g, "Migrar", post, base+"/migrate", perm+".execute",
			params(strReq("target"), boolP("online"), boolP("with-local-disks"), str("targetstorage")))
		reg(prefix+".resize", g, "Redimensionar disco", put, base+"/resize", perm+".write",
			params(pattern(strReq("disk"), `^(ide|sata|scsi|virtio|efidisk|tpmstate)[0-9]+$`), pattern(strReq("size"), sizeRe)))
		reg(prefix+".move_disk", g, "Mover disco", post, base+"/move_disk", perm+".write",
			params(strReq("disk"), str("storage"), enum("format", "raw", "qcow2", "vmdk"), boolP("delete"), intP("target-vmid"), str("target-disk")))
		reg(prefix+".unlink", g, "Desvincular discos", put, base+"/unlink", perm+".delete", destructive(), params(strReq("idlist"), boolP("force")))
		reg(prefix+".snapshot.create.vmstate", g, "Criar snapshot com RAM", post, base+"/snapshot", perm+".write",
			params(pattern(strReq("snapname"), `^[a-zA-Z][a-zA-Z0-9_-]{0,39}$`), str("description")), fixed(map[string]any{"vmstate": 1}))
		reg(prefix+".sendkey", g, "Enviar tecla", put, base+"/sendkey", perm+".execute", params(pattern(strReq("key"), `^[a-z0-9-]{1,40}$`)))
		reg(prefix+".cloudinit.regenerate", g, "Regenerar cloud-init", put, base+"/cloudinit", perm+".write")
		reg(prefix+".agent.ping", g, "Agente: ping", post, base+"/agent/ping", perm+".execute")
		reg(prefix+".agent.fsfreeze-freeze", g, "Agente: congelar FS", post, base+"/agent/fsfreeze-freeze", perm+".execute")
		reg(prefix+".agent.fsfreeze-thaw", g, "Agente: descongelar FS", post, base+"/agent/fsfreeze-thaw", perm+".execute")
		reg(prefix+".agent.exec", g, "Agente: executar comando", post, base+"/agent/exec", "vms.agent.exec", destructive(),
			params(Param{Name: "command", Type: TList, Required: true}, str("input-data")))
		reg(prefix+".agent.exec-status", g, "Agente: resultado do comando", get, base+"/agent/exec-status", "vms.agent.exec", params(intReq("pid")))
		reg(prefix+".agent.set-user-password", g, "Agente: trocar senha", post, base+"/agent/set-user-password", "vms.agent.exec", destructive(),
			params(strReq("username"), secret("password", true), boolP("crypted")))
	} else {
		reg(prefix+".clone", g, "Clonar", post, base+"/clone", perm+".write",
			params(intReq("newid"), str("hostname"), str("description"), str("target"), boolP("full"), str("storage"), str("pool"), str("snapname")))
		reg(prefix+".migrate", g, "Migrar", post, base+"/migrate", perm+".execute",
			params(strReq("target"), boolP("online"), boolP("restart"), intP("timeout"), str("target-storage")))
		reg(prefix+".resize", g, "Redimensionar volume", put, base+"/resize", perm+".write",
			params(pattern(strReq("disk"), `^(rootfs|mp[0-9]+)$`), pattern(strReq("size"), sizeRe)))
		reg(prefix+".move_volume", g, "Mover volume", post, base+"/move_volume", perm+".write",
			params(strReq("volume"), str("storage"), boolP("delete"), intP("target-vmid"), str("target-volume")))
	}
}

// Firewall rule/option/alias/ipset actions for one scope.
func registerFirewall(scope, base string) {
	g := "Firewall"
	p := "firewall." + scope
	reg(p+".rule.create", g, "Criar regra ("+scope+")", post, base+"/rules", "firewall.write", open())
	reg(p+".rule.update", g, "Editar regra ("+scope+")", put, base+"/rules/{pos}", "firewall.write", open())
	reg(p+".rule.delete", g, "Excluir regra ("+scope+")", del, base+"/rules/{pos}", "firewall.delete", destructive())
	reg(p+".options.update", g, "Opções do firewall ("+scope+")", put, base+"/options", "firewall.write", open())
	if scope == "node" {
		return
	}
	reg(p+".alias.create", g, "Criar alias ("+scope+")", post, base+"/aliases", "firewall.write", params(strReq("name"), strReq("cidr"), str("comment")))
	reg(p+".alias.update", g, "Editar alias ("+scope+")", put, base+"/aliases/{name}", "firewall.write", params(strReq("cidr"), str("comment"), str("rename")))
	reg(p+".alias.delete", g, "Excluir alias ("+scope+")", del, base+"/aliases/{name}", "firewall.delete", destructive())
	reg(p+".ipset.create", g, "Criar IPSet ("+scope+")", post, base+"/ipset", "firewall.write", params(strReq("name"), str("comment")))
	reg(p+".ipset.delete", g, "Excluir IPSet ("+scope+")", del, base+"/ipset/{name}", "firewall.delete", destructive(), params(boolP("force")))
	reg(p+".ipset.entry.add", g, "Adicionar ao IPSet ("+scope+")", post, base+"/ipset/{name}", "firewall.write", params(strReq("cidr"), str("comment"), boolP("nomatch")))
	reg(p+".ipset.entry.delete", g, "Remover do IPSet ("+scope+")", del, base+"/ipset/{name}/{cidr}", "firewall.delete", destructive())
}

func init() {
	// Fase 1 / 2 — guests
	registerGuest("qemu", "qemu", "vms")
	registerGuest("lxc", "lxc", "containers")

	// Fase 3 — storage
	gs := "Storage"
	reg("storage.create", gs, "Criar storage", post, "/storage", "storage.write", open(), params(strReq("storage"), strReq("type")))
	reg("storage.update", gs, "Editar storage", put, "/storage/{storage}", "storage.write", open())
	reg("storage.delete", gs, "Remover storage", del, "/storage/{storage}", "storage.delete", destructive())
	reg("storage.content.allocate", gs, "Alocar volume", post, "/nodes/{node}/storage/{storage}/content", "storage.write",
		params(strReq("filename"), pattern(strReq("size"), sizeRe), intReq("vmid"), enum("format", "raw", "qcow2", "subvol", "vmdk")))
	reg("storage.content.update", gs, "Editar volume", put, "/nodes/{node}/storage/{storage}/content/{volume}", "storage.write",
		params(str("notes"), boolP("protected")))
	reg("storage.content.delete", gs, "Excluir volume", del, "/nodes/{node}/storage/{storage}/content/{volume}", "storage.delete", destructive(), params(intP("delay")))
	reg("storage.download_url", gs, "Baixar por URL", post, "/nodes/{node}/storage/{storage}/download-url", "storage.write",
		params(pattern(strReq("url"), `^https?://`), strReq("filename"), Param{Name: "content", Type: TEnum, Required: true, Enum: []string{"iso", "vztmpl", "import"}},
			str("checksum"), enum("checksum-algorithm", "md5", "sha1", "sha224", "sha256", "sha384", "sha512"), boolP("verify-certificates"),
			enum("compression", "gz", "lzo", "zst", "bz2")))

	// Fase 3 — backup
	gb := "Backup"
	reg("backup.run", gb, "Executar backup agora", post, "/nodes/{node}/vzdump", "backup.execute",
		params(pattern(str("vmid"), `^[0-9]+(,[0-9]+)*$`), boolP("all"), str("storage"), enum("mode", "snapshot", "suspend", "stop"),
			enum("compress", "0", "1", "gzip", "lzo", "zstd"), boolP("remove"), str("notes-template"), boolP("protected"), str("exclude")))
	reg("backup.job.create", gb, "Criar job de backup", post, "/cluster/backup", "backup.write", open())
	reg("backup.job.update", gb, "Editar job de backup", put, "/cluster/backup/{id}", "backup.write", open())
	reg("backup.job.delete", gb, "Excluir job de backup", del, "/cluster/backup/{id}", "backup.delete", destructive())
	reg("backup.restore.qemu", gb, "Restaurar VM", post, "/nodes/{node}/qemu", "backup.execute", destructive(),
		params(intReq("vmid"), strReq("archive"), str("storage"), boolP("force"), boolP("unique"), str("pool")))
	reg("backup.restore.lxc", gb, "Restaurar container", post, "/nodes/{node}/lxc", "backup.execute", destructive(),
		params(intReq("vmid"), strReq("ostemplate"), str("storage"), boolP("force"), boolP("unique"), str("pool")),
		fixed(map[string]any{"restore": 1}))

	// Fase 4 — firewall
	registerFirewall("cluster", "/cluster/firewall")
	registerFirewall("node", "/nodes/{node}/firewall")
	registerFirewall("qemu", "/nodes/{node}/qemu/{vmid}/firewall")
	registerFirewall("lxc", "/nodes/{node}/lxc/{vmid}/firewall")
	gf := "Firewall"
	reg("firewall.cluster.group.create", gf, "Criar grupo de segurança", post, "/cluster/firewall/groups", "firewall.write", params(strReq("group"), str("comment")))
	reg("firewall.cluster.group.delete", gf, "Excluir grupo de segurança", del, "/cluster/firewall/groups/{group}", "firewall.delete", destructive())
	reg("firewall.cluster.group.rule.create", gf, "Criar regra no grupo", post, "/cluster/firewall/groups/{group}", "firewall.write", open())
	reg("firewall.cluster.group.rule.update", gf, "Editar regra do grupo", put, "/cluster/firewall/groups/{group}/{pos}", "firewall.write", open())
	reg("firewall.cluster.group.rule.delete", gf, "Excluir regra do grupo", del, "/cluster/firewall/groups/{group}/{pos}", "firewall.delete", destructive())

	// Fase 4 — HA
	gh := "Alta disponibilidade"
	reg("ha.resource.create", gh, "Adicionar recurso HA", post, "/cluster/ha/resources", "ha.write", open(), params(strReq("sid")))
	reg("ha.resource.update", gh, "Editar recurso HA", put, "/cluster/ha/resources/{sid}", "ha.write", open())
	reg("ha.resource.delete", gh, "Remover recurso HA", del, "/cluster/ha/resources/{sid}", "ha.delete", destructive())
	reg("ha.resource.migrate", gh, "Migrar recurso HA", post, "/cluster/ha/resources/{sid}/migrate", "ha.execute", params(strReq("node")))
	reg("ha.resource.relocate", gh, "Realocar recurso HA", post, "/cluster/ha/resources/{sid}/relocate", "ha.execute", params(strReq("node")))
	reg("ha.group.create", gh, "Criar grupo HA", post, "/cluster/ha/groups", "ha.write", open(), params(strReq("group"), strReq("nodes")))
	reg("ha.group.update", gh, "Editar grupo HA", put, "/cluster/ha/groups/{group}", "ha.write", open())
	reg("ha.group.delete", gh, "Excluir grupo HA", del, "/cluster/ha/groups/{group}", "ha.delete", destructive())
	reg("ha.rule.create", gh, "Criar regra HA", post, "/cluster/ha/rules", "ha.write", open(), params(strReq("rule"), strReq("type")))
	reg("ha.rule.update", gh, "Editar regra HA", put, "/cluster/ha/rules/{id}", "ha.write", open())
	reg("ha.rule.delete", gh, "Excluir regra HA", del, "/cluster/ha/rules/{id}", "ha.delete", destructive())

	// Fase 4 — SDN
	gn := "SDN"
	reg("sdn.zone.create", gn, "Criar zona", post, "/cluster/sdn/zones", "sdn.write", open(), params(strReq("zone"), strReq("type")))
	reg("sdn.zone.update", gn, "Editar zona", put, "/cluster/sdn/zones/{zone}", "sdn.write", open())
	reg("sdn.zone.delete", gn, "Excluir zona", del, "/cluster/sdn/zones/{zone}", "sdn.delete", destructive())
	reg("sdn.vnet.create", gn, "Criar VNet", post, "/cluster/sdn/vnets", "sdn.write", open(), params(strReq("vnet"), strReq("zone")))
	reg("sdn.vnet.update", gn, "Editar VNet", put, "/cluster/sdn/vnets/{vnet}", "sdn.write", open())
	reg("sdn.vnet.delete", gn, "Excluir VNet", del, "/cluster/sdn/vnets/{vnet}", "sdn.delete", destructive())
	reg("sdn.subnet.create", gn, "Criar sub-rede", post, "/cluster/sdn/vnets/{vnet}/subnets", "sdn.write", open(), params(strReq("subnet")), fixed(map[string]any{"type": "subnet"}))
	reg("sdn.subnet.update", gn, "Editar sub-rede", put, "/cluster/sdn/vnets/{vnet}/subnets/{subnet}", "sdn.write", open())
	reg("sdn.subnet.delete", gn, "Excluir sub-rede", del, "/cluster/sdn/vnets/{vnet}/subnets/{subnet}", "sdn.delete", destructive())
	reg("sdn.apply", gn, "Aplicar configuração SDN", put, "/cluster/sdn", "sdn.execute", destructive())

	// Fase 4 — Ceph
	gc := "Ceph"
	reg("ceph.pool.create", gc, "Criar pool", post, "/nodes/{node}/ceph/pool", "ceph.write", open(), params(strReq("name")))
	reg("ceph.pool.update", gc, "Editar pool", put, "/nodes/{node}/ceph/pool/{name}", "ceph.write", open())
	reg("ceph.pool.delete", gc, "Excluir pool", del, "/nodes/{node}/ceph/pool/{name}", "ceph.delete", destructive(), params(boolP("force"), boolP("remove_storages")))
	reg("ceph.osd.create", gc, "Criar OSD", post, "/nodes/{node}/ceph/osd", "ceph.write", open(), params(strReq("dev")))
	reg("ceph.osd.delete", gc, "Destruir OSD", del, "/nodes/{node}/ceph/osd/{osdid}", "ceph.delete", destructive(), params(boolP("cleanup")))
	reg("ceph.osd.in", gc, "Marcar OSD in", post, "/nodes/{node}/ceph/osd/{osdid}/in", "ceph.execute")
	reg("ceph.osd.out", gc, "Marcar OSD out", post, "/nodes/{node}/ceph/osd/{osdid}/out", "ceph.execute", destructive())
	reg("ceph.osd.scrub", gc, "Scrub do OSD", post, "/nodes/{node}/ceph/osd/{osdid}/scrub", "ceph.execute", params(boolP("deep")))
	reg("ceph.mon.create", gc, "Criar monitor", post, "/nodes/{node}/ceph/mon/{monid}", "ceph.write", open())
	reg("ceph.mon.delete", gc, "Destruir monitor", del, "/nodes/{node}/ceph/mon/{monid}", "ceph.delete", destructive())
	reg("ceph.mgr.create", gc, "Criar manager", post, "/nodes/{node}/ceph/mgr/{monid}", "ceph.write")
	reg("ceph.mgr.delete", gc, "Destruir manager", del, "/nodes/{node}/ceph/mgr/{monid}", "ceph.delete", destructive())
	for _, op := range []string{"start", "stop", "restart"} {
		opts := []opt{params(str("service"))}
		if op != "start" {
			opts = append(opts, destructive())
		}
		reg("ceph.service."+op, gc, "Serviço Ceph: "+op, post, "/nodes/{node}/ceph/"+op, "ceph.execute", opts...)
	}
	reg("ceph.flag.set", gc, "Definir flag", put, "/cluster/ceph/flags/{flag}", "ceph.execute", destructive(),
		params(Param{Name: "value", Type: TBool, Required: true}))

	// Fase 4 — replicação
	gr := "Replicação"
	reg("replication.create", gr, "Criar job de replicação", post, "/cluster/replication", "replication.write", open(),
		params(strReq("id"), strReq("target")), fixed(map[string]any{"type": "local"}))
	reg("replication.update", gr, "Editar job de replicação", put, "/cluster/replication/{id}", "replication.write", open())
	reg("replication.delete", gr, "Excluir job de replicação", del, "/cluster/replication/{id}", "replication.delete", destructive(),
		params(boolP("force"), boolP("keep")))
	reg("replication.run", gr, "Replicar agora", post, "/nodes/{node}/replication/{id}/schedule_now", "replication.execute")

	// Fase 4 — ACME
	ga := "Certificados (ACME)"
	reg("acme.account.create", ga, "Registrar conta ACME", post, "/cluster/acme/account", "acme.write",
		params(str("name"), strReq("contact"), str("directory"), str("tos_url"), str("eab-kid"), secret("eab-hmac-key", false)))
	reg("acme.account.delete", ga, "Remover conta ACME", del, "/cluster/acme/account/{name}", "acme.delete", destructive())
	reg("acme.plugin.create", ga, "Criar plugin ACME", post, "/cluster/acme/plugins", "acme.write", open(), params(strReq("id"), strReq("type")))
	reg("acme.plugin.update", ga, "Editar plugin ACME", put, "/cluster/acme/plugins/{id}", "acme.write", open())
	reg("acme.plugin.delete", ga, "Excluir plugin ACME", del, "/cluster/acme/plugins/{id}", "acme.delete", destructive())
	reg("acme.cert.order", ga, "Emitir certificado", post, "/nodes/{node}/certificates/acme/certificate", "acme.execute", params(boolP("force")))
	reg("acme.cert.renew", ga, "Renovar certificado", put, "/nodes/{node}/certificates/acme/certificate", "acme.execute", params(boolP("force")))

	// Fase 4 — ações em massa
	gm := "Ações em massa"
	reg("bulk.guest.start", gm, "Ligar convidados", post, "/cluster/bulk-action/guest/start", "vms.execute", params(str("vms")))
	reg("bulk.guest.shutdown", gm, "Desligar convidados", post, "/cluster/bulk-action/guest/shutdown", "vms.execute", destructive(), params(str("vms"), intP("timeout"), boolP("force-stop")))
	reg("bulk.guest.suspend", gm, "Suspender convidados", post, "/cluster/bulk-action/guest/suspend", "vms.execute", destructive(), params(str("vms")))
	reg("bulk.guest.migrate", gm, "Migrar convidados", post, "/cluster/bulk-action/guest/migrate", "vms.execute", params(strReq("target-node"), str("vms"), boolP("online"), boolP("with-local-disks")))

	// Nó
	gd := "Nó"
	reg("node.startall", gd, "Ligar todos os convidados", post, "/nodes/{node}/startall", "nodes.execute", params(str("vms"), boolP("force")))
	reg("node.stopall", gd, "Desligar todos os convidados", post, "/nodes/{node}/stopall", "nodes.execute", destructive(), params(str("vms"), intP("timeout"), boolP("force-stop")))
	reg("node.migrateall", gd, "Migrar todos os convidados", post, "/nodes/{node}/migrateall", "nodes.execute",
		params(strReq("target"), intP("maxworkers"), boolP("with-local-disks"), str("vms")))
	reg("node.reboot", gd, "Reiniciar nó", post, "/nodes/{node}/status", "nodes.execute", destructive(), fixed(map[string]any{"command": "reboot"}))
	reg("node.shutdown", gd, "Desligar nó", post, "/nodes/{node}/status", "nodes.execute", destructive(), fixed(map[string]any{"command": "shutdown"}))
	reg("node.wakeonlan", gd, "Wake-on-LAN", post, "/nodes/{node}/wakeonlan", "nodes.execute")
	for _, op := range []string{"start", "stop", "restart", "reload"} {
		opts := []opt{}
		if op == "stop" || op == "restart" {
			opts = append(opts, destructive())
		}
		reg("node.service."+op, gd, "Serviço: "+op, post, "/nodes/{node}/services/{service}/"+op, "nodes.services.write", opts...)
	}
	reg("node.dns.update", gd, "Editar DNS", put, "/nodes/{node}/dns", "nodes.dns.write", params(strReq("search"), str("dns1"), str("dns2"), str("dns3")))
	reg("node.time.update", gd, "Editar fuso horário", put, "/nodes/{node}/time", "nodes.time.write", params(strReq("timezone")))
	reg("node.network.create", gd, "Criar interface", post, "/nodes/{node}/network", "nodes.network.write", open(), params(strReq("iface"), strReq("type")))
	reg("node.network.update", gd, "Editar interface", put, "/nodes/{node}/network/{iface}", "nodes.network.write", open(), params(strReq("type")))
	reg("node.network.delete", gd, "Excluir interface", del, "/nodes/{node}/network/{iface}", "nodes.network.write", destructive())
	reg("node.network.apply", gd, "Aplicar rede", put, "/nodes/{node}/network", "nodes.network.write", destructive())
	reg("node.network.revert", gd, "Descartar alterações de rede", del, "/nodes/{node}/network", "nodes.network.write")
	reg("node.apt.update", gd, "Atualizar índice de pacotes", post, "/nodes/{node}/apt/update", "nodes.execute")
	reg("node.config.update", gd, "Editar configuração do nó", put, "/nodes/{node}/config", "nodes.write", open())
}

// IsSecretKey reports whether an open-parameter key looks sensitive and must
// be redacted from audit logs.
func IsSecretKey(k string) bool {
	k = strings.ToLower(k)
	for _, s := range []string{"pass", "secret", "token", "hmac", "key"} {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}
