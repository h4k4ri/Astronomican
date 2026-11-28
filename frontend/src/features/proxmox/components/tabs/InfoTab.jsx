import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Cpu, HardDrive, Clock, Server, MemoryStick, Gauge, Activity, Layers } from 'lucide-react';
import { formatBytes, formatUptime, percent } from '../../../../shared/utils/format';
import { pveService } from '../../../../shared/services/pveService';
import { KeyValue, UsageBar } from '../../../../shared/components/ui';
import { clusterResources } from '../../../panels/widgets/data';
import { getNodeRouteKey } from '../../utils/nodeRoutes';
import SSHAccessForm from './SSHAccessForm';

const STATUS_POLL_MS = 10000;

const SUBSCRIPTION_LABELS = {
  active: ['ativa', 'badge-success'],
  notfound: ['sem assinatura', 'badge-secondary'],
  new: ['nova (não verificada)', 'badge-info'],
  invalid: ['inválida', 'badge-danger'],
  expired: ['expirada', 'badge-danger'],
  suspended: ['suspensa', 'badge-warning'],
};

/** Raw node status, subscription, pending updates and guest counts. */
function useNodeInfo(node) {
  const [status, setStatus] = useState(null);
  const [extra, setExtra] = useState({});
  const nodeId = node?.id;
  const connectionId = node?.proxmox_connection_id;

  useEffect(() => {
    if (!nodeId) return undefined;
    let cancelled = false;
    const load = () => pveService.readNode(nodeId, '/status').then((d) => !cancelled && setStatus(d)).catch(() => {});
    load();
    const timer = setInterval(() => !document.hidden && load(), STATUS_POLL_MS);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [nodeId]);

  useEffect(() => {
    if (!nodeId) return undefined;
    let cancelled = false;
    Promise.allSettled([
      pveService.readNode(nodeId, '/subscription'),
      pveService.readNode(nodeId, '/apt/update'),
      connectionId ? clusterResources(connectionId) : Promise.resolve([]),
    ]).then(([sub, apt, res]) => {
      if (cancelled) return;
      const guests = res.status === 'fulfilled' && Array.isArray(res.value)
        ? res.value.filter((r) => (r.type === 'qemu' || r.type === 'lxc') && r.node === node.node_name && !r.template)
        : null;
      setExtra({
        subscription: sub.status === 'fulfilled' ? sub.value : null,
        updates: apt.status === 'fulfilled' && Array.isArray(apt.value) ? apt.value : null,
        guests,
      });
    });
    return () => {
      cancelled = true;
    };
  }, [nodeId, connectionId, node?.node_name]);

  return { status, ...extra };
}

function guestCount(guests, type) {
  if (!guests) return null;
  const list = guests.filter((g) => g.type === type);
  return `${list.filter((g) => g.status === 'running').length} ligados / ${list.length}`;
}

function InfoCard({ icon: Icon, tone, label, value, small, children }) {
  return (
    <div className="info-card">
      <div className="info-card-header">
        <div className={`info-card-icon ${tone}`}>{Icon && <Icon size={18} />}</div>
        <span className="info-card-label">{label}</span>
      </div>
      <div className={`info-card-value ${small ? 'small' : ''}`}>{value}</div>
      {children}
    </div>
  );
}

function InfoTab({
  node,
  details,
  sshAccess,
  sshSaving,
  sshMessage,
  sshForm,
  onChangeSSHForm,
  onSaveSSHAccess,
  onDeleteSSHAccess,
}) {
  const info = useNodeInfo(node);
  const st = info.status || {};
  const typed = details?.node || {};

  const cpuPct = (Number(st.cpu ?? typed.cpu ?? node.cpu_usage) || 0) * 100;
  const memUsed = st.memory?.used ?? typed.mem ?? node.memory_used;
  const memTotal = st.memory?.total ?? typed.max_mem ?? node.memory_total;
  const swapUsed = st.swap?.used ?? node.swap_used;
  const swapTotal = st.swap?.total ?? node.swap_total;
  const diskUsed = st.rootfs?.used ?? typed.disk ?? node.disk_used;
  const diskTotal = st.rootfs?.total ?? typed.max_disk ?? node.disk_total;
  const loadavg = st.loadavg || node.loadavg;
  const iowait = (Number(st.wait ?? node.iowait) || 0) * 100;
  const uptime = st.uptime ?? typed.uptime ?? node.uptime_seconds;
  const cpuinfo = st.cpuinfo || {};
  const kernel = st['current-kernel'];
  const boot = st['boot-info'];
  const sub = info.subscription;
  const [subLabel, subClass] = SUBSCRIPTION_LABELS[sub?.status] || [sub?.status || '—', 'badge-secondary'];
  const securityUpdates = (info.updates || []).filter((u) => /security/i.test(u.Origin || '')).length;
  const updatesPath = `/nodes/${getNodeRouteKey(node)}/updates`;

  return (
    <div>
      <div className="node-info-grid">
        <InfoCard icon={Server} tone="status" label="Status" value={(
          <span className={`badge ${node.status === 'online' ? 'badge-success' : 'badge-danger'}`}>{node.status || 'unknown'}</span>
        )} />
        <InfoCard icon={Cpu} tone="cpu" label="CPU" value={`${cpuPct.toFixed(1)}%`}>
          <UsageBar pct={cpuPct} label={cpuinfo.cpus ? `${cpuinfo.cpus} threads` : ''} />
        </InfoCard>
        <InfoCard icon={MemoryStick} tone="memory" label="Memória" value={`${percent(memUsed, memTotal).toFixed(1)}%`}>
          <UsageBar used={memUsed} total={memTotal} />
        </InfoCard>
        <InfoCard icon={Layers} tone="network" label="Swap" value={swapTotal ? `${percent(swapUsed, swapTotal).toFixed(1)}%` : 'sem swap'}>
          {swapTotal ? <UsageBar used={swapUsed} total={swapTotal} /> : null}
        </InfoCard>
        <InfoCard icon={HardDrive} tone="disk" label="Disco (raiz)" value={`${percent(diskUsed, diskTotal).toFixed(1)}%`}>
          <UsageBar used={diskUsed} total={diskTotal} />
        </InfoCard>
        <InfoCard icon={Gauge} tone="cpu" label="Load average" small value={Array.isArray(loadavg) ? loadavg.map((v) => Number(v).toFixed(2)).join(' · ') : '-'}>
          <span className="text-xs text-muted">1 · 5 · 15 min</span>
        </InfoCard>
        <InfoCard icon={Activity} tone="disk" label="IO wait" small value={`${iowait.toFixed(2)}%`} />
        <InfoCard icon={Clock} tone="uptime" label="Uptime" small value={formatUptime(uptime)} />
        <InfoCard icon={Server} tone="version" label="Versão PVE" small value={st.pveversion || node.pve_version || '-'} />
      </div>

      <div className="card node-info-details-card">
        <div className="card-header">
          <h3 className="card-title"><Server size={18} style={{ marginRight: 8 }} />Informações Detalhadas</h3>
        </div>
        <div className="node-info-kv">
          <KeyValue
            items={[
              ['Nome do nó', node.node_name],
              ['Modelo da CPU', cpuinfo.model],
              ['Topologia', cpuinfo.sockets ? `${cpuinfo.sockets} socket(s) · ${cpuinfo.cores} núcleo(s) por socket · ${cpuinfo.cpus} threads` : typed.max_cpu],
              ['Frequência', cpuinfo.mhz ? `${Math.round(Number(cpuinfo.mhz))} MHz` : null],
              ['Kernel', kernel ? `${kernel.sysname || 'Linux'} ${kernel.release}` : st.kversion],
              ['Build do kernel', kernel?.version],
              ['Modo de boot', boot ? `${boot.mode === 'efi' ? 'UEFI' : 'BIOS legado'}${boot.mode === 'efi' ? ` · Secure Boot ${Number(boot.secureboot) === 1 ? 'ativo' : 'inativo'}` : ''}` : null],
              ['Memória', `${formatBytes(memUsed)} / ${formatBytes(memTotal)}`],
              ['Swap', swapTotal ? `${formatBytes(swapUsed)} / ${formatBytes(swapTotal)}` : 'sem swap'],
              ['KSM compartilhado', st.ksm ? formatBytes(st.ksm.shared) : null],
              ['Assinatura', sub ? (
                <span><span className={`badge ${subClass}`}>{subLabel}</span>{sub.level ? ` ${sub.productname || sub.level}` : ''}{sub.nextduedate ? ` · vence ${sub.nextduedate}` : ''}</span>
              ) : null],
              ['Atualizações pendentes', info.updates ? (
                <Link to={updatesPath}>
                  {info.updates.length === 0 ? 'nenhuma' : `${info.updates.length} pacote(s)`}
                  {securityUpdates > 0 && <span className="badge badge-danger ml-2">{securityUpdates} de segurança</span>}
                </Link>
              ) : null],
              ['VMs', guestCount(info.guests, 'qemu')],
              ['Containers', guestCount(info.guests, 'lxc')],
              ['Uptime', formatUptime(uptime)],
            ]}
          />
        </div>
        <div className="node-info-section-divider" />
        <SSHAccessForm
          key={node?.id}
          access={sshAccess}
          saving={sshSaving}
          message={sshMessage}
          form={sshForm}
          onChangeForm={onChangeSSHForm}
          onSave={onSaveSSHAccess}
          onDelete={onDeleteSSHAccess}
          embedded
        />
      </div>
    </div>
  );
}

export default InfoTab;
