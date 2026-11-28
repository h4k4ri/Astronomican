import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { Box, Play, Power, RotateCcw, Square, Camera, Trash2, RefreshCw, Search, ExternalLink, AlertTriangle } from 'lucide-react';
import ActionButton from '../../../shared/components/actions/ActionButton';
import { EmptyState, Loading, Section, UsageBar } from '../../../shared/components/ui';
import { formatBytes, formatUptime } from '../../../shared/utils/format';
import { getNodeRouteKey } from '../../proxmox/utils/nodeRoutes';
import { containersService } from '../services/containersService';

const tagList = (tags) => (tags ? String(tags).split(/[;,\s]+/).filter(Boolean) : []);

function RowActions({ catalog, ct, onChanged }) {
  if (!ct.nodeId) return <span className="text-muted text-xs" title="Nó não sincronizado no Astronomican">sem nó</span>;
  const target = { type: 'node', id: ct.nodeId, connectionId: ct.connectionId };
  const path = { vmid: ct.vmid };
  const running = ct.status === 'running';
  const common = { catalog, target, path, label: null, onDone: onChanged };
  const name = ct.name || String(ct.vmid);
  return (
    <div className="px-row-actions">
      {!running && <ActionButton {...common} actionKey="lxc.start" icon={Play} quick title="Ligar" />}
      {running && (
        <>
          <ActionButton {...common} actionKey="lxc.shutdown" icon={Power} quick title="Desligar" />
          <ActionButton {...common} actionKey="lxc.reboot" icon={RotateCcw} quick title="Reiniciar" />
          <ActionButton {...common} actionKey="lxc.stop" icon={Square} title="Desligar à força" />
        </>
      )}
      <ActionButton
        {...common}
        actionKey="lxc.snapshot.create"
        icon={Camera}
        title="Criar snapshot"
        initialParams={{ snapname: `snap_${new Date().toISOString().slice(0, 10).replace(/-/g, '')}` }}
      />
      <ActionButton
        {...common}
        actionKey="lxc.delete"
        icon={Trash2}
        title="Excluir container"
        confirmText={name}
        initialParams={{ purge: true }}
        description={running ? 'O container está ligado: desligue-o antes de excluir.' : 'Remove o container, seus discos e, com purge, também de jobs de backup, replicação e HA.'}
      />
      {ct.nodeRouteKey && (
        <Link className="btn btn-secondary btn-sm btn-icon" to={`/nodes/${ct.nodeRouteKey}/vms`} title="Abrir no nó (detalhes, console do nó)">
          <ExternalLink size={14} />
        </Link>
      )}
    </div>
  );
}

function ContainersList({ catalog, refreshKey }) {
  const [rows, setRows] = useState([]);
  const [failed, setFailed] = useState([]);
  const [loading, setLoading] = useState(true);
  const [connections, setConnections] = useState([]);
  const [connFilter, setConnFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [q, setQ] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const conns = await containersService.listConnections();
      setConnections(conns);
      const results = await Promise.allSettled(
        conns.map(async (c) => {
          const [cts, nodes] = await Promise.all([containersService.listContainers(c.id), containersService.listNodes(c.id).catch(() => [])]);
          const byName = new Map(nodes.map((n) => [n.node_name, n]));
          return cts.map((ct) => {
            const n = byName.get(ct.node);
            return { ...ct, connectionId: c.id, connectionName: c.name, nodeId: n?.id, nodeRouteKey: n ? getNodeRouteKey(n) : '' };
          });
        }),
      );
      setRows(results.flatMap((r) => (r.status === 'fulfilled' ? r.value : [])));
      setFailed(conns.filter((_, i) => results[i].status === 'rejected').map((c) => c.name));
    } catch {
      setRows([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load, refreshKey]);

  // Actions finish asynchronously in Proxmox: refresh again shortly after.
  const onChanged = useCallback(() => {
    load();
    setTimeout(load, 3000);
  }, [load]);

  const visible = useMemo(() => {
    const term = q.trim().toLowerCase();
    return rows
      .filter((r) => !connFilter || r.connectionId === connFilter)
      .filter((r) => !statusFilter || r.status === statusFilter)
      .filter((r) => !term || [r.name, r.vmid, r.node, r.tags].some((v) => String(v || '').toLowerCase().includes(term)))
      .sort((a, b) => Number(a.vmid) - Number(b.vmid));
  }, [rows, connFilter, statusFilter, q]);

  const running = rows.filter((r) => r.status === 'running').length;

  return (
    <Section
      icon={Box}
      title="Containers"
      subtitle={`${rows.length} container(es), ${running} ligado(s), em ${connections.length} cluster(s).`}
      actions={
        <div className="ui-toolbar">
          <div className="ct-search">
            <Search size={14} />
            <input className="form-input" placeholder="Buscar nome, VMID, nó, tag…" value={q} onChange={(e) => setQ(e.target.value)} />
          </div>
          {connections.length > 1 && (
            <select className="form-input ct-select-sm" value={connFilter} onChange={(e) => setConnFilter(e.target.value)}>
              <option value="">Todos os clusters</option>
              {connections.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
            </select>
          )}
          <select className="form-input ct-select-sm" value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
            <option value="">Todos os status</option>
            <option value="running">Ligados</option>
            <option value="stopped">Desligados</option>
          </select>
          <button type="button" className="btn btn-secondary btn-sm" onClick={load} disabled={loading}>
            <RefreshCw size={14} className={loading ? 'px-spin' : ''} /> Atualizar
          </button>
        </div>
      }
    >
      {failed.length > 0 && (
        <div className="ct-alert ct-alert--warn mb-3"><AlertTriangle size={14} /> Não foi possível consultar: {failed.join(', ')}.</div>
      )}
      {loading && rows.length === 0 ? (
        <Loading />
      ) : visible.length === 0 ? (
        <EmptyState icon={Box} title={rows.length ? 'Nenhum container corresponde ao filtro' : 'Nenhum container LXC encontrado'} />
      ) : (
        <div className="table-responsive">
          <table className="table">
            <thead>
              <tr>
                <th>ID</th><th>Nome</th><th>Status</th><th>Cluster / nó</th><th>CPU</th><th>Memória</th><th>Disco</th><th>Uptime</th><th>Tags</th><th>Ações</th>
              </tr>
            </thead>
            <tbody>
              {visible.map((ct) => {
                const on = ct.status === 'running';
                return (
                  <tr key={`${ct.connectionId}:${ct.vmid}`}>
                    <td><span className="badge badge-info">{ct.vmid}</span></td>
                    <td>
                      <code className="font-medium">{ct.name || '—'}</code>
                      {Number(ct.template) === 1 && <span className="badge badge-secondary ml-2">template</span>}
                      {ct.lock && <span className="badge badge-warning ml-2">{ct.lock}</span>}
                    </td>
                    <td><span className={`badge ${on ? 'badge-success' : 'badge-secondary'}`}>{ct.status || 'unknown'}</span></td>
                    <td>
                      <span className="text-sm">{ct.node}</span>
                      {connections.length > 1 && <div className="text-muted text-xs">{ct.connectionName}</div>}
                    </td>
                    <td>{on ? `${((Number(ct.cpu) || 0) * 100).toFixed(1)}%` : '—'}{ct.maxcpu ? <span className="text-muted text-xs"> / {ct.maxcpu}</span> : null}</td>
                    <td>{on ? <UsageBar used={ct.mem} total={ct.maxmem} compact /> : <span className="text-muted">{formatBytes(ct.maxmem)}</span>}</td>
                    <td>{Number(ct.maxdisk) ? <UsageBar used={ct.disk} total={ct.maxdisk} compact /> : '—'}</td>
                    <td>{on ? formatUptime(ct.uptime) : '—'}</td>
                    <td>
                      <span className="ct-chips">{tagList(ct.tags).map((t) => <span key={t} className="badge badge-secondary">{t}</span>)}</span>
                    </td>
                    <td><RowActions catalog={catalog} ct={ct} onChanged={onChanged} /></td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}

export default ContainersList;
