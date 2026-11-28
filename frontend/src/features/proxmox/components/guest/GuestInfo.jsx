import React, { useEffect, useState } from 'react';
import { guestFlags, guestIPs } from '../../services/guestData';
import './guest.css';

const LOCK_LABELS = {
  backup: 'em backup',
  migrate: 'migrando',
  snapshot: 'snapshot',
  'snapshot-delete': 'removendo snapshot',
  rollback: 'rollback',
  clone: 'clonando',
  create: 'criando',
  destroyed: 'destruído',
  disk: 'disco',
  mounted: 'montado',
  suspended: 'suspensa',
  suspending: 'suspendendo',
  copy: 'copiando',
  fstrim: 'fstrim',
};

const HA_BAD = new Set(['error', 'fence', 'recovery', 'freeze']);

export const lockLabel = (lock) => LOCK_LABELS[lock] || lock;

/** Lock, HA, backup and template badges for one guest. */
export function GuestBadges({ vmid, lock, template, hastate, flags }) {
  const id = Number(vmid);
  const ha = hastate || flags?.ha?.get(id);
  const noBackup = flags?.backupKnown && flags.notBackedUp.has(id) && !template;
  if (!lock && !ha && !noBackup && !template) return null;
  return (
    <span className="guest-badges">
      {template ? <span className="badge badge-secondary">template</span> : null}
      {lock && <span className="badge badge-warning" title={`Bloqueio: ${lock}`}>{lockLabel(lock)}</span>}
      {ha && (
        <span className={`badge ${HA_BAD.has(ha) ? 'badge-danger' : 'badge-info'}`} title="Estado de alta disponibilidade">
          HA: {ha}
        </span>
      )}
      {noBackup && <span className="badge badge-warning" title="Nenhum job de backup cobre este convidado">sem backup</span>}
    </span>
  );
}

/** Compact IP list: IPv4 first, the rest behind "+N". */
export function GuestIPList({ result, max = 2, kind = 'qemu', running = true }) {
  if (!running) return <span className="guest-muted">—</span>;
  if (!result) return <span className="guest-muted">…</span>;
  if (result.unavailable) {
    return <span className="guest-muted">{kind === 'qemu' ? 'agent indisponível' : 'indisponível'}</span>;
  }
  if (!result.ips.length) return <span className="guest-muted">sem IP</span>;
  const shown = result.ips.slice(0, max);
  const rest = result.ips.length - shown.length;
  return (
    <span className="guest-ips" title={result.ips.map((a) => `${a.address}${a.prefix ? `/${a.prefix}` : ''} (${a.iface})`).join('\n')}>
      {shown.map((a) => <code key={a.address}>{a.address}</code>)}
      {rest > 0 && <span className="guest-ips__more">+{rest}</span>}
    </span>
  );
}

/** Lazily loads IPs of the running guests in a list (cached, max 4 at once). */
export function useGuestIPs(nodeId, kind, guests) {
  const [map, setMap] = useState({});
  const runningKey = (guests || [])
    .filter((g) => g.status === 'running' && !g.template)
    .map((g) => g.vmid)
    .join(',');

  useEffect(() => {
    if (!nodeId || !runningKey) return undefined;
    let cancelled = false;
    runningKey.split(',').forEach((vmid) => {
      guestIPs(nodeId, kind, vmid).then((res) => {
        if (!cancelled) setMap((m) => ({ ...m, [vmid]: res }));
      });
    });
    return () => {
      cancelled = true;
    };
  }, [nodeId, kind, runningKey]);

  return map;
}

/** Backup coverage and HA state for a connection's guests. */
export function useGuestFlags(connectionId) {
  const [flags, setFlags] = useState(null);
  useEffect(() => {
    let cancelled = false;
    guestFlags(connectionId).then((f) => !cancelled && setFlags(f));
    return () => {
      cancelled = true;
    };
  }, [connectionId]);
  return flags;
}
