import React, { useEffect, useState } from 'react';
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom';
import { ArrowLeft, Check, Link2, MoveRight, Play, Power, Pause, ShieldCheck, Search } from 'lucide-react';
import { EmptyState } from '../../../shared/components/ui';
import { proxmoxService } from '../services/proxmoxService';
import { getConnectionRouteKey, resolveConnectionByKey } from '../utils/connectionRoutes';
import { useActionCatalog } from '../../../shared/hooks/useActionCatalog';
import { pveService } from '../../../shared/services/pveService';
import ActionButton from '../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../shared/components/actions/ResourceTable';
import { AccessSection, CephClusterSection, DatacenterSection, HAControls, PoolsSection, SDNExtraSection } from './ClusterExtraSections';
import '../../../shared/components/actions/actions.css';

const SECTIONS = [
  { id: 'backup', label: 'Backup' },
  { id: 'storage', label: 'Storage' },
  { id: 'ha', label: 'Alta disponibilidade' },
  { id: 'firewall', label: 'Firewall' },
  { id: 'sdn', label: 'SDN' },
  { id: 'replication', label: 'Replicação' },
  { id: 'acme', label: 'ACME' },
  { id: 'ceph', label: 'Ceph' },
  { id: 'pools', label: 'Pools' },
  { id: 'access', label: 'Acesso (PVE)' },
  { id: 'datacenter', label: 'Datacenter' },
  { id: 'bulk', label: 'Ações em massa' },
  { id: 'explorer', label: 'Explorador da API' },
];

const ts = (v) => (v ? new Date(v * 1000).toLocaleString() : '-');

function BackupSection({ catalog, target }) {
  return (
    <>
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/backup" title="Jobs de backup agendados"
        rowKey={(j) => j.id}
        columns={[
          { key: 'id', label: 'ID' },
          { key: 'enabled', label: 'Ativo', render: (j) => (j.enabled === 0 ? 'não' : 'sim') },
          { key: 'schedule', label: 'Agenda' },
          { key: 'storage', label: 'Storage' },
          { key: 'vmid', label: 'Convidados', render: (j) => j.vmid || (j.all ? 'todos' : '-') },
          { key: 'mode', label: 'Modo' },
          { key: 'next-run', label: 'Próxima execução', render: (j) => ts(j['next-run']) },
          { key: 'comment', label: 'Comentário' },
        ]}
        create={{ action: 'backup.job.create', initialParams: { schedule: 'sun 01:00', storage: '', mode: 'snapshot', compress: 'zstd', all: 1, enabled: 1 }, label: 'Novo job' }}
        update={{ action: 'backup.job.update', path: (j) => ({ id: j.id }), initialParams: (j) => ({ schedule: j.schedule, storage: j.storage }) }}
        remove={{ action: 'backup.job.delete', path: (j) => ({ id: j.id }), confirmText: (j) => j.id }}
        emptyText="Nenhum job de backup."
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/backup-info/not-backed-up" title="Convidados sem backup agendado"
        rowKey={(g) => g.vmid}
        columns={[{ key: 'vmid', label: 'VMID' }, { key: 'name', label: 'Nome' }, { key: 'type', label: 'Tipo' }]}
        emptyText="Todos os convidados estão cobertos por algum job."
      />
    </>
  );
}

function StorageSection({ catalog, target }) {
  return (
    <ResourceTable
      catalog={catalog} target={target} readPath="/storage" title="Definições de storage do cluster"
      rowKey={(s) => s.storage}
      columns={[
        { key: 'storage', label: 'ID' },
        { key: 'type', label: 'Tipo' },
        { key: 'content', label: 'Conteúdo' },
        { key: 'nodes', label: 'Nós', render: (s) => s.nodes || 'todos' },
        { key: 'shared', label: 'Compartilhado', render: (s) => (s.shared ? 'sim' : 'não') },
        { key: 'disable', label: 'Desativado', render: (s) => (s.disable ? 'sim' : '-') },
      ]}
      create={{ action: 'storage.create', label: 'Novo storage' }}
      update={{ action: 'storage.update', path: (s) => ({ storage: s.storage }), initialParams: (s) => ({ content: s.content }) }}
      remove={{ action: 'storage.delete', path: (s) => ({ storage: s.storage }), confirmText: (s) => s.storage }}
    />
  );
}

function HASection({ catalog, target }) {
  return (
    <>
      <HAControls catalog={catalog} target={target} />
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/ha/status/current" title="Estado do HA"
        rowKey={(s) => s.id}
        columns={[{ key: 'id', label: 'ID' }, { key: 'type', label: 'Tipo' }, { key: 'node', label: 'Nó' }, { key: 'status', label: 'Status' }]}
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/ha/resources" title="Recursos HA"
        rowKey={(r) => r.sid}
        columns={[
          { key: 'sid', label: 'Recurso' },
          { key: 'state', label: 'Estado desejado' },
          { key: 'group', label: 'Grupo' },
          { key: 'max_restart', label: 'Max restart' },
          { key: 'max_relocate', label: 'Max relocate' },
          { key: 'comment', label: 'Comentário' },
        ]}
        create={{ action: 'ha.resource.create', initialParams: { state: 'started' }, label: 'Adicionar recurso' }}
        update={{ action: 'ha.resource.update', path: (r) => ({ sid: r.sid }), initialParams: (r) => ({ state: r.state }) }}
        remove={{ action: 'ha.resource.delete', path: (r) => ({ sid: r.sid }), confirmText: (r) => r.sid }}
        rowActions={(r, reload) => (
          <>
            <ActionButton catalog={catalog} target={target} actionKey="ha.resource.migrate" path={{ sid: r.sid }} icon={MoveRight} label={null} onDone={reload} />
            <ActionButton catalog={catalog} target={target} actionKey="ha.resource.relocate" path={{ sid: r.sid }} label="relocate" onDone={reload} />
          </>
        )}
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/ha/groups" title="Grupos HA (PVE 8)"
        rowKey={(g) => g.group}
        columns={[{ key: 'group', label: 'Grupo' }, { key: 'nodes', label: 'Nós' }, { key: 'restricted', label: 'Restrito' }, { key: 'nofailback', label: 'Sem failback' }]}
        create={{ action: 'ha.group.create', label: 'Novo grupo' }}
        update={{ action: 'ha.group.update', path: (g) => ({ group: g.group }), initialParams: (g) => ({ nodes: g.nodes }) }}
        remove={{ action: 'ha.group.delete', path: (g) => ({ group: g.group }), confirmText: (g) => g.group }}
        emptyText="Sem grupos (no PVE 9 os grupos foram substituídos por regras)."
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/ha/rules" title="Regras HA (PVE 9)"
        rowKey={(r) => r.rule}
        columns={[{ key: 'rule', label: 'Regra' }, { key: 'type', label: 'Tipo' }, { key: 'resources', label: 'Recursos' }, { key: 'nodes', label: 'Nós' }]}
        create={{ action: 'ha.rule.create', label: 'Nova regra' }}
        update={{ action: 'ha.rule.update', path: (r) => ({ id: r.rule }) }}
        remove={{ action: 'ha.rule.delete', path: (r) => ({ id: r.rule }), confirmText: (r) => r.rule }}
        emptyText="Sem regras."
      />
    </>
  );
}

const fwRuleColumns = [
  { key: 'pos', label: '#' },
  { key: 'type', label: 'Direção' },
  { key: 'action', label: 'Ação' },
  { key: 'macro', label: 'Macro' },
  { key: 'proto', label: 'Proto' },
  { key: 'source', label: 'Origem' },
  { key: 'dest', label: 'Destino' },
  { key: 'dport', label: 'Porta' },
  { key: 'enable', label: 'Ativa', render: (r) => (r.enable ? 'sim' : 'não') },
  { key: 'comment', label: 'Comentário' },
];

function FirewallSection({ catalog, target }) {
  const [group, setGroup] = useState('');
  const [ipset, setIpset] = useState('');
  return (
    <>
      <div className="px-action-bar">
        <ActionButton catalog={catalog} target={target} actionKey="firewall.cluster.options.update" icon={ShieldCheck} />
      </div>
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/firewall/rules" title="Regras do datacenter"
        rowKey={(r) => r.pos} columns={fwRuleColumns}
        create={{ action: 'firewall.cluster.rule.create', initialParams: { type: 'in', action: 'ACCEPT', enable: 1 }, label: 'Nova regra' }}
        update={{ action: 'firewall.cluster.rule.update', path: (r) => ({ pos: r.pos }) }}
        remove={{ action: 'firewall.cluster.rule.delete', path: (r) => ({ pos: r.pos }) }}
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/firewall/groups" title="Grupos de segurança"
        rowKey={(g) => g.group}
        columns={[{ key: 'group', label: 'Grupo' }, { key: 'comment', label: 'Comentário' }]}
        create={{ action: 'firewall.cluster.group.create', label: 'Novo grupo' }}
        remove={{ action: 'firewall.cluster.group.delete', path: (g) => ({ group: g.group }), confirmText: (g) => g.group }}
        rowActions={(g) => (
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => setGroup(g.group)}>regras</button>
        )}
      />
      {group && (
        <ResourceTable
          catalog={catalog} target={target} readPath={`/cluster/firewall/groups/${group}`} title={`Regras do grupo ${group}`}
          rowKey={(r) => r.pos} columns={fwRuleColumns}
          create={{ action: 'firewall.cluster.group.rule.create', path: { group }, initialParams: { type: 'in', action: 'ACCEPT', enable: 1 }, label: 'Nova regra' }}
          update={{ action: 'firewall.cluster.group.rule.update', path: (r) => ({ group, pos: r.pos }) }}
          remove={{ action: 'firewall.cluster.group.rule.delete', path: (r) => ({ group, pos: r.pos }) }}
        />
      )}
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/firewall/aliases" title="Aliases"
        rowKey={(a) => a.name}
        columns={[{ key: 'name', label: 'Nome' }, { key: 'cidr', label: 'CIDR' }, { key: 'comment', label: 'Comentário' }]}
        create={{ action: 'firewall.cluster.alias.create', label: 'Novo alias' }}
        update={{ action: 'firewall.cluster.alias.update', path: (a) => ({ name: a.name }), initialParams: (a) => ({ cidr: a.cidr, comment: a.comment }) }}
        remove={{ action: 'firewall.cluster.alias.delete', path: (a) => ({ name: a.name }) }}
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/firewall/ipset" title="IPSets"
        rowKey={(s) => s.name}
        columns={[{ key: 'name', label: 'Nome' }, { key: 'comment', label: 'Comentário' }]}
        create={{ action: 'firewall.cluster.ipset.create', label: 'Novo IPSet' }}
        remove={{ action: 'firewall.cluster.ipset.delete', path: (s) => ({ name: s.name }), confirmText: (s) => s.name }}
        rowActions={(s) => (
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => setIpset(s.name)}>entradas</button>
        )}
      />
      {ipset && (
        <ResourceTable
          catalog={catalog} target={target} readPath={`/cluster/firewall/ipset/${ipset}`} title={`Entradas de ${ipset}`}
          rowKey={(e) => e.cidr}
          columns={[{ key: 'cidr', label: 'CIDR' }, { key: 'nomatch', label: 'Nomatch' }, { key: 'comment', label: 'Comentário' }]}
          create={{ action: 'firewall.cluster.ipset.entry.add', path: { name: ipset }, label: 'Adicionar' }}
          update={{ action: 'firewall.cluster.ipset.entry.update', path: (e) => ({ name: ipset, cidr: e.cidr }), initialParams: (e) => ({ comment: e.comment }) }}
          remove={{ action: 'firewall.cluster.ipset.entry.delete', path: (e) => ({ name: ipset, cidr: e.cidr }) }}
        />
      )}
    </>
  );
}

function SDNSection({ catalog, target }) {
  const [vnet, setVnet] = useState('');
  return (
    <>
      <div className="px-action-bar">
        <ActionButton catalog={catalog} target={target} actionKey="sdn.apply" icon={Check} className="btn btn-primary btn-sm" />
      </div>
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/sdn/zones" title="Zonas"
        rowKey={(z) => z.zone}
        columns={[{ key: 'zone', label: 'Zona' }, { key: 'type', label: 'Tipo' }, { key: 'nodes', label: 'Nós' }, { key: 'pending', label: 'Pendente', render: (z) => (z.pending ? 'sim' : '-') }]}
        create={{ action: 'sdn.zone.create', label: 'Nova zona' }}
        update={{ action: 'sdn.zone.update', path: (z) => ({ zone: z.zone }) }}
        remove={{ action: 'sdn.zone.delete', path: (z) => ({ zone: z.zone }), confirmText: (z) => z.zone }}
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/sdn/vnets" title="VNets"
        rowKey={(v) => v.vnet}
        columns={[{ key: 'vnet', label: 'VNet' }, { key: 'zone', label: 'Zona' }, { key: 'tag', label: 'Tag' }, { key: 'alias', label: 'Alias' }]}
        create={{ action: 'sdn.vnet.create', label: 'Nova VNet' }}
        update={{ action: 'sdn.vnet.update', path: (v) => ({ vnet: v.vnet }) }}
        remove={{ action: 'sdn.vnet.delete', path: (v) => ({ vnet: v.vnet }), confirmText: (v) => v.vnet }}
        rowActions={(v) => (
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => setVnet(v.vnet)}>sub-redes</button>
        )}
      />
      {vnet && (
        <ResourceTable
          catalog={catalog} target={target} readPath={`/cluster/sdn/vnets/${vnet}/subnets`} title={`Sub-redes de ${vnet}`}
          rowKey={(s) => s.subnet}
          columns={[{ key: 'subnet', label: 'Sub-rede' }, { key: 'cidr', label: 'CIDR' }, { key: 'gateway', label: 'Gateway' }, { key: 'snat', label: 'SNAT' }]}
          create={{ action: 'sdn.subnet.create', path: { vnet }, label: 'Nova sub-rede' }}
          update={{ action: 'sdn.subnet.update', path: (s) => ({ vnet, subnet: s.subnet }) }}
          remove={{ action: 'sdn.subnet.delete', path: (s) => ({ vnet, subnet: s.subnet }), confirmText: (s) => s.subnet }}
        />
      )}
      <SDNExtraSection catalog={catalog} target={target} />
    </>
  );
}

function ReplicationSection({ catalog, target }) {
  return (
    <ResourceTable
      catalog={catalog} target={target} readPath="/cluster/replication" title="Jobs de replicação"
      rowKey={(j) => j.id}
      columns={[
        { key: 'id', label: 'Job' },
        { key: 'guest', label: 'Convidado' },
        { key: 'target', label: 'Destino' },
        { key: 'schedule', label: 'Agenda' },
        { key: 'rate', label: 'Limite (MB/s)' },
        { key: 'disable', label: 'Desativado', render: (j) => (j.disable ? 'sim' : '-') },
        { key: 'comment', label: 'Comentário' },
      ]}
      create={{ action: 'replication.create', initialParams: { schedule: '*/15' }, label: 'Novo job' }}
      update={{ action: 'replication.update', path: (j) => ({ id: j.id }), initialParams: (j) => ({ schedule: j.schedule }) }}
      remove={{ action: 'replication.delete', path: (j) => ({ id: j.id }), confirmText: (j) => j.id }}
      emptyText="Nenhum job de replicação."
    />
  );
}

function ACMESection({ catalog, target }) {
  return (
    <>
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/acme/account" title="Contas ACME"
        rowKey={(a) => a.name}
        columns={[{ key: 'name', label: 'Conta' }]}
        create={{ action: 'acme.account.create', initialParams: { directory: 'https://acme-v02.api.letsencrypt.org/directory' }, label: 'Registrar conta' }}
        update={{ action: 'acme.account.update', path: (a) => ({ name: a.name }) }}
        remove={{ action: 'acme.account.delete', path: (a) => ({ name: a.name }), confirmText: (a) => a.name }}
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/cluster/acme/plugins" title="Plugins de desafio"
        rowKey={(p) => p.plugin}
        columns={[{ key: 'plugin', label: 'Plugin' }, { key: 'type', label: 'Tipo' }, { key: 'api', label: 'API DNS' }]}
        create={{ action: 'acme.plugin.create', label: 'Novo plugin' }}
        update={{ action: 'acme.plugin.update', path: (p) => ({ id: p.plugin }) }}
        remove={{ action: 'acme.plugin.delete', path: (p) => ({ id: p.plugin }), confirmText: (p) => p.plugin }}
      />
    </>
  );
}

function BulkSection({ catalog, target }) {
  return (
    <div className="card">
      <p className="text-muted text-sm">Ações em lote no cluster (PVE 9). Informe os VMIDs separados por vírgula, ou deixe vazio para todos.</p>
      <div className="px-action-bar">
        <ActionButton catalog={catalog} target={target} actionKey="bulk.guest.start" icon={Play} />
        <ActionButton catalog={catalog} target={target} actionKey="bulk.guest.shutdown" icon={Power} />
        <ActionButton catalog={catalog} target={target} actionKey="bulk.guest.suspend" icon={Pause} />
        <ActionButton catalog={catalog} target={target} actionKey="bulk.guest.migrate" icon={MoveRight} />
      </div>
    </div>
  );
}

// Fase 5: read any GET path, browsing index endpoints by their children.
function ExplorerSection({ target }) {
  const [path, setPath] = useState('/');
  const [input, setInput] = useState('/');
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const load = async (p) => {
    setLoading(true);
    setError('');
    try {
      setData(await pveService.readConnection(target.id, p));
      setPath(p);
      setInput(p);
    } catch (err) {
      setError(err.message);
      setData(null);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load('/');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target.id]);

  const children = Array.isArray(data)
    ? data.map((d) => d && (d.subdir || d.name || d.node || d.storage || d.vmid || d.id)).filter((x) => x !== undefined && x !== null)
    : [];
  const crumbs = path.split('/').filter(Boolean);

  return (
    <div className="card">
      <form className="px-explorer-path" onSubmit={(e) => { e.preventDefault(); load(input.startsWith('/') ? input : `/${input}`); }}>
        <input className="form-input" value={input} onChange={(e) => setInput(e.target.value)} />
        <button type="submit" className="btn btn-primary btn-sm"><Search size={14} /> GET</button>
      </form>
      <div className="px-explorer-crumbs">
        <button type="button" onClick={() => load('/')}>/</button>
        {crumbs.map((c, i) => (
          <React.Fragment key={i}>
            <button type="button" onClick={() => load(`/${crumbs.slice(0, i + 1).join('/')}`)}>{c}</button>
            {i < crumbs.length - 1 && <span>/</span>}
          </React.Fragment>
        ))}
      </div>
      <p className="text-muted text-sm">Somente leitura. Cada área exige a permissão de leitura correspondente.</p>
      {loading && <div className="loading"><div className="spinner"></div></div>}
      {error && <div className="error-message">{error}</div>}
      {!loading && children.length > 0 && (
        <div className="px-action-bar">
          {children.map((c) => (
            <button key={c} type="button" className="btn btn-secondary btn-sm" onClick={() => load(`${path === '/' ? '' : path}/${c}`)}>{String(c)}</button>
          ))}
        </div>
      )}
      {!loading && data !== null && <pre className="px-task__log" style={{ maxHeight: 480 }}>{JSON.stringify(data, null, 2)}</pre>}
    </div>
  );
}

// Last cluster opened here, so the sidebar entry returns to it.
const LAST_CLUSTER_KEY = 'astronomican.operations.lastCluster';

function readLastCluster() {
  try {
    return window.localStorage.getItem(LAST_CLUSTER_KEY) || '';
  } catch {
    return '';
  }
}

function rememberCluster(key) {
  try {
    window.localStorage.setItem(LAST_CLUSTER_KEY, key);
  } catch {
    // Storage unavailable: the page just asks again next time.
  }
}

function ClusterOperationsPage() {
  const { connectionKey, section } = useParams();
  const navigate = useNavigate();
  const catalog = useActionCatalog();
  const [connections, setConnections] = useState(null);
  const [error, setError] = useState('');

  useEffect(() => {
    proxmoxService
      .getConnections()
      .then((list) => setConnections(Array.isArray(list) ? list : []))
      .catch((err) => setError(err.message));
  }, []);

  const connection = connections && connectionKey ? resolveConnectionByKey(connections, connectionKey) : null;
  const routeKey = connection ? getConnectionRouteKey(connection) : connectionKey;

  useEffect(() => {
    if (connection) rememberCluster(getConnectionRouteKey(connection));
  }, [connection]);

  const active = SECTIONS.find((s) => s.id === section) || SECTIONS[0];

  if (error) return <div className="page"><div className="error-message">{error}</div></div>;
  if (!connections || catalog.loading) return <div className="page"><div className="loading"><div className="spinner"></div></div></div>;

  // Opened from the sidebar without a cluster: go to the only one, or to the
  // last one used; otherwise ask.
  if (!connectionKey) {
    const remembered = resolveConnectionByKey(connections, readLastCluster());
    const pick = connections.length === 1 ? connections[0] : remembered;
    if (pick) return <Navigate to={`/operations/${getConnectionRouteKey(pick)}`} replace />;
    return (
      <div className="page">
        <h1 className="page-title">Operações</h1>
        {connections.length === 0 ? (
          <EmptyState
            icon={Link2}
            title="Nenhum cluster cadastrado"
            description="Cadastre uma conexão Proxmox para gerenciar backup, storage, firewall, SDN e o restante do cluster."
            action={<Link to="/connections" className="btn btn-primary">Ir para Clusters</Link>}
          />
        ) : (
          <div className="card">
            <p className="text-muted text-sm">Escolha o cluster que você quer operar.</p>
            <div className="px-action-bar">
              {connections.map((c) => (
                <Link key={c.id} to={`/operations/${getConnectionRouteKey(c)}`} className="btn btn-secondary">
                  <Link2 size={14} /> {c.name}
                </Link>
              ))}
            </div>
          </div>
        )}
      </div>
    );
  }

  if (!connection) return <div className="page"><div className="error-message">Conexão não encontrada</div></div>;

  const target = { type: 'connection', id: connection.id };
  const props = { catalog, target };

  return (
    <div className="page">
      <div className="flex-between mb-3" style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
        <div>
          <Link to={`/connections/${routeKey}`} className="btn btn-secondary btn-sm"><ArrowLeft size={14} /> {connection.name}</Link>
          <h1 className="page-title mt-2">Operações do cluster</h1>
        </div>
        {connections.length > 1 && (
          <label style={{ marginLeft: 'auto', display: 'flex', alignItems: 'center', gap: 8 }}>
            <span className="text-muted text-sm">Cluster</span>
            <select
              className="form-input"
              value={routeKey}
              onChange={(e) => navigate(`/operations/${e.target.value}/${active.id}`)}
            >
              {connections.map((c) => (
                <option key={c.id} value={getConnectionRouteKey(c)}>{c.name}</option>
              ))}
            </select>
          </label>
        )}
      </div>
      <div className="px-section-tabs">
        {SECTIONS.map((s) => (
          <button key={s.id} type="button" className={`tab ${active.id === s.id ? 'active' : ''}`}
            onClick={() => navigate(`/operations/${routeKey}/${s.id}`)}>
            {s.label}
          </button>
        ))}
      </div>
      {active.id === 'backup' && <BackupSection {...props} />}
      {active.id === 'storage' && <StorageSection {...props} />}
      {active.id === 'ha' && <HASection {...props} />}
      {active.id === 'firewall' && <FirewallSection {...props} />}
      {active.id === 'sdn' && <SDNSection {...props} />}
      {active.id === 'replication' && <ReplicationSection {...props} />}
      {active.id === 'acme' && <ACMESection {...props} />}
      {active.id === 'ceph' && <CephClusterSection {...props} />}
      {active.id === 'pools' && <PoolsSection {...props} />}
      {active.id === 'access' && <AccessSection {...props} />}
      {active.id === 'datacenter' && <DatacenterSection {...props} />}
      {active.id === 'bulk' && <BulkSection {...props} />}
      {active.id === 'explorer' && <ExplorerSection {...props} />}
    </div>
  );
}

export default ClusterOperationsPage;
