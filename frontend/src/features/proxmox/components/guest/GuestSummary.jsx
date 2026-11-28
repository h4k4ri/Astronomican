import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Activity, FileText, HardDrive, Settings2 } from 'lucide-react';
import { pveService } from '../../../../shared/services/pveService';
import { KeyValue, UsageBar } from '../../../../shared/components/ui';
import { formatBytes, formatUptime, percent } from '../../../../shared/utils/format';
import { guestIPs, invalidateGuestIPs } from '../../services/guestData';
import { GuestBadges, GuestIPList, lockLabel, useGuestFlags } from './GuestInfo';
import './guest.css';

const POLL_MS = 8000;

const agentEnabled = (config, status) => {
  if (status?.agent === 1 || status?.agent === '1') return true;
  const raw = config?.agent;
  if (raw === undefined || raw === null) return false;
  const s = String(raw);
  return s === '1' || /(^|,)enabled=1/.test(s) || /^1,/.test(s);
};

const agentResult = (data) => (data && typeof data === 'object' && 'result' in data ? data.result : data);

/**
 * Live data of one guest while its modal is open: raw config, status/current
 * (polled every 8 s), pending changes, guest agent info and IPs. Everything is
 * loaded once per open; `reload` refreshes after an action.
 */
export function useGuestLive({ kind, nodeId, connectionId, vmid }) {
  const [status, setStatus] = useState(null);
  const [config, setConfig] = useState(null);
  const [configError, setConfigError] = useState('');
  const [pending, setPending] = useState(null);
  const [agent, setAgent] = useState({ loaded: false });
  const [ips, setIps] = useState(null);
  const flags = useGuestFlags(connectionId);
  const agentLoadedFor = useRef('');

  const loadStatus = useCallback(async () => {
    try {
      setStatus(await pveService.readNode(nodeId, `/${kind}/${vmid}/status/current`));
    } catch {
      // keep the last known status; the poll retries
    }
  }, [kind, nodeId, vmid]);

  const loadConfig = useCallback(async () => {
    try {
      setConfigError('');
      setConfig(await pveService.readNode(nodeId, `/${kind}/${vmid}/config`));
    } catch (err) {
      setConfigError(err.message || 'Falha ao carregar a configuração');
    }
    try {
      const list = await pveService.readNode(nodeId, `/${kind}/${vmid}/pending`);
      setPending(Array.isArray(list) ? list : []);
    } catch {
      setPending(null);
    }
  }, [kind, nodeId, vmid]);

  useEffect(() => {
    loadConfig();
    loadStatus();
    const timer = setInterval(() => {
      if (!document.hidden) loadStatus();
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [loadConfig, loadStatus]);

  const running = status?.status === 'running';

  // IPs and guest agent details: once per open, when the guest is running.
  useEffect(() => {
    if (!running) return undefined;
    let cancelled = false;
    guestIPs(nodeId, kind, vmid).then((res) => !cancelled && setIps(res));
    return () => {
      cancelled = true;
    };
  }, [running, nodeId, kind, vmid]);

  useEffect(() => {
    if (kind !== 'qemu' || !running || !config) return;
    const key = `${nodeId}:${vmid}`;
    if (agentLoadedFor.current === key) return;
    agentLoadedFor.current = key;
    if (!agentEnabled(config, status)) {
      setAgent({ loaded: true, unavailable: true, reason: 'agent desabilitado na configuração' });
      return;
    }
    Promise.allSettled([
      pveService.readNode(nodeId, `/qemu/${vmid}/agent/get-osinfo`),
      pveService.readNode(nodeId, `/qemu/${vmid}/agent/get-fsinfo`),
    ]).then(([os, fs]) => {
      if (os.status === 'rejected' && fs.status === 'rejected') {
        setAgent({ loaded: true, unavailable: true, reason: 'agent indisponível' });
        return;
      }
      setAgent({
        loaded: true,
        osinfo: os.status === 'fulfilled' ? agentResult(os.value) : null,
        fsinfo: fs.status === 'fulfilled' ? agentResult(fs.value) : null,
      });
    });
  }, [kind, running, config, status, nodeId, vmid]);

  const reload = useCallback(() => {
    invalidateGuestIPs(nodeId, kind, vmid);
    agentLoadedFor.current = '';
    setAgent({ loaded: false });
    loadConfig();
    loadStatus();
  }, [nodeId, kind, vmid, loadConfig, loadStatus]);

  return { status, config, configError, pending, agent, ips, flags, running, reload };
}

function Tile({ label, value, hint, children }) {
  return (
    <div className="guest-tile">
      <span className="guest-tile__label">{label}</span>
      {value !== undefined && <span className="guest-tile__value" title={typeof value === 'string' ? value : undefined}>{value}</span>}
      {children}
      {hint && <span className="guest-tile__hint">{hint}</span>}
    </div>
  );
}

const yesNo = (v) => (v === undefined || v === null || v === '' ? 'não' : Number(v) === 1 || v === true ? 'sim' : 'não');

function bootOrder(config) {
  const boot = config?.boot;
  if (!boot) return null;
  const m = /order=([^,]+)/.exec(boot);
  if (m) return m[1].split(';').join(' → ');
  return boot;
}

function haText(ha) {
  if (!ha || !Number(ha.managed)) return 'não gerenciado';
  return [ha.state, ha.group && `grupo ${ha.group}`].filter(Boolean).join(' · ') || 'gerenciado';
}

/** "Resumo" block at the top of the Geral tab of the VM / container modals. */
export function GuestSummary({ kind, live, vmid }) {
  const { status: st, config, pending, agent, ips, flags, running } = live;
  if (!st && !config) return null;

  const cpuPct = running ? (Number(st?.cpu) || 0) * 100 : 0;
  const cpus = st?.cpus || config?.cores;
  const pendingCount = Array.isArray(pending)
    ? pending.filter((p) => p.pending !== undefined || p.delete).length
    : null;
  const tags = (st?.tags || config?.tags || '').split(/[;,\s]+/).filter(Boolean);
  const os = agent?.osinfo;
  const fs = Array.isArray(agent?.fsinfo)
    ? agent.fsinfo.filter((f) => Number(f['total-bytes']) > 0 && !/^(tmpfs|devtmpfs|squashfs|overlay)$/.test(f.type || ''))
    : [];

  const agentText = kind !== 'qemu'
    ? null
    : !running
      ? 'convidado desligado'
      : !agent?.loaded
        ? 'verificando…'
        : agent.unavailable
          ? agent.reason
          : 'respondendo';

  const details = [
    ['Estado', (
      <span className="guest-name-cell">
        <span className={`badge ${running ? 'badge-success' : 'badge-secondary'}`}>{st?.status || '—'}</span>
        <GuestBadges vmid={vmid} lock={st?.lock || config?.lock} template={Number(config?.template) === 1} flags={flags} />
      </span>
    )],
    ['Alta disponibilidade', haText(st?.ha)],
    ['Bloqueio', st?.lock || config?.lock ? lockLabel(st?.lock || config?.lock) : 'nenhum'],
  ];
  if (kind === 'qemu') {
    details.push(
      ['QMP', st?.qmpstatus],
      ['QEMU em execução', [st?.['running-qemu'], st?.['running-machine']].filter(Boolean).join(' · ') || null],
      ['Guest agent', agentText],
    );
    if (os) {
      details.push(['Sistema operacional', [os['pretty-name'] || os.name, os['kernel-release']].filter(Boolean).join(' · ')]);
    }
  }
  details.push(['Endereços IP', <GuestIPList result={ips} max={8} kind={kind} running={running} />]);

  const cfgItems = [
    ['Iniciar com o nó', yesNo(config?.onboot)],
    ['Proteção', yesNo(config?.protection)],
    ['Tags', tags.length ? <span className="guest-badges">{tags.map((t) => <span key={t} className="badge badge-secondary">{t}</span>)}</span> : null],
  ];
  if (kind === 'qemu') {
    cfgItems.push(['Ordem de boot', bootOrder(config)], ['Controlador SCSI', config?.scsihw], ['BIOS / máquina', [config?.bios || 'seabios', config?.machine].filter(Boolean).join(' · ')]);
  } else {
    cfgItems.push(['Sistema', [config?.ostype, config?.arch].filter(Boolean).join(' · ')], ['Não privilegiado', yesNo(config?.unprivileged)], ['Ordem de início', config?.startup]);
  }
  cfgItems.push(['Alterações pendentes', pendingCount === null ? null : pendingCount === 0 ? 'nenhuma' : (
    <span className="badge badge-warning">{pendingCount} pendente(s) — aplicadas no próximo reinício</span>
  )]);

  return (
    <div className="guest-summary">
      <div className="guest-tiles">
        <Tile label="Uptime" value={running ? formatUptime(st?.uptime) : '—'} hint={st?.status} />
        <Tile label="CPU" value={running ? `${cpuPct.toFixed(1)}%` : '—'} hint={cpus ? `${cpus} vCPU` : undefined}>
          {running && <UsageBar pct={cpuPct} label="" compact />}
        </Tile>
        <Tile label="Memória" value={running ? `${percent(st?.mem, st?.maxmem).toFixed(1)}%` : '—'}>
          <UsageBar used={running ? st?.mem : 0} total={st?.maxmem} compact />
        </Tile>
        {kind === 'lxc' ? (
          <Tile label="Disco" value={st?.maxdisk ? `${percent(st?.disk, st?.maxdisk).toFixed(1)}%` : '—'}>
            <UsageBar used={st?.disk} total={st?.maxdisk} compact />
          </Tile>
        ) : (
          <Tile label="Disco alocado" value={formatBytes(st?.maxdisk)} hint="uso real só via guest agent" />
        )}
        <Tile label="Rede (total)" value={`${formatBytes(st?.netin)} ↓`} hint={`${formatBytes(st?.netout)} ↑ enviados`} />
        <Tile label="Disco I/O (total)" value={`${formatBytes(st?.diskread)} lidos`} hint={`${formatBytes(st?.diskwrite)} gravados`} />
      </div>

      <div className="guest-summary-grid">
        <div className="guest-panel">
          <h4 className="guest-panel__title"><Activity size={14} /> Estado</h4>
          <KeyValue items={details} />
        </div>
        <div className="guest-panel">
          <h4 className="guest-panel__title"><Settings2 size={14} /> Configuração</h4>
          <KeyValue items={cfgItems} />
        </div>
      </div>

      {fs.length > 0 && (
        <div className="guest-panel mb-4">
          <h4 className="guest-panel__title"><HardDrive size={14} /> Sistemas de arquivos (guest agent)</h4>
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr><th>Ponto de montagem</th><th>Tipo</th><th>Uso</th></tr>
              </thead>
              <tbody>
                {fs.map((f) => (
                  <tr key={`${f.mountpoint}-${f.name}`}>
                    <td><code>{f.mountpoint}</code></td>
                    <td>{f.type || '—'}</td>
                    <td><UsageBar used={f['used-bytes']} total={f['total-bytes']} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {config?.description && (
        <div className="guest-panel mb-4">
          <h4 className="guest-panel__title"><FileText size={14} /> Notas</h4>
          <p className="guest-description">{config.description}</p>
        </div>
      )}
    </div>
  );
}
