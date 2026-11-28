import { pveService } from '../../../shared/services/pveService';
import { proxmoxService } from '../../proxmox/services/proxmoxService';
import { nodesService } from '../../nodes/services/nodesService';

// Live data for panel widgets. Requests are shared and cached briefly, so a
// panel with many widgets on the same cluster makes one call.

const TTL = 20000;
const cache = new Map();

function cached(key, load) {
  const hit = cache.get(key);
  if (hit && Date.now() - hit.at < TTL) return hit.promise;
  const promise = load().catch((err) => {
    cache.delete(key);
    throw err;
  });
  cache.set(key, { at: Date.now(), promise });
  return promise;
}

export function invalidateWidgetData() {
  cache.clear();
}

export const listConnections = () => cached('connections', () => proxmoxService.getConnections());
export const listNodes = () => cached('nodes', () => nodesService.getAllNodes());

/** /cluster/resources for one connection, or every connection when id is 'all'. */
export function clusterResources(connectionId) {
  if (connectionId && connectionId !== 'all') {
    return cached(`res:${connectionId}`, () => pveService.readConnection(connectionId, '/cluster/resources'));
  }
  return cached('res:all', async () => {
    const conns = (await listConnections()) || [];
    const active = conns.filter((c) => c.is_active !== false);
    const results = await Promise.allSettled(active.map((c) => clusterResources(c.id)));
    const failed = active.filter((_, i) => results[i].status === 'rejected').map((c) => c.name);
    // Every cluster failing is an error; some failing is a partial answer,
    // flagged so the widget can say the total is incomplete.
    if (active.length > 0 && failed.length === active.length) {
      throw results[0].reason;
    }
    const all = results.flatMap((r) => (r.status === 'fulfilled' && Array.isArray(r.value) ? r.value : []));
    all.partial = failed;
    return all;
  });
}

export function nodeRRD(nodeId, timeframe) {
  return cached(`rrd:${nodeId}:${timeframe}`, () => nodesService.getNodeRRDData(nodeId, timeframe));
}

const isVM = (r) => r.type === 'qemu' && !r.template;
const isCT = (r) => r.type === 'lxc' && !r.template;
const pct = (used, total) => (total > 0 ? Math.round((used / total) * 1000) / 10 : 0);
const sum = (list, key) => list.reduce((acc, r) => acc + (Number(r[key]) || 0), 0);

/** Cluster-wide numbers computed from /cluster/resources. */
export const METRICS = {
  vms_running: { label: 'VMs ligadas', compute: (r) => r.filter((x) => isVM(x) && x.status === 'running').length },
  vms_total: { label: 'VMs (total)', compute: (r) => r.filter(isVM).length },
  containers_running: { label: 'Containers ligados', compute: (r) => r.filter((x) => isCT(x) && x.status === 'running').length },
  containers_total: { label: 'Containers (total)', compute: (r) => r.filter(isCT).length },
  guests_stopped: { label: 'Convidados parados', compute: (r) => r.filter((x) => (isVM(x) || isCT(x)) && x.status !== 'running').length },
  nodes_online: { label: 'Nós online', compute: (r) => r.filter((x) => x.type === 'node' && x.status === 'online').length },
  nodes_total: { label: 'Nós (total)', compute: (r) => r.filter((x) => x.type === 'node').length },
  cpu_pct: {
    label: 'CPU média dos nós',
    unit: '%',
    compute: (r) => {
      const nodes = r.filter((x) => x.type === 'node' && x.status === 'online');
      return nodes.length ? Math.round((sum(nodes, 'cpu') / nodes.length) * 1000) / 10 : 0;
    },
  },
  mem_pct: {
    label: 'Memória usada',
    unit: '%',
    compute: (r) => {
      const nodes = r.filter((x) => x.type === 'node');
      return pct(sum(nodes, 'mem'), sum(nodes, 'maxmem'));
    },
  },
  storage_pct: {
    label: 'Storage usado',
    unit: '%',
    compute: (r) => {
      const st = r.filter((x) => x.type === 'storage' && x.status === 'available');
      return pct(sum(st, 'disk'), sum(st, 'maxdisk'));
    },
  },
};

/** Per-node values for comparison charts. */
export const NODE_METRICS = {
  cpu: { label: 'CPU %', value: (n) => Math.round((Number(n.cpu) || 0) * 1000) / 10 },
  mem: { label: 'Memória %', value: (n) => pct(Number(n.mem) || 0, Number(n.maxmem) || 0) },
  disk: { label: 'Disco %', value: (n) => pct(Number(n.disk) || 0, Number(n.maxdisk) || 0) },
};

/** Time series from node RRD data. */
export const SERIES = {
  cpu: { label: 'CPU %', value: (e) => (Number(e.cpu) || 0) * 100, unit: '%' },
  mem: { label: 'Memória %', value: (e) => pct(Number(e.memused) || 0, Number(e.memtotal) || 0), unit: '%' },
  netin: { label: 'Rede entrada', value: (e) => Number(e.netin) || 0, unit: 'B/s' },
  netout: { label: 'Rede saída', value: (e) => Number(e.netout) || 0, unit: 'B/s' },
  loadavg: { label: 'Load average', value: (e) => Number(e.loadavg) || 0 },
};

export const GUEST_SORTS = {
  cpu: { label: 'CPU', value: (g) => Number(g.cpu) || 0, format: (g) => `${((Number(g.cpu) || 0) * 100).toFixed(1)}%` },
  mem: { label: 'Memória', value: (g) => Number(g.mem) || 0, format: (g) => `${pct(Number(g.mem) || 0, Number(g.maxmem) || 0)}%` },
};

export const topGuests = (resources, sortKey, limit) =>
  resources
    .filter((x) => (isVM(x) || isCT(x)) && x.status === 'running')
    .sort((a, b) => GUEST_SORTS[sortKey].value(b) - GUEST_SORTS[sortKey].value(a))
    .slice(0, limit);
