import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { HeartPulse, Users, Server, Database, Archive, ListX, ShieldAlert } from 'lucide-react';
import { pveService } from '../../../shared/services/pveService';
import { clusterResources } from '../../panels/widgets/data';
import { getConnectionRouteKey } from '../../proxmox/utils/connectionRoutes';
import './EnvironmentHealth.css';

const DAY = 86400;
const HA_BAD = new Set(['error', 'fence', 'recovery', 'freeze']);

const settled = (p) => p.then((value) => ({ ok: true, value }), (error) => ({ ok: false, error }));

/** Health facts of one connection; every read is optional. */
async function loadHealth(connectionId) {
  const since = Math.floor(Date.now() / 1000) - DAY;
  const [status, resources, ceph, backup, tasks, ha] = await Promise.all([
    settled(pveService.readConnection(connectionId, '/cluster/status')),
    settled(clusterResources(connectionId)),
    settled(pveService.readConnection(connectionId, '/cluster/ceph/status')),
    settled(pveService.readConnection(connectionId, '/cluster/backup-info/not-backed-up')),
    settled(pveService.readConnection(connectionId, '/cluster/tasks')),
    settled(pveService.readConnection(connectionId, '/cluster/ha/status/current')),
  ]);

  const out = {};
  // Each read is optional, but all of them failing means the cluster did not
  // answer, which must not look like "nothing to report".
  if (![status, resources, ceph, backup, tasks, ha].some((r) => r.ok)) {
    out.unreachable = status.error?.message || 'sem resposta';
    return out;
  }
  if (status.ok && Array.isArray(status.value)) {
    const cluster = status.value.find((e) => e.type === 'cluster');
    out.quorum = cluster ? { quorate: Number(cluster.quorate) === 1, name: cluster.name } : { single: true };
  }
  if (resources.ok && Array.isArray(resources.value)) {
    const nodes = resources.value.filter((r) => r.type === 'node');
    out.nodes = { online: nodes.filter((n) => n.status === 'online').length, total: nodes.length };
  }
  if (ceph.ok && ceph.value && ceph.value.health) {
    out.ceph = ceph.value.health.status || 'desconhecido';
  }
  if (backup.ok && Array.isArray(backup.value)) out.noBackup = backup.value.length;
  if (tasks.ok && Array.isArray(tasks.value)) {
    out.failedTasks = tasks.value.filter(
      (t) => Number(t.starttime) >= since && t.status && t.status !== 'OK' && !String(t.status).startsWith('WARNINGS'),
    ).length;
  }
  if (ha.ok && Array.isArray(ha.value)) {
    out.haErrors = ha.value.filter((e) => e.type === 'service' && HA_BAD.has(String(e.state || e.status || '').toLowerCase())).length;
    out.haManaged = ha.value.some((e) => e.type === 'service');
  }
  return out;
}

function Item({ to, icon: Icon, label, value, tone, title }) {
  return (
    <Link to={to} className={`env-health__item env-health__item--${tone || 'neutral'}`} title={title}>
      <Icon size={14} aria-hidden="true" />
      <span className="env-health__label">{label}</span>
      <strong className="env-health__value">{value}</strong>
    </Link>
  );
}

function ConnectionHealth({ connection }) {
  const [h, setH] = useState(null);
  const key = getConnectionRouteKey(connection);
  const base = `/connections/${key}`;

  useEffect(() => {
    let cancelled = false;
    loadHealth(connection.id).then((r) => !cancelled && setH(r)).catch((err) => !cancelled && setH({ unreachable: err?.message || 'sem resposta' }));
    return () => {
      cancelled = true;
    };
  }, [connection.id]);

  return (
    <div className="env-health__row">
      <Link to={base} className="env-health__name" title={connection.api_url}>{connection.name}</Link>
      {!h ? (
        <span className="env-health__loading">verificando…</span>
      ) : (
        <div className="env-health__items">
          {h.unreachable && (
            <span className="env-health__loading" title={h.unreachable}>não foi possível verificar ({h.unreachable})</span>
          )}
          {h.quorum && (
            <Item to={`${base}/cluster/core`} icon={Users} label="Quórum"
              value={h.quorum.single ? 'nó único' : h.quorum.quorate ? 'ok' : 'sem quórum'}
              tone={h.quorum.single ? 'neutral' : h.quorum.quorate ? 'ok' : 'danger'} />
          )}
          {h.nodes && (
            <Item to={base} icon={Server} label="Nós online" value={`${h.nodes.online}/${h.nodes.total}`}
              tone={h.nodes.online < h.nodes.total ? 'danger' : 'ok'} />
          )}
          {h.ceph && (
            <Item to={`${base}/cluster/ceph`} icon={Database} label="Ceph" value={String(h.ceph).replace('HEALTH_', '')}
              tone={h.ceph === 'HEALTH_OK' ? 'ok' : h.ceph === 'HEALTH_WARN' ? 'warning' : 'danger'} />
          )}
          {h.noBackup !== undefined && (
            <Item to={`${base}/cluster/backup`} icon={Archive} label="Sem backup" value={h.noBackup}
              tone={h.noBackup > 0 ? 'warning' : 'ok'} title="Convidados que nenhum job de backup cobre" />
          )}
          {h.failedTasks !== undefined && (
            <Item to={`${base}/cluster/core`} icon={ListX} label="Tarefas com falha (24h)" value={h.failedTasks}
              tone={h.failedTasks > 0 ? 'danger' : 'ok'} />
          )}
          {h.haManaged && (
            <Item to={`${base}/cluster/ha`} icon={ShieldAlert} label="Erros de HA" value={h.haErrors}
              tone={h.haErrors > 0 ? 'danger' : 'ok'} />
          )}
          {Object.keys(h).length === 0 && <span className="env-health__loading">sem dados (conexão indisponível)</span>}
        </div>
      )}
    </div>
  );
}

/** Compact per-connection health strip shown on the dashboard. */
function EnvironmentHealth({ connections }) {
  const active = (connections || []).filter((c) => c.is_active !== false);
  if (active.length === 0) return null;
  return (
    <section className="env-health" aria-label="Saúde do ambiente">
      <header className="env-health__title">
        <HeartPulse size={15} /> Saúde do ambiente
      </header>
      {active.map((c) => <ConnectionHealth key={c.id} connection={c} />)}
    </section>
  );
}

export default EnvironmentHealth;
