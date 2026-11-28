package pveactions

import "regexp"

// Actions covering the rest of the Proxmox VE API that makes sense to drive
// from Astronomican: PVE access control, resource pools, datacenter settings
// (options, notifications, metric servers, resource mappings, CPU models),
// the remaining SDN objects, Ceph filesystems, node disks, certificates,
// subscription and APT repositories.
//
// Deliberately NOT exposed, because they open interactive channels, hand out
// credentials or are internal plumbing rather than management operations:
//   - */vncproxy, */termproxy, */spiceproxy, */mtunnel, vncshell, spiceshell
//     (consoles go through the ticketed websocket endpoints instead)
//   - /access/ticket, /access/vncticket, /access/openid/* (logins)
//   - /nodes/{node}/execute, qemu/{vmid}/monitor, qemu/{vmid}/agent (raw
//     command passthrough), qemu/{vmid}/dbus-vmstate
//   - /cluster/config* (creating/joining a cluster needs root credentials and
//     is done once, with pvecm)
//   - storage upload (multipart; use "Baixar por URL")
//   - POST qemu/{vmid}/config and the deprecated PUT/DELETE /pools (same
//     operations as the PUT config / per-pool endpoints already registered)

func init() {
	for name, re := range map[string]string{
		"realm":      `^[A-Za-z][A-Za-z0-9._-]{1,31}$`,
		"groupid":    `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`,
		"roleid":     `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`,
		"userid":     `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}@[A-Za-z][A-Za-z0-9._-]{1,31}$`,
		"tokenid":    `^[A-Za-z][A-Za-z0-9._-]{0,63}$`,
		"tfaid":      `^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`,
		"poolid":     `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}(/[A-Za-z0-9][A-Za-z0-9._-]{0,63}){0,2}$`,
		"cputype":    `^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`,
		"controller": `^[a-zA-Z][a-zA-Z0-9_-]{0,63}$`,
		"dns":        `^[a-zA-Z][a-zA-Z0-9_-]{0,63}$`,
		"ipam":       `^[a-zA-Z][a-zA-Z0-9_-]{0,63}$`,
		"fabric":     `^[a-zA-Z][a-zA-Z0-9]{0,7}$`,
		"fabricnode": `^[a-zA-Z0-9][a-zA-Z0-9.-]{0,62}$`,
		"seq":        `^[0-9]{1,10}$`,
		"routemap":   `^[a-zA-Z][a-zA-Z0-9_-]{0,63}$`,
		"order":      `^[0-9]{1,5}$`,
		"code":       `^[A-Z][A-Z0-9_]{0,63}$`,
		"upid":       `^UPID:[A-Za-z0-9._:@!-]{1,250}$`,
	} {
		pathParamPatterns[name] = regexp.MustCompile(re)
	}

	registerAccess()
	registerPools()
	registerDatacenter()
	registerSDNExtra()
	registerCephExtra()
	registerNodeExtra()
	registerGuestExtra()
}

// PVE users, groups, roles, ACL, realms, API tokens and TFA.
func registerAccess() {
	g := "Acesso (PVE)"
	w, d := "pve.access.write", "pve.access.delete"

	reg("access.user.create", g, "Criar usuário", post, "/access/users", w,
		params(pattern(strReq("userid"), `^[^\s@]+@[^\s@]+$`), secret("password", false), str("comment"), str("email"),
			str("firstname"), str("lastname"), str("groups"), boolP("enable"), intP("expire"), secret("keys", false)))
	reg("access.user.update", g, "Editar usuário", put, "/access/users/{userid}", w,
		params(str("comment"), str("email"), str("firstname"), str("lastname"), str("groups"), boolP("append"), boolP("enable"),
			intP("expire"), secret("keys", false)))
	reg("access.user.delete", g, "Excluir usuário", del, "/access/users/{userid}", d, destructive())
	reg("access.user.password", g, "Trocar senha de usuário", put, "/access/password", w, destructive(),
		params(pattern(strReq("userid"), `^[^\s@]+@[^\s@]+$`), secret("password", true), secret("confirmation-password", false)))
	reg("access.user.unlock-tfa", g, "Desbloquear TFA do usuário", put, "/access/users/{userid}/unlock-tfa", w)

	reg("access.token.create", g, "Criar API token", post, "/access/users/{userid}/token/{tokenid}", w,
		params(str("comment"), intP("expire"), boolP("privsep")))
	reg("access.token.update", g, "Editar API token", put, "/access/users/{userid}/token/{tokenid}", w,
		params(str("comment"), intP("expire"), boolP("privsep")))
	reg("access.token.regenerate", g, "Regenerar segredo do token", put, "/access/users/{userid}/token/{tokenid}", w, destructive(),
		fixed(map[string]any{"regenerate": 1}))
	reg("access.token.delete", g, "Excluir API token", del, "/access/users/{userid}/token/{tokenid}", d, destructive())

	reg("access.group.create", g, "Criar grupo", post, "/access/groups", w, params(strReq("groupid"), str("comment")))
	reg("access.group.update", g, "Editar grupo", put, "/access/groups/{groupid}", w, params(str("comment")))
	reg("access.group.delete", g, "Excluir grupo", del, "/access/groups/{groupid}", d, destructive())

	reg("access.role.create", g, "Criar papel", post, "/access/roles", w, params(strReq("roleid"), str("privs")))
	reg("access.role.update", g, "Editar papel", put, "/access/roles/{roleid}", w, params(str("privs"), boolP("append")))
	reg("access.role.delete", g, "Excluir papel", del, "/access/roles/{roleid}", d, destructive())

	aclParams := params(strReq("path"), strReq("roles"), str("users"), str("groups"), str("tokens"), boolP("propagate"))
	reg("access.acl.grant", g, "Conceder permissão (ACL)", put, "/access/acl", w, aclParams)
	reg("access.acl.revoke", g, "Revogar permissão (ACL)", put, "/access/acl", d, destructive(), aclParams, fixed(map[string]any{"delete": 1}))

	reg("access.realm.create", g, "Criar realm", post, "/access/domains", w, open(), params(strReq("realm"), strReq("type")))
	reg("access.realm.update", g, "Editar realm", put, "/access/domains/{realm}", w, open())
	reg("access.realm.delete", g, "Excluir realm", del, "/access/domains/{realm}", d, destructive())
	reg("access.realm.sync", g, "Sincronizar realm", post, "/access/domains/{realm}/sync", w,
		params(boolP("dry-run"), boolP("enable-new"), str("remove-vanished"), enum("scope", "users", "groups", "both")))

	reg("access.tfa.add", g, "Adicionar TFA", post, "/access/tfa/{userid}", w,
		params(Param{Name: "type", Type: TEnum, Required: true, Enum: []string{"totp", "webauthn", "recovery", "yubico"}},
			str("description"), secret("totp", false), secret("value", false), str("challenge"), secret("password", false)))
	reg("access.tfa.update", g, "Editar TFA", put, "/access/tfa/{userid}/{tfaid}", w,
		params(str("description"), boolP("enable"), secret("password", false)))
	reg("access.tfa.delete", g, "Remover TFA", del, "/access/tfa/{userid}/{tfaid}", d, destructive(), params(secret("password", false)))
}

func registerPools() {
	g := "Resource pools"
	reg("pool.create", g, "Criar pool", post, "/pools", "pools.write", params(strReq("poolid"), str("comment")))
	reg("pool.update", g, "Editar pool / membros", put, "/pools/{poolid}", "pools.write",
		params(str("comment"), str("vms"), str("storage"), boolP("allow-move")))
	reg("pool.members.remove", g, "Remover membros do pool", put, "/pools/{poolid}", "pools.write", destructive(),
		params(str("vms"), str("storage")), fixed(map[string]any{"delete": 1}))
	reg("pool.delete", g, "Excluir pool", del, "/pools/{poolid}", "pools.delete", destructive())
}

// Datacenter-wide settings.
func registerDatacenter() {
	g := "Datacenter"
	w, d, x := "cluster.write", "cluster.delete", "cluster.execute"

	reg("cluster.options.update", g, "Editar opções do datacenter", put, "/cluster/options", w, open())

	gn := "Notificações"
	for _, kind := range []string{"sendmail", "smtp", "gotify", "webhook"} {
		base := "/cluster/notifications/endpoints/" + kind
		reg("notification."+kind+".create", gn, "Criar destino "+kind, post, base, w, open(), params(strReq("name")))
		reg("notification."+kind+".update", gn, "Editar destino "+kind, put, base+"/{name}", w, open())
		reg("notification."+kind+".delete", gn, "Excluir destino "+kind, del, base+"/{name}", d, destructive())
	}
	reg("notification.matcher.create", gn, "Criar regra de notificação", post, "/cluster/notifications/matchers", w, open(), params(strReq("name")))
	reg("notification.matcher.update", gn, "Editar regra de notificação", put, "/cluster/notifications/matchers/{name}", w, open())
	reg("notification.matcher.delete", gn, "Excluir regra de notificação", del, "/cluster/notifications/matchers/{name}", d, destructive())
	reg("notification.target.test", gn, "Enviar notificação de teste", post, "/cluster/notifications/targets/{name}/test", x)

	gm := "Métricas"
	reg("metrics.server.create", gm, "Criar servidor de métricas", post, "/cluster/metrics/server/{id}", w, open(),
		params(strReq("server"), intReq("port"), Param{Name: "type", Type: TEnum, Required: true, Enum: []string{"graphite", "influxdb", "opentelemetry"}}))
	reg("metrics.server.update", gm, "Editar servidor de métricas", put, "/cluster/metrics/server/{id}", w, open(),
		params(strReq("server"), intReq("port")))
	reg("metrics.server.delete", gm, "Excluir servidor de métricas", del, "/cluster/metrics/server/{id}", d, destructive())

	gp := "Mapeamentos de recursos"
	for _, kind := range []string{"pci", "usb", "dir"} {
		base := "/cluster/mapping/" + kind
		reg("mapping."+kind+".create", gp, "Criar mapeamento "+kind, post, base, w, open(), params(strReq("id"), strReq("map")))
		reg("mapping."+kind+".update", gp, "Editar mapeamento "+kind, put, base+"/{id}", w, open())
		reg("mapping."+kind+".delete", gp, "Excluir mapeamento "+kind, del, base+"/{id}", d, destructive())
	}

	gc := "Modelos de CPU"
	reg("cpumodel.create", gc, "Criar modelo de CPU", post, "/cluster/qemu/custom-cpu-models", w, open(), params(strReq("cputype"), strReq("reported-model")))
	reg("cpumodel.update", gc, "Editar modelo de CPU", put, "/cluster/qemu/custom-cpu-models/{cputype}", w, open())
	reg("cpumodel.delete", gc, "Excluir modelo de CPU", del, "/cluster/qemu/custom-cpu-models/{cputype}", d, destructive())

	gj := "Jobs de sincronização de realm"
	reg("realmsync.create", gj, "Criar job de sync", post, "/cluster/jobs/realm-sync/{id}", w, open(), params(strReq("schedule"), strReq("realm")))
	reg("realmsync.update", gj, "Editar job de sync", put, "/cluster/jobs/realm-sync/{id}", w, open(), params(strReq("schedule")))
	reg("realmsync.delete", gj, "Excluir job de sync", del, "/cluster/jobs/realm-sync/{id}", d, destructive())

	gh := "Alta disponibilidade"
	reg("ha.arm", gh, "Armar HA", post, "/cluster/ha/status/arm-ha", "ha.execute")
	reg("ha.disarm", gh, "Desarmar HA", post, "/cluster/ha/status/disarm-ha", "ha.execute", destructive(),
		params(Param{Name: "resource-mode", Type: TEnum, Required: true, Enum: []string{"freeze", "ignore"}}))

	ga := "Certificados (ACME)"
	reg("acme.account.update", ga, "Editar conta ACME", put, "/cluster/acme/account/{name}", "acme.write", params(str("contact")))

	// Firewall: editing an IPSet entry was the only missing verb per scope.
	for scope, base := range map[string]string{
		"cluster": "/cluster/firewall",
		"qemu":    "/nodes/{node}/qemu/{vmid}/firewall",
		"lxc":     "/nodes/{node}/lxc/{vmid}/firewall",
	} {
		reg("firewall."+scope+".ipset.entry.update", "Firewall", "Editar entrada do IPSet ("+scope+")", put, base+"/ipset/{name}/{cidr}", "firewall.write",
			params(str("comment"), boolP("nomatch")))
	}
}

func registerSDNExtra() {
	g := "SDN"
	w, d, x := "sdn.write", "sdn.delete", "sdn.execute"

	for _, o := range []struct{ key, label, path, id string }{
		{"controller", "controlador", "/cluster/sdn/controllers", "controller"},
		{"ipam", "IPAM", "/cluster/sdn/ipams", "ipam"},
		{"dns", "DNS", "/cluster/sdn/dns", "dns"},
	} {
		reg("sdn."+o.key+".create", g, "Criar "+o.label, post, o.path, w, open(), params(strReq(o.id), strReq("type")))
		reg("sdn."+o.key+".update", g, "Editar "+o.label, put, o.path+"/{"+o.id+"}", w, open())
		reg("sdn."+o.key+".delete", g, "Excluir "+o.label, del, o.path+"/{"+o.id+"}", d, destructive())
	}

	reg("sdn.fabric.create", g, "Criar fabric", post, "/cluster/sdn/fabrics/fabric", w, open(), params(strReq("id"), strReq("protocol")))
	reg("sdn.fabric.update", g, "Editar fabric", put, "/cluster/sdn/fabrics/fabric/{id}", w, open(), params(strReq("protocol")))
	reg("sdn.fabric.delete", g, "Excluir fabric", del, "/cluster/sdn/fabrics/fabric/{id}", d, destructive())
	reg("sdn.fabric.node.create", g, "Adicionar nó ao fabric", post, "/cluster/sdn/fabrics/node/{fabric}", w, open(), params(strReq("node_id"), strReq("protocol")))
	reg("sdn.fabric.node.update", g, "Editar nó do fabric", put, "/cluster/sdn/fabrics/node/{fabric}/{fabricnode}", w, open(), params(strReq("protocol")))
	reg("sdn.fabric.node.delete", g, "Remover nó do fabric", del, "/cluster/sdn/fabrics/node/{fabric}/{fabricnode}", d, destructive())

	reg("sdn.prefixlist.create", g, "Criar prefix-list", post, "/cluster/sdn/prefix-lists", w, open(), params(strReq("id")))
	reg("sdn.prefixlist.update", g, "Editar prefix-list", put, "/cluster/sdn/prefix-lists/{id}", w, open())
	reg("sdn.prefixlist.delete", g, "Excluir prefix-list", del, "/cluster/sdn/prefix-lists/{id}", d, destructive())
	reg("sdn.prefixlist.entry.create", g, "Adicionar entrada à prefix-list", post, "/cluster/sdn/prefix-lists/{id}/entries", w, open(),
		params(Param{Name: "action", Type: TEnum, Required: true, Enum: []string{"permit", "deny"}}, strReq("prefix")))
	reg("sdn.prefixlist.entry.update", g, "Editar entrada da prefix-list", put, "/cluster/sdn/prefix-lists/{id}/entries/{seq}", w, open())
	reg("sdn.prefixlist.entry.delete", g, "Remover entrada da prefix-list", del, "/cluster/sdn/prefix-lists/{id}/entries/{seq}", d, destructive())

	reg("sdn.routemap.entry.create", g, "Criar entrada de route-map", post, "/cluster/sdn/route-maps/entries", w, open(),
		params(strReq("route-map-id"), intReq("order"), Param{Name: "action", Type: TEnum, Required: true, Enum: []string{"permit", "deny"}}))
	reg("sdn.routemap.entry.update", g, "Editar entrada de route-map", put, "/cluster/sdn/route-maps/entries/{routemap}/entry/{order}", w, open())
	reg("sdn.routemap.entry.delete", g, "Excluir entrada de route-map", del, "/cluster/sdn/route-maps/entries/{routemap}/entry/{order}", d, destructive())

	reg("sdn.vnet.firewall.rule.create", g, "Criar regra de firewall da VNet", post, "/cluster/sdn/vnets/{vnet}/firewall/rules", "firewall.write", open())
	reg("sdn.vnet.firewall.rule.update", g, "Editar regra de firewall da VNet", put, "/cluster/sdn/vnets/{vnet}/firewall/rules/{pos}", "firewall.write", open())
	reg("sdn.vnet.firewall.rule.delete", g, "Excluir regra de firewall da VNet", del, "/cluster/sdn/vnets/{vnet}/firewall/rules/{pos}", "firewall.delete", destructive())
	reg("sdn.vnet.firewall.options.update", g, "Opções de firewall da VNet", put, "/cluster/sdn/vnets/{vnet}/firewall/options", "firewall.write", open())

	ipParams := params(strReq("ip"), strReq("zone"), str("mac"))
	reg("sdn.vnet.ip.create", g, "Reservar IP na VNet", post, "/cluster/sdn/vnets/{vnet}/ips", w, ipParams)
	reg("sdn.vnet.ip.update", g, "Editar IP da VNet", put, "/cluster/sdn/vnets/{vnet}/ips", w, ipParams, params(intP("vmid")))
	reg("sdn.vnet.ip.delete", g, "Liberar IP da VNet", del, "/cluster/sdn/vnets/{vnet}/ips", d, destructive(), ipParams)

	reg("sdn.lock.acquire", g, "Bloquear configuração SDN", post, "/cluster/sdn/lock", x, params(boolP("allow-pending")))
	reg("sdn.lock.release", g, "Liberar bloqueio SDN", del, "/cluster/sdn/lock", x, destructive(), params(secret("lock-token", false), boolP("force")))
	reg("sdn.rollback", g, "Descartar alterações pendentes do SDN", post, "/cluster/sdn/rollback", x, destructive(),
		params(secret("lock-token", false), boolP("release-lock")))
}

func registerCephExtra() {
	g := "Ceph"
	reg("ceph.init", g, "Inicializar Ceph", post, "/nodes/{node}/ceph/init", "ceph.write", destructive(),
		params(str("network"), str("cluster-network"), intP("size"), intP("min_size"), intP("pg_bits"), boolP("disable_cephx")))
	reg("ceph.fs.create", g, "Criar CephFS", post, "/nodes/{node}/ceph/fs/{name}", "ceph.write", params(intP("pg_num"), boolP("add-storage")))
	reg("ceph.fs.delete", g, "Destruir CephFS", del, "/nodes/{node}/ceph/fs/{name}", "ceph.delete", destructive(),
		params(boolP("remove-pools"), boolP("remove-storages")))
	reg("ceph.mds.create", g, "Criar MDS", post, "/nodes/{node}/ceph/mds/{name}", "ceph.write", params(boolP("hotstandby")))
	reg("ceph.mds.delete", g, "Destruir MDS", del, "/nodes/{node}/ceph/mds/{name}", "ceph.delete", destructive())
	reg("ceph.flags.update", g, "Definir flags do cluster", put, "/cluster/ceph/flags", "ceph.execute", destructive(),
		params(boolP("noautoscale"), boolP("nobackfill"), boolP("nodeep-scrub"), boolP("nodown"), boolP("noin"), boolP("noout"),
			boolP("norebalance"), boolP("norecover"), boolP("noscrub"), boolP("notieragent"), boolP("noup"), boolP("pause")))
	reg("ceph.health.mute", g, "Silenciar alerta de saúde", put, "/cluster/ceph/health-mute/{code}", "ceph.execute",
		params(Param{Name: "value", Type: TBool, Required: true}, boolP("sticky"), str("ttl")))

	restartParams := params(Param{Name: "service-type", Type: TEnum, Required: true, Enum: []string{"mon", "mgr", "osd", "mds"}},
		boolP("dry-run"), boolP("force"), boolP("only-outdated"), intP("timeout"))
	reg("ceph.restart-bulk.cluster", g, "Reiniciar serviços Ceph (cluster)", post, "/cluster/ceph/restart-bulk", "ceph.execute", destructive(), restartParams)
	reg("ceph.restart-bulk.node", g, "Reiniciar serviços Ceph (nó)", post, "/nodes/{node}/ceph/restart-bulk", "ceph.execute", destructive(),
		restartParams, params(boolP("resume"), boolP("set-noout")))
}

func registerNodeExtra() {
	g := "Discos"
	w, d := "nodes.disks.write", "nodes.disks.delete"
	dev := func() Param { return pattern(strReq("device"), `^/dev/[A-Za-z0-9/_.:-]{1,120}$`) }
	cleanup := params(boolP("cleanup-config"), boolP("cleanup-disks"))

	reg("disk.initgpt", g, "Inicializar disco com GPT", post, "/nodes/{node}/disks/initgpt", w, destructive(),
		params(pattern(strReq("disk"), `^/dev/[A-Za-z0-9/_.:-]{1,120}$`), str("uuid")))
	reg("disk.wipe", g, "Apagar disco", put, "/nodes/{node}/disks/wipedisk", d, destructive(),
		params(pattern(strReq("disk"), `^/dev/[A-Za-z0-9/_.:-]{1,120}$`)))
	reg("disk.directory.create", g, "Criar diretório em disco", post, "/nodes/{node}/disks/directory", w, destructive(),
		params(dev(), strReq("name"), enum("filesystem", "ext4", "xfs"), boolP("add_storage")))
	reg("disk.directory.delete", g, "Remover diretório", del, "/nodes/{node}/disks/directory/{name}", d, destructive(), cleanup)
	reg("disk.lvm.create", g, "Criar volume group LVM", post, "/nodes/{node}/disks/lvm", w, destructive(),
		params(dev(), strReq("name"), boolP("add_storage")))
	reg("disk.lvm.delete", g, "Remover volume group LVM", del, "/nodes/{node}/disks/lvm/{name}", d, destructive(), cleanup)
	reg("disk.lvmthin.create", g, "Criar thin pool LVM", post, "/nodes/{node}/disks/lvmthin", w, destructive(),
		params(dev(), strReq("name"), boolP("add_storage")))
	reg("disk.lvmthin.delete", g, "Remover thin pool LVM", del, "/nodes/{node}/disks/lvmthin/{name}", d, destructive(),
		params(strReq("volume-group")), cleanup)
	reg("disk.zfs.create", g, "Criar pool ZFS", post, "/nodes/{node}/disks/zfs", w, destructive(),
		params(strReq("devices"), strReq("name"),
			Param{Name: "raidlevel", Type: TEnum, Required: true, Enum: []string{"single", "mirror", "raid10", "raidz", "raidz2", "raidz3", "draid", "draid2", "draid3"}},
			intP("ashift"), enum("compression", "on", "off", "gzip", "lz4", "lzjb", "zle", "zstd"), str("draid-config"), boolP("add_storage")))
	reg("disk.zfs.delete", g, "Destruir pool ZFS", del, "/nodes/{node}/disks/zfs/{name}", d, destructive(), cleanup)

	gn := "Nó"
	reg("node.suspendall", gn, "Suspender todos os convidados", post, "/nodes/{node}/suspendall", "nodes.execute", destructive(),
		params(str("vms"), intP("max-workers")))
	reg("node.task.stop", gn, "Interromper tarefa", del, "/nodes/{node}/tasks/{upid}", "nodes.execute", destructive())
	reg("node.hosts.update", gn, "Editar /etc/hosts", post, "/nodes/{node}/hosts", "nodes.write", destructive(), params(strReq("data"), str("digest")))
	reg("node.subscription.set", gn, "Definir chave de assinatura", put, "/nodes/{node}/subscription", "nodes.write",
		params(pattern(secret("key", true), `^[A-Za-z0-9-]{8,64}$`)))
	reg("node.subscription.check", gn, "Verificar assinatura", post, "/nodes/{node}/subscription", "nodes.execute", params(boolP("force")))
	reg("node.subscription.delete", gn, "Remover assinatura", del, "/nodes/{node}/subscription", "nodes.write", destructive())
	reg("node.apt.repository.add", gn, "Adicionar repositório padrão", put, "/nodes/{node}/apt/repositories", "nodes.apt.write",
		params(pattern(strReq("handle"), `^[a-z0-9-]{1,60}$`), str("digest")))
	reg("node.apt.repository.toggle", gn, "Ativar/desativar repositório", post, "/nodes/{node}/apt/repositories", "nodes.apt.write",
		params(strReq("path"), intReq("index"), boolP("enabled"), str("digest")))

	gs := "Storage"
	reg("storage.template.download", gs, "Baixar template de container", post, "/nodes/{node}/aplinfo", "storage.write",
		params(strReq("storage"), strReq("template")))
	reg("storage.oci.pull", gs, "Baixar imagem OCI", post, "/nodes/{node}/storage/{storage}/oci-registry-pull", "storage.write",
		params(strReq("reference"), str("filename")))
	reg("storage.content.copy", gs, "Copiar volume", post, "/nodes/{node}/storage/{storage}/content/{volume}", "storage.write",
		params(strReq("target"), str("target_node")))

	gb := "Backup"
	reg("backup.prune", gb, "Podar backups", del, "/nodes/{node}/storage/{storage}/prunebackups", "backup.delete", destructive(),
		params(str("prune-backups"), enum("type", "qemu", "lxc"), intP("vmid")))

	ga := "Certificados (ACME)"
	reg("acme.cert.revoke", ga, "Revogar certificado ACME", del, "/nodes/{node}/certificates/acme/certificate", "acme.delete", destructive())
	reg("cert.custom.upload", ga, "Enviar certificado próprio", post, "/nodes/{node}/certificates/custom", "acme.write", destructive(),
		params(strReq("certificates"), secret("key", false), boolP("force"), boolP("restart")))
	reg("cert.custom.delete", ga, "Remover certificado próprio", del, "/nodes/{node}/certificates/custom", "acme.delete", destructive(),
		params(boolP("restart")))
}

func registerGuestExtra() {
	g := "Máquinas virtuais"
	base := "/nodes/{node}/qemu/{vmid}"
	reg("qemu.agent.fstrim", g, "Agente: fstrim", post, base+"/agent/fstrim", "vms.execute")
	reg("qemu.agent.fsfreeze-status", g, "Agente: estado do congelamento", post, base+"/agent/fsfreeze-status", "vms.execute")
	reg("qemu.agent.shutdown", g, "Agente: desligar", post, base+"/agent/shutdown", "vms.execute", destructive())
	for _, mode := range []string{"disk", "ram", "hybrid"} {
		reg("qemu.agent.suspend-"+mode, g, "Agente: suspender ("+mode+")", post, base+"/agent/suspend-"+mode, "vms.execute", destructive())
	}
	reg("qemu.agent.file-write", g, "Agente: gravar arquivo", post, base+"/agent/file-write", "vms.agent.exec", destructive(),
		params(strReq("file"), strReq("content"), boolP("encode")))

	remote := []Param{secret("target-endpoint", true), strReq("target-bridge"), strReq("target-storage"), intP("target-vmid"),
		boolP("online"), boolP("delete"), intP("bwlimit")}
	reg("qemu.remote_migrate", g, "Migrar para outro cluster", post, base+"/remote_migrate", "vms.execute", destructive(), params(remote...))
	reg("lxc.remote_migrate", "Containers", "Migrar para outro cluster", post, "/nodes/{node}/lxc/{vmid}/remote_migrate", "containers.execute", destructive(),
		params(remote...), params(boolP("restart"), intP("timeout")))
}
