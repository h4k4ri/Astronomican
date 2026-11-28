# PLAN — Cobertura total da API Proxmox + MCP read-only + Hardening

> Alvo: Astronomican/Astronomican (backend Go `chi` + frontend React/Vite + Postgres).
> Referência da API: https://pve.proxmox.com/pve-docs/api-viewer/
> Status atual: leitura quase completa de `/cluster` e `/nodes`; escrita só no
> fluxo cloud-init (`createEmptyVM → importDisk → setCloudInit → resize → start/stop/delete`).
> O client `proxmox/client.go` é **100% GET** hoje — base direta do MCP read-only.

---

## Status — 2026-10-02 (rodada 2)

Tudo abaixo está implementado e validado: testes unitários, E2E com API +
Postgres reais e PVE falso (motor de ações 47/47, MCP 28/28) e E2E de UI no
Chrome (21/21).

**Rodada 1:** RBAC no backend; CSRF; HTTPS sempre; MCP read-only com 6 travas.

**Rodada 2:**
- **Migrations aplicadas uma vez** (`schema_migrations`, lock, transação):
  customizações de papéis persistem. Migration 036 alinha o `operator` à
  intenção da 012 (sem shell nos nós), igual em instalação nova e upgrade.
- **TLS estrito com o Proxmox**: fingerprint obrigatório (ou CA válida); endpoint
  e botão "Obter do servidor"; modo legado sem verificação removido do código.
- **SSH com chave do host fixada** (TOFU) + "Esquecer chave"; corrigido timeout
  de 15 ns no terminal.
- **IP do cliente confiável** (`TRUSTED_PROXIES`) e **rate limit no login**.
- **Fase 0**: `proxmox.WriteClient` + `WaitTask`, separado das leituras.
- **Fases 1–4**: motor de ações `pveactions` com ~170 ações (VM, LXC, storage,
  backup/restore, firewall, HA, SDN, Ceph, replicação, ACME, massa, nó), RBAC por
  ação, confirmação em destrutivas, auditoria com redação de segredos.
- **Fase 5**: leitura genérica com permissão por área + Explorador da API.
- **Auditoria** de toda requisição mutante (`api_audit_log`) + tela.
- **UI do MCP**: tokens (self-service), expor conexões (token PVE verificado
  como somente-leitura no ato), auditoria do MCP.
- **UI**: operações em VMs/LXC (modal de container novo), aba Operações do nó,
  página Operações do cluster.

Pendências conhecidas:
- [ ] Upload de arquivo local para storage (hoje: "Baixar por URL").
- [x] CRUD de resource pools (`/pools`) e de usuários/grupos/papéis/ACL/realms/tokens/TFA do PVE (`/access`).
- [x] Cobertura da API (2026-11-17): 311 dos 338 endpoints de escrita do api-viewer têm ação no motor
      (`pveactions/registry_extra.go`): datacenter (opções, notificações, métricas, mapeamentos, modelos de CPU),
      SDN completo (controladores, IPAM, DNS, fabrics, prefix-lists, route-maps, firewall/IPs de VNet, lock/rollback),
      Ceph (init, CephFS, MDS, flags, restart em massa), discos do nó (GPT, wipe, ZFS, LVM, LVM-thin, diretório),
      certificados próprios, assinatura, repositórios APT, poda de backups, migração entre clusters.
      Os 27 restantes ficam de fora de propósito (consoles/proxies, tickets de login, `execute`/`monitor`,
      criar/juntar cluster, upload multipart, endpoints duplicados/obsoletos) — lista no topo do arquivo.
- [ ] Rate limit e cache de permissões são por processo (várias réplicas da API não compartilham).
- [ ] Proxy Vite → API sem verificação TLS no salto loopback (cert com SAN do DOMAIN).

---

## Proxmox Backup Server (PBS) — 2026-11-18

Referência: https://pbs.proxmox.com/docs/api-viewer/ (367 endpoints: 185 GET, 91 POST, 53 PUT, 38 DELETE).

**Status: cobertura total da API.** 336 de 367 endpoints alcançáveis pelo Astronomican:
**165 ações** no motor `pbsactions` (todo POST/PUT/DELETE de gestão + o GET com efeito colateral
`/tape/media/destroy`) e **171 leituras** pela leitura genérica com permissão por área.
Os **31 restantes ficam de fora de propósito** (lista abaixo e no topo de `registry_gen.go`).

Arquitetura (espelho do PVE):
- [x] **Conexões PBS** (`modules/pbs`, tabela `pbs_connections`): URL, fingerprint, API token
      `usuario@realm!token` + segredo criptografado com a mesma chave das conexões PVE; enviado como
      `Authorization: PBSAPIToken=<id>:<segredo>`. Validação no servidor ao salvar, "Testar", e
      "Obter do servidor" (fingerprint). Porta padrão 8007.
- [x] **Clients**: `pbs.ReadClient` (transporte que bloqueia tudo ≠ GET/HEAD, igual ao `pveread`) e
      `pbs.WriteClient` (POST/PUT com corpo JSON, GET/DELETE com query). TLS estrito com fingerprint fixado
      (`security.PVETLSConfig`), sem seguir redirects. `WaitTask` em `/nodes/{node}/tasks/{upid}/status`.
- [x] **Motor `pbsactions`**: registry **gerado** do schema por `backend/tools/pbsgen`
      (`go generate ./internal/modules/pbsactions`; snapshot em `pbsactions/schema/pbs-api.json`).
      Tipos do schema → `string/int/number/bool/enum/list`; parâmetros de credencial (`password`, `secret`,
      `token`, `key`, `passphrase`, `totp`, `hmac`, `data` de plugins ACME…) marcados `Secret` e redigidos na
      auditoria; DELETE e operações destrutivas (prune, wipe, format, destroy, remove, unmount, reboot,
      stop/restart de serviço…) exigem `confirm`. Auditoria em `api_audit_log` (`kind=pbs_action`).
- [x] **Leitura genérica** `GET /api/v1/pbs/connections/{id}/read?path=…` + catálogo (`/pbs/reads`) e
      explorador na UI; downloads binários, consoles e o protocolo de backup são recusados.
- [x] **RBAC** (migration 042): `pbs.connections.*` e `pbs.<área>.read|write|delete|execute` com
      áreas `datastore`, `tape`, `access`, `config`, `node`. admin: tudo; operator: leituras (exceto
      `access`) + datastore/tape write/execute + teste de conexão; viewer: leituras (exceto `access`).
- [x] **UI** "Backup Server" (`features/pbs`): conexões (CRUD, teste, fingerprint), datastores
      (uso, GC, verificação, poda, namespaces, grupos, snapshots com proteção/notas/exclusão), jobs
      (sync/verify/prune/fita + "executar agora", remotos), tarefas (log, parar), todas as ações por grupo
      e explorador da API. Os componentes de ação compartilhados aceitam `target.service`.
- [x] **Testes**: registry atualizado vs. gerador; cada endpoint coberto exatamente uma vez; segredos
      e destrutivas; permissões existem na migration; motor (RBAC, confirm, redação, UPID); clients com
      `httptest` TLS (header PBSAPIToken, fingerprint certo/errado, bloqueio de escrita, WaitTask).

Fora de propósito (31):
- `/backup`, `/backup/_upgrade_/*` (15) e `/reader`, `/reader/_upgrade_/*` (5): protocolo de backup/leitura
  do cliente via upgrade HTTP/2, não é REST.
- `POST/DELETE /access/ticket`, `POST /access/vncticket`, `POST /access/openid/{auth-url,login}`: logins por
  ticket/navegador; o Astronomican usa API token.
- `POST /nodes/{node}/termproxy`, `GET /nodes/{node}/vncwebsocket`: console interativo.
- `POST /admin/datastore/{store}/upload-backup-log`: upload de corpo binário.
- `GET /admin/datastore/{store}/{download,download-decoded,pxar-file-download}`: downloads binários.

Pendências PBS:
- [ ] Tools `list_*`/`get_*` do PBS no MCP read-only (o `ReadClient` já é só-leitura; falta conexão MCP dedicada).
- [ ] Download de arquivos de backup (pxar/blob) pela UI.

---

## 0. Princípios de arquitetura

1. **Dois clients fisicamente separados**, nunca misturados:
   - `proxmox/client.go` → `ReadClient` (só `GET`) — já existe.
   - `proxmox/write_client.go` → `WriteClient` (`POST/PUT/DELETE`, via `go-proxmox`) — novo.
   O MCP read-only linka só o `ReadClient`; o `WriteClient` nem é importado no binário do MCP.
2. **Toda ação é task-aware:** operações do PVE retornam um UPID; padronizar
   "dispara → acompanha `/nodes/{node}/tasks/{upid}/status` → resolve". Já há
   `GetNodeTaskStatus`; extrair um helper `WaitTask(ctx, node, upid)`.
3. **Segue o padrão de módulo existente:** `dto / handler / service / repository`
   + `RegisterRoutes(chi.Router)`.
4. **RBAC por `resource.action`** (`read/write/delete/execute`). Toda fase adiciona
   permissions via migration e as atribui a `operator` (write) e `viewer` (novos `read`).
5. **Seguro por padrão:** HTTPS obrigatório ponta a ponta, autenticação por token
   sobre TLS, CSRF em toda rota mutante (ver seção "Hardening").

---

## PARTE 1 — Cobertura total da API

### Fase 0 — Fundação (1 PR)
- [x] Extrair interface `ReadClient` a partir do `client.go` atual.
- [x] Criar `WriteClient` isolado embrulhando `go-proxmox`.
- [x] Helper `WaitTask(ctx, node, upid)` + parsing padrão de UPID.
- [x] Migration base de RBAC com os novos eixos de ação (abaixo, por fase).

### Fase 1 — QEMU VM lifecycle (maior gap / maior valor)
`/nodes/{node}/qemu/{vmid}`:
- [x] Power: `status/start`, `status/stop`, `status/shutdown`, `status/reboot`,
      `status/reset`, `status/suspend`, `status/resume`
- [x] `PUT config` (CPU/RAM/disco/rede), `clone`, `migrate`, `template`,
      `resize`, `move_disk`, `unlink`
- [x] Snapshots: `GET/POST /snapshot`, `POST /snapshot/{name}/rollback`,
      `DELETE /snapshot/{name}`
- [x] `agent/*` (exec, ping, fsfreeze), `sendkey`
- [x] RBAC: `vms.read|write|delete|execute`

### Fase 2 — LXC (hoje só listagem)
`/nodes/{node}/lxc/{vmid}` — espelhar a Fase 1:
- [x] create / clone / `PUT config` / resize / snapshot / migrate / power / `DELETE`
- [x] RBAC: `containers.read|write|delete|execute`

### Fase 3 — Storage & Backup (vzdump)
- [x] `/nodes/{node}/storage/{storage}/content` (download por URL / alocar / editar / delete; upload local pendente)
- [x] `/nodes/{node}/vzdump` (disparar backup) + restore
- [x] `/cluster/backup` (CRUD de jobs), `/cluster/backup-info`
- [x] RBAC: `storage.read|write|delete`, `backup.read|write|execute`

### Fase 4 — Cluster-level write
- [x] Firewall: `POST/PUT/DELETE` em `/cluster/firewall/{rules,groups,aliases,ipset}`
      e nos níveis nó/VM
- [x] HA: CRUD em `/cluster/ha/resources` e `/cluster/ha/groups`
- [x] SDN: `/cluster/sdn/*` + `PUT /cluster/sdn` (apply/reload)
- [x] Ceph: osd/mon/pool, `/nodes/{node}/ceph/*`
- [x] Replication, ACME, `/cluster/bulk-action` (start/stop em massa)
- [x] RBAC: `cluster-fw.*`, `ha.*`, `sdn.*`, `ceph.*`

### Fase 5 — Nó + leitura residual ("ver tudo")
- [x] GETs restantes: `certificates`, `subscription`, `report`, `aplinfo`,
      `capabilities`, `ceph` (nó), `sdn` (nó), `replication`, `wakeonlan`, `/version`
- [x] Espelho read-only de `/access` (users/roles/ACL do PVE) — útil p/ o MCP auditar

### Transversais por fase
- [x] Frontend: nova aba em `features/proxmox/components/tabs` (padrão já existe)
- [x] Testes: `httptest` com fixtures do PVE (seguir `client_test.go`/`service_test.go`)
- [x] Toda ação task-aware (retorna UPID + acompanhamento)

---

## PARTE 2 — MCP nativo read-only (transporte: HTTP remoto)

### Localização
- Novo binário `backend/cmd/mcp/main.go`, mesmo módulo Go.
- Reutiliza `proxmox.ReadClient` e as connections (criptografadas) do Postgres.
- Lib: SDK oficial `github.com/modelcontextprotocol/go-sdk`.
- Transporte: **Streamable HTTP** (remoto), atrás de bearer token sobre HTTPS.

### As 6 travas (defense-in-depth)
1. **Estrutural:** o binário MCP só instancia o `ReadClient`. `WriteClient` e
   `cloudinit` **não são linkados**. Sem caminho de código para escrever.
2. **Guard de método:** `RoundTripper` que **aborta toda requisição ≠ `GET`/`HEAD`**
   antes de ir à rede (captura regressões futuras).
3. **Token PVE read-only (lock do lado do Proxmox):** connection do MCP usa API
   token com role **`PVEAuditor`** + privilege separation. Mesmo com bug, o PVE
   recusa escrita. Independe do nosso código.
4. **Allowlist de tools:** só `get_*` / `list_*` registradas. Nenhuma tool mutante
   existe no registro (`list_clusters`, `list_nodes`, `get_node_status`, `list_vms`,
   `get_vm_config`, `list_storage`, `get_cluster_resources`, `get_tasks`, `get_rrddata`, …).
5. **RBAC Astronomican:** MCP autentica como identidade dedicada mapeada a role `viewer`
   (nova permission `mcp.read`). Sem token válido → sem resposta.
6. **Sem superfície perigosa + auditoria:** nenhuma tool de SSH/terminal/filesystem.
   Todo call de tool é logado (quem, tool, connection, timestamp).

### Flags
- `MCP_READONLY=true` como default hard-coded; se alguém tentar habilitar escrita,
  o binário **se recusa a iniciar** (não há `WriteClient` para injetar).

### Entregue
22 tools (`list_connections`, `get_vm_config`, `list_cluster_resources`,
`get_node_rrddata`, … e `proxmox_get` genérico com validação de path), tokens
`pxh_mcp_` via CLI (`mcp token create|list|revoke`), credencial PVE dedicada por
conexão (`mcp connection enable|disable`), checagem de privilégios `*.Audit` no
PVE, auditoria em `mcp_audit_log`, rate limit por token.

Pendências do MCP:
- [x] UI no frontend para emitir/revogar tokens e habilitar conexões.
- [x] Tela de auditoria (`mcp_audit_log`).

---

## HARDENING (transversal — backend + frontend + MCP)

### HTTPS / token sempre
- [x] **TLS obrigatório** em todo canal: API (`:8910`), frontend (`:5173`) e MCP HTTP.
      Sem fallback para HTTP em produção (`APP_ENV=production` → redireciona/recusa HTTP).
- [x] **HSTS** (`Strict-Transport-Security`) no backend e no frontend.
- [x] **Autenticação por token sempre sobre HTTPS**:
  - Backend/Frontend (usuário): cookies `access_token`/`refresh_token` já `HttpOnly;
    Secure; SameSite`; garantir `Secure` **sempre** (não só em prod) quando houver TLS.
  - MCP remoto: **bearer token** obrigatório, só aceito sobre TLS; rejeitar
    requisição sem TLS ou sem token. Tokens com expiração + rotação + revogação.
- [x] Nunca logar tokens; mascarar em logs/erros.

### CSRF
- [x] **CSRF token em todas as rotas mutantes** (`POST/PUT/DELETE/PATCH`) do backend
      que usam cookie de sessão.
- [x] Padrão **double-submit cookie**: cookie `csrf_token` (não-HttpOnly, `Secure`,
      `SameSite=Strict`) + header `X-CSRF-Token` que o frontend reenvia; backend
      compara em middleware chi.
- [x] Manter `SameSite=Lax`/`Strict` nos cookies de auth como defesa adicional.
- [x] **Validação de `Origin`/`Referer`** nas rotas mutantes (allowlist = `DOMAIN`).
- [x] Endpoint `GET /api/v1/auth/csrf` para o frontend obter/renovar o token.
- [x] Frontend: interceptor no client HTTP (`shared/services/api.js`) que injeta
      `X-CSRF-Token` automaticamente em toda chamada mutante.
- [x] MCP HTTP: como usa **bearer token em header** (não cookie), não é alvo de CSRF;
      ainda assim validar `Origin` e exigir TLS.

### Checklist de segurança geral
- [x] CORS restrito à origem do `DOMAIN` (já parcialmente feito em `router.go`).
- [x] Rate limiting em `/auth/login` (MCP: por token).
- [ ] Headers de segurança (CSP, `X-Content-Type-Options`, `X-Frame-Options`/frame-ancestors)
      revisados em `security/http_headers.go`.
- [x] Auditoria de ações mutantes da API (`api_audit_log`; MCP em `mcp_audit_log`).

---

## Ordem de execução acordada
1. **Este `PLAN.md`** (checklist por fase). ← agora
2. Definir ordem das fases da Parte 1.
3. MCP read-only (HTTP remoto) — pode sair em paralelo, baixo risco.
4. Hardening (CSRF + HTTPS/token) entra como PR transversal cedo, pois afeta todas as rotas novas.

---

## PRÓXIMA FASE — MicroVMs Firecracker via agent (fora do escopo atual)

> Registrado em 2026-11-18. Depende do agent do nó (gRPC/mTLS) estar em produção.
> O Proxmox VE **não** suporta Firecracker: as microVMs rodam no host (Debian + KVM)
> por fora do PVE, gerenciadas pelo agent do Astronomican.

### Motivação
- MicroVMs com boot de ~125 ms e poucos MB de overhead, com isolamento de VM (KVM)
  e densidade parecida com a de containers.

### Escopo previsto
- [ ] Novo tipo de job no agent: `firecracker.create|start|stop|delete|list`, via
      API REST do Firecracker em socket unix por microVM e com o `jailer` (chroot +
      cgroups + usuário sem privilégio por microVM).
- [ ] Imagens: kernel (`vmlinux`) + rootfs (ext4) versionados no cache do agent,
      com checksum; conversão opcional a partir de imagem OCI.
- [ ] Rede: tap por microVM ligado a uma bridge dedicada (sem colidir com `vmbr*` do PVE),
      IP via DHCP local ou estático; firewall com nftables gerido pelo agent.
- [ ] **Reserva de recursos**: o PVE não enxerga as microVMs. O agent precisa reservar
      CPU/RAM (cgroup slice dedicado) e o Astronomican precisa descontar do que oferece para VMs/LXC
      daquele nó, para não haver overcommit escondido.
- [ ] Persistência/estado no Postgres (tabela `microvms`), RBAC `microvms.read|write|delete|execute`,
      auditoria igual ao motor de ações.
- [ ] Frontend: aba "MicroVMs" (lista, criar em lote, logs/console serial).

### Limitações conhecidas (aceitas)
- Sem backup (vzdump/PBS), HA, migração ao vivo ou firewall do PVE para microVMs.
- Snapshots só via snapshot nativo do Firecracker (memória + disco), gerido pelo agent.
- Alternativa mais isolada: rodar Firecracker dentro de uma VM PVE com nested virtualization
  (perde parte do ganho de desempenho, mas não toca o host).

---

## Agente dos nós (astronomican-agent) — 2026-11-18

Binário instalado em cada nó Proxmox que assume **imagens** e **deploy de VMs**
do cloud-init (antes: SSH como root no nó / API a partir do backend).

Decisões:
- **O agente disca para o Astronomican**; nenhuma porta de entrada no nó.
- **gRPC bidirecional sobre mTLS (TLS 1.3)**: o agente abre `AgentService.Connect`,
  o servidor empurra `JobRequest`s, o agente devolve `JobUpdate`/`JobLog`/`JobResult`.
  Heartbeat (15 s; stream mudo por 3 intervalos é fechado) e reconexão com backoff
  exponencial + jitter (1 s → 60 s).
- Protocolo em `backend/proto/agent/v1/agent.proto`; código gerado commitado,
  `make proto` (buf v1.47.2, protoc-gen-go v1.36.12, protoc-gen-go-grpc v1.6.2 fixados).

Entregue:
- [x] **PKI interna** (`modules/agents/pki.go`): CA ECDSA P-256 (10 anos) na tabela
      `agent_ca`, chave criptografada com `security.Encryption`. O certificado do gateway
      também é emitido por ela (reemitido em memória perto do fim), então o fingerprint
      da CA cobre o servidor.
- [x] **Inscrição**: token de uso único (`pxa_…`, só o SHA-256 é guardado, 60 min padrão,
      máx. 24 h) ligado a um nó. `astronomican-agent enroll` gera a chave no nó, manda o CSR,
      fixa a CA pelo fingerprint (sem TOFU) e recebe um certificado de cliente com o ID do
      agente no SAN URI `urn:astronomican:agent:<uuid>`. Re-inscrever um nó revoga o agente anterior.
- [x] **Rotação**: `AgentService.Renew` (autenticado pelo certificado atual) a 1/3 do fim
      da validade (`AGENT_CERT_TTL_DAYS`, 30); o serial anterior segue válido até expirar.
- [x] **Token por agente** (migration **045**): na inscrição o servidor gera `psa_…` (256 bits),
      devolve uma vez e guarda só HMAC-SHA256 (chave derivada da `ENCRYPTION_KEY`). Toda chamada
      `AgentService` exige certificado **e** token do mesmo agente (metadado `authorization: Bearer`,
      per-RPC credentials que exigem TLS), comparação em tempo constante; falha → `Unauthenticated`
      genérico + auditoria `agent.auth.denied`. No nó: `agent_token_file` (0600, recusado se legível
      por grupo/outros), relido a cada reconexão. Rotação pela UI/API com carência
      (`AGENT_TOKEN_GRACE_MINUTES`, 15) e entrega opcional pelo stream com confirmação (`RotateToken` /
      `TokenAck`; token antigo mantido até a confirmação, no máximo 24 h). Revogar invalida o token.
- [x] **Revogação** pela UI: o stream é derrubado na hora (`Disconnect`), toda chamada
      seguinte é recusada (`PermissionDenied`), e o watchdog do stream revalida no banco.
- [x] **Módulo `agents`** (dto/handler/service/repository + gateway gRPC em `AGENT_GRPC_PORT`=8911),
      migration **044** (`agent_ca`, `agents`, `agent_enrollment_tokens`, `agent_jobs`,
      `cloudinit_templates.checksum`), RBAC `agents.read|write|delete` (só admin, como na 041),
      auditoria de inscrição, renovação e de todo job despachado (`api_audit_log`, kind `agent`,
      parâmetros sem senha).
- [x] **Binário** `backend/cmd/agent` (`enroll`, `run`, `version`), estático (CGO_ENABLED=0),
      `make agent` → `dist/agent/`; a imagem da API serve binário + `install.sh` em
      `/api/v1/agent-dist/` e a UI mostra os SHA-256 no comando de instalação.
      `deploy/agent/`: `install.sh`, unit systemd, `config.example.json`.
- [x] **No nó**: API local `https://127.0.0.1:8006` com token próprio (`astronomican-agent@pve`,
      verificado contra `/etc/pve/pve-root-ca.pem`) e `qm importdisk` (argv, nunca shell) para
      importar imagens. Todo campo vindo do servidor é validado (VMID, storage, bridge, pool,
      volume, nome, usuário/IP/chaves do cloud-init, URL só http/https, checksum, arquivos
      confinados ao cache, inclusive contra symlink). Tipo de job desconhecido é recusado.
- [x] **Integração com cloud-init** via `cloudinit.NodeExecutor` (`agentExecutor` | `directExecutor`):
      nó com agente online e não revogado → agente; senão o caminho antigo (API + SSH).
      O progresso do agente vai para os registros de `jobs`/deployments/templates de sempre.
      `GET /cloudinit/executor` diz à UI qual caminho será usado.
- [x] **UI** `features/agents` (item "Agents" na barra lateral, `agents.read`): agentes (versão, online, último contato, validade do
      certificado, estado do token: criado/rotacionado, carência, entrega pendente; "Rotacionar token"),
      tokens de inscrição com o comando exato de instalação (fingerprint da CA + SHA-256 do binário e do
      `install.sh`), revogação com confirmação, jobs recentes, cache de imagens por agente. No cloud-init,
      selo "via agente" / "via SSH" nos formulários de deploy e template e campo de checksum no template.
- [x] **Testes**: round trip do proto; inscrição (válida, expirada, reusada, fingerprint errado);
      mTLS (CA desconhecida, agente desconhecido, sem certificado, revogado → desconectado e
      recusado); renovação; validação do agente; fluxo de deploy/template contra PVE falso;
      escolha agente × SSH no cloud-init. O binário do MCP não linka o módulo.

Pendências / só verificáveis em um nó real:
- [ ] Rodar o `install.sh` e um deploy/template de ponta a ponta num PVE 8 real
      (`qm importdisk`, `import-from` com token, privilégios do `PVEAdmin`, SANs do `pve-ssl.pem`).
- [ ] Jobs em andamento quando o stream cai são dados como falhos no servidor (o agente
      termina o trabalho, mas o resultado se perde); retomar jobs após reconexão.
- [ ] Binário só linux/amd64; sem auto-update do agente.
- [ ] O gateway não verifica hostname (a CA fixada e privada só emite o certificado dele).
- [ ] Hub de streams é por processo (várias réplicas da API precisariam de roteamento).
- [ ] Agentes inscritos antes da 045 não têm token e precisam ser reinscritos.
- [ ] Um agente revogado ainda recebe "agent revoked" (não o erro genérico) quando apresenta o
      certificado válido dele, para parar de tentar; demais falhas não dizem qual parte falhou.
