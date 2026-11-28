import { pveService } from '../../../shared/services/pveService';
import { clusterResources } from '../../panels/widgets/data';

// Guest data read through the generic PVE read proxy: IP addresses (guest
// agent / LXC interfaces), backup coverage and HA state. Results are cached
// briefly and IP lookups run with limited concurrency, so a table with many
// running guests does not flood the API.

const IP_TTL = 60000;
const FLAGS_TTL = 30000;
const MAX_CONCURRENT = 4;

const cache = new Map();

function cached(key, ttl, load) {
  const hit = cache.get(key);
  if (hit && Date.now() - hit.at < ttl) return hit.promise;
  const promise = load();
  cache.set(key, { at: Date.now(), promise });
  promise.catch(() => cache.delete(key));
  return promise;
}

let active = 0;
const queue = [];

function limited(task) {
  return new Promise((resolve, reject) => {
    const run = () => {
      active += 1;
      task().then(resolve, reject).finally(() => {
        active -= 1;
        const next = queue.shift();
        if (next) next();
      });
    };
    if (active < MAX_CONCURRENT) run();
    else queue.push(run);
  });
}

function isUsableIP(ip) {
  if (!ip) return false;
  const v = ip.toLowerCase();
  return !(v.startsWith('127.') || v === '::1' || v.startsWith('fe80:') || v.startsWith('169.254.'));
}

function sortIPs(list) {
  const seen = new Set();
  return list
    .filter((a) => isUsableIP(a.address) && !seen.has(a.address) && seen.add(a.address))
    .sort((a, b) => (a.family === b.family ? 0 : a.family === 'ipv4' ? -1 : 1));
}

/** Guest agent network-get-interfaces payload -> [{ address, prefix, family, iface }]. */
export function parseAgentInterfaces(data) {
  const ifaces = Array.isArray(data) ? data : Array.isArray(data?.result) ? data.result : [];
  const out = [];
  ifaces.forEach((iface) => {
    if (!iface || iface.name === 'lo') return;
    (iface['ip-addresses'] || []).forEach((a) => {
      out.push({
        address: a['ip-address'],
        prefix: a.prefix,
        family: a['ip-address-type'] === 'ipv6' ? 'ipv6' : 'ipv4',
        iface: iface.name,
      });
    });
  });
  return sortIPs(out);
}

/** /lxc/{vmid}/interfaces payload -> [{ address, prefix, family, iface }]. */
export function parseLxcInterfaces(data) {
  const ifaces = Array.isArray(data) ? data : [];
  const out = [];
  const split = (cidr, family, iface) => {
    if (!cidr) return;
    String(cidr).split(/[\s,]+/).filter(Boolean).forEach((entry) => {
      const [address, prefix] = entry.split('/');
      out.push({ address, prefix, family, iface });
    });
  };
  ifaces.forEach((iface) => {
    if (!iface || iface.name === 'lo') return;
    if (Array.isArray(iface['ip-addresses'])) {
      iface['ip-addresses'].forEach((a) => out.push({
        address: a['ip-address'],
        prefix: a.prefix,
        family: a['ip-address-type'] === 'inet6' || a['ip-address-type'] === 'ipv6' ? 'ipv6' : 'ipv4',
        iface: iface.name,
      }));
      return;
    }
    split(iface.inet, 'ipv4', iface.name);
    split(iface.inet6, 'ipv6', iface.name);
  });
  return sortIPs(out);
}

/**
 * IP addresses of one running guest. Never rejects:
 * resolves { ips: [...] } or { ips: [], unavailable: true } when the guest
 * agent is off / not installed (VMs) or the read fails.
 */
export function guestIPs(nodeId, kind, vmid) {
  const key = `ip:${nodeId}:${kind}:${vmid}`;
  return cached(key, IP_TTL, () =>
    limited(async () => {
      try {
        if (kind === 'qemu') {
          const data = await pveService.readNode(nodeId, `/qemu/${vmid}/agent/network-get-interfaces`);
          return { ips: parseAgentInterfaces(data) };
        }
        const data = await pveService.readNode(nodeId, `/lxc/${vmid}/interfaces`);
        return { ips: parseLxcInterfaces(data) };
      } catch {
        return { ips: [], unavailable: true };
      }
    }),
  );
}

export function invalidateGuestIPs(nodeId, kind, vmid) {
  cache.delete(`ip:${nodeId}:${kind}:${vmid}`);
}

/**
 * Per-connection guest flags: which guests have no backup job and the HA
 * state of each guest. Never rejects; missing permissions yield empty data.
 * Resolves { notBackedUp: Set<vmid>, ha: Map<vmid, state>, backupKnown }.
 */
export function guestFlags(connectionId) {
  if (!connectionId) return Promise.resolve({ notBackedUp: new Set(), ha: new Map(), backupKnown: false });
  return cached(`flags:${connectionId}`, FLAGS_TTL, async () => {
    const [backup, resources] = await Promise.allSettled([
      pveService.readConnection(connectionId, '/cluster/backup-info/not-backed-up'),
      clusterResources(connectionId),
    ]);
    const notBackedUp = new Set();
    if (backup.status === 'fulfilled' && Array.isArray(backup.value)) {
      backup.value.forEach((g) => notBackedUp.add(Number(g.vmid)));
    }
    const ha = new Map();
    if (resources.status === 'fulfilled' && Array.isArray(resources.value)) {
      resources.value.forEach((r) => {
        if ((r.type === 'qemu' || r.type === 'lxc') && r.hastate) ha.set(Number(r.vmid), r.hastate);
      });
    }
    return { notBackedUp, ha, backupKnown: backup.status === 'fulfilled' };
  });
}

/** Guest RRD series, cached per timeframe. */
export function guestRRD(nodeId, kind, vmid, timeframe, { force = false } = {}) {
  const key = `rrd:${nodeId}:${kind}:${vmid}:${timeframe}`;
  if (force) cache.delete(key);
  return cached(key, 60000, () =>
    pveService.readNode(nodeId, `/${kind}/${vmid}/rrddata`, { timeframe, cf: 'AVERAGE' }),
  );
}
