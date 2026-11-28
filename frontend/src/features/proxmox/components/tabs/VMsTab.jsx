import React, { useState } from 'react';
import { Monitor, MonitorPlay, HardDrive, Plus, ArchiveRestore, Box } from 'lucide-react';
import { formatBytes, formatUptime } from '../../../../shared/utils/format';
import { useActionCatalog } from '../../../../shared/hooks/useActionCatalog';
import ActionButton from '../../../../shared/components/actions/ActionButton';
import { UsageBar } from '../../../../shared/components/ui';
import { GuestQuickActions } from '../guest/GuestOperations';
import { GuestBadges, GuestIPList, useGuestFlags, useGuestIPs } from '../guest/GuestInfo';

const tagList = (tags) => (tags ? String(tags).split(/[;,\s]+/).filter(Boolean) : []);

function Tags({ tags }) {
  const list = tagList(tags);
  if (!list.length) return <span className="text-muted">—</span>;
  return <span className="guest-badges">{list.map((t) => <span key={t} className="badge badge-secondary">{t}</span>)}</span>;
}

// Rendered only for the visible sub-tab, so IP lookups are lazy per kind.
function GuestIPCell({ ips, guest, kind }) {
  return <GuestIPList result={ips[guest.vmid]} kind={kind} running={guest.status === 'running' && !guest.template} />;
}

function QemuRows({ vms, nodeId, flags, catalog, target, onChanged, onSelectVM, onOpenVmConsole }) {
  const ips = useGuestIPs(nodeId, 'qemu', vms);
  return vms.map((vm) => {
    const running = vm.status === 'running';
    return (
      <tr key={vm.vmid} className="clickable-row" onClick={() => onSelectVM(vm)}>
        <td><span className="badge badge-primary">{vm.vmid || vm.id || '-'}</span></td>
        <td>
          <span className="guest-name-cell">
            <code className="font-medium">{vm.name || vm.vmname || '-'}</code>
            <GuestBadges vmid={vm.vmid} lock={vm.lock} template={!!vm.template} flags={flags} />
          </span>
        </td>
        <td>
          <span className={`badge ${running ? 'badge-success' : 'badge-secondary'}`}>{vm.status || 'stopped'}</span>
        </td>
        <td>{running ? `${(Number(vm.cpu) || 0).toFixed(1)}%` : '-'}{vm.cpus ? <span className="text-muted text-xs"> / {vm.cpus} vCPU</span> : null}</td>
        <td>{running ? <UsageBar used={vm.memory} total={vm.maxmem} compact /> : <span className="text-muted">{formatBytes(vm.maxmem)}</span>}</td>
        <td title="Tamanho provisionado; o Proxmox não informa o uso real do disco de VMs">{Number(vm.maxdisk ?? vm.disk) ? formatBytes(vm.maxdisk ?? vm.disk) : '-'}</td>
        <td><GuestIPCell ips={ips} guest={vm} kind="qemu" /></td>
        <td>{running ? formatUptime(vm.uptime) : '-'}</td>
        <td><Tags tags={vm.tags} /></td>
        <td>
          <div className="vm-action-buttons">
            <GuestQuickActions kind="qemu" catalog={catalog} target={target} vmid={vm.vmid} status={vm.status} onChanged={onChanged} />
            <button
              type="button"
              className="btn btn-secondary btn-sm btn-icon"
              onClick={(event) => {
                event.stopPropagation();
                onSelectVM(vm);
              }}
              title="Ver detalhes da VM"
              aria-label={`Ver detalhes da VM ${vm.name || vm.vmid || ''}`}
            >
              <Monitor size={14} />
            </button>
            <button
              type="button"
              className="btn btn-primary btn-sm btn-icon"
              onClick={(event) => {
                event.stopPropagation();
                onOpenVmConsole(vm);
              }}
              title="Abrir console VNC"
              aria-label={`Abrir console VNC da VM ${vm.name || vm.vmid || ''}`}
            >
              <MonitorPlay size={14} />
            </button>
          </div>
        </td>
      </tr>
    );
  });
}

function LxcRows({ cts, nodeId, flags, catalog, target, onChanged, onSelectContainer }) {
  const ips = useGuestIPs(nodeId, 'lxc', cts);
  return cts.map((ct) => {
    const running = ct.status === 'running';
    return (
      <tr key={ct.vmid} className="clickable-row" onClick={() => onSelectContainer?.(ct)}>
        <td><span className="badge badge-info">{ct.vmid || ct.id || '-'}</span></td>
        <td>
          <span className="guest-name-cell">
            <code className="font-medium">{ct.name || ct.vmname || '-'}</code>
            <GuestBadges vmid={ct.vmid} lock={ct.lock} template={Number(ct.template) === 1} flags={flags} />
          </span>
        </td>
        <td>
          <span className={`badge ${running ? 'badge-success' : 'badge-secondary'}`}>{ct.status || 'stopped'}</span>
        </td>
        <td>{running ? `${((Number(ct.cpu) || 0) * 100).toFixed(1)}%` : '-'}{ct.cpus ? <span className="text-muted text-xs"> / {ct.cpus} vCPU</span> : null}</td>
        <td>{running ? <UsageBar used={ct.mem} total={ct.maxmem} compact /> : <span className="text-muted">{formatBytes(ct.maxmem)}</span>}</td>
        <td>{Number(ct.maxdisk) ? <UsageBar used={ct.disk} total={ct.maxdisk} compact /> : '-'}</td>
        <td><GuestIPCell ips={ips} guest={ct} kind="lxc" /></td>
        <td>{running ? formatUptime(ct.uptime) : '-'}</td>
        <td><Tags tags={ct.tags} /></td>
        <td>
          <div className="vm-action-buttons">
            <GuestQuickActions kind="lxc" catalog={catalog} target={target} vmid={ct.vmid} status={ct.status} onChanged={onChanged} />
            <button
              type="button"
              className="btn btn-secondary btn-sm btn-icon"
              onClick={(event) => { event.stopPropagation(); onSelectContainer?.(ct); }}
              title="Ver detalhes do container"
            >
              <Box size={14} />
            </button>
          </div>
        </td>
      </tr>
    );
  });
}

function VMsTab({ qemuVMs, lxcContainers, loading, onSelectVM, onSelectContainer, onOpenVmConsole, nodeId, connectionId, onChanged }) {
  const [activeSubTab, setActiveSubTab] = useState('qemu');
  const catalog = useActionCatalog();
  const target = { type: 'node', id: nodeId, connectionId };
  const flags = useGuestFlags(connectionId);

  // Only before the first data arrives: a refresh after an action must keep
  // the rows (and any open action dialog) mounted.
  if (loading && qemuVMs.length === 0 && lxcContainers.length === 0) {
    return <div className="loading"><div className="spinner"></div></div>;
  }

  const subTabs = [
    { key: 'qemu', label: 'Máquinas virtuais', count: qemuVMs.length },
    { key: 'lxc', label: 'Containers', count: lxcContainers.length },
  ];

  return (
    <div>
      <div className="tabs mb-4">
        {subTabs.map(tab => (
          <button
            key={tab.key}
            className={`tab ${activeSubTab === tab.key ? 'active' : ''}`}
            onClick={() => setActiveSubTab(tab.key)}
          >
            {tab.label}
            {tab.count > 0 && <span className="badge badge-info ml-2">{tab.count}</span>}
          </button>
        ))}
      </div>

      {activeSubTab === 'qemu' && (
        <div className="card">
          <div className="card-header flex-between">
            <h3 className="card-title"><Monitor size={16} /> Máquinas virtuais (QEMU/KVM)</h3>
            <div className="px-row-actions">
              <ActionButton catalog={catalog} actionKey="qemu.create" target={target} icon={Plus} label="Nova VM" className="btn btn-primary btn-sm"
                initialParams={{ name: '', memory: 2048, cores: 2, net0: 'virtio,bridge=vmbr0', ostype: 'l26' }} onDone={onChanged} />
              <ActionButton catalog={catalog} actionKey="backup.restore.qemu" target={target} icon={ArchiveRestore} label="Restaurar backup" onDone={onChanged} />
            </div>
          </div>
          {qemuVMs.length > 0 ? (
            <div className="table-responsive">
              <table className="table">
                <thead>
                  <tr>
                    <th>ID</th>
                    <th>Nome</th>
                    <th>Status</th>
                    <th>CPU</th>
                    <th>Memória</th>
                    <th>Disco</th>
                    <th>IP</th>
                    <th>Uptime</th>
                    <th>Tags</th>
                    <th>Ações</th>
                  </tr>
                </thead>
                <tbody>
                  <QemuRows vms={qemuVMs} nodeId={nodeId} flags={flags} catalog={catalog} target={target}
                    onChanged={onChanged} onSelectVM={onSelectVM} onOpenVmConsole={onOpenVmConsole} />
                </tbody>
              </table>
            </div>
          ) : (
            <div className="empty-state">
              <Monitor size={48} className="empty-state-icon" />
              <h3 className="empty-state-title">Nenhuma VM QEMU encontrada</h3>
            </div>
          )}
        </div>
      )}

      {activeSubTab === 'lxc' && (
        <div className="card">
          <div className="card-header flex-between">
            <h3 className="card-title"><Box size={16} /> Containers (LXC)</h3>
            <div className="px-row-actions">
              <ActionButton catalog={catalog} actionKey="lxc.create" target={target} icon={Plus} label="Novo container" className="btn btn-primary btn-sm"
                initialParams={{ hostname: '', ostemplate: '', memory: 1024, cores: 1, rootfs: 'local-lvm:8', net0: 'name=eth0,bridge=vmbr0,ip=dhcp' }} onDone={onChanged} />
              <ActionButton catalog={catalog} actionKey="backup.restore.lxc" target={target} icon={ArchiveRestore} label="Restaurar backup" onDone={onChanged} />
            </div>
          </div>
          {lxcContainers.length > 0 ? (
            <div className="table-responsive">
              <table className="table">
                <thead>
                  <tr>
                    <th>ID</th>
                    <th>Nome</th>
                    <th>Status</th>
                    <th>CPU</th>
                    <th>Memória</th>
                    <th>Disco</th>
                    <th>IP</th>
                    <th>Uptime</th>
                    <th>Tags</th>
                    <th>Ações</th>
                  </tr>
                </thead>
                <tbody>
                  <LxcRows cts={lxcContainers} nodeId={nodeId} flags={flags} catalog={catalog} target={target}
                    onChanged={onChanged} onSelectContainer={onSelectContainer} />
                </tbody>
              </table>
            </div>
          ) : (
            <div className="empty-state">
              <HardDrive size={48} className="empty-state-icon" />
              <h3 className="empty-state-title">Nenhum container LXC encontrado</h3>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

export default VMsTab;
