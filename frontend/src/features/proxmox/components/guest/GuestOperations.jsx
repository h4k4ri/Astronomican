import React, { useState } from 'react';
import {
  Play, Power, RotateCcw, Square, Pause, PlayCircle, Copy, MoveRight, FileStack, Trash2,
  Settings2, Maximize2, HardDriveDownload, Keyboard, RefreshCw, Bot, Camera, Undo2, Globe, ShieldCheck,
} from 'lucide-react';
import ActionButton from '../../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../../shared/components/actions/ResourceTable';

// kind: 'qemu' | 'lxc'. The action keys mirror the backend registry.

export function GuestQuickActions({ kind, catalog, target, vmid, status, onChanged }) {
  const running = status === 'running';
  const paused = status === 'paused' || status === 'suspended';
  const path = { vmid };
  return (
    <div className="px-row-actions">
      {!running && !paused && (
        <ActionButton catalog={catalog} actionKey={`${kind}.start`} target={target} path={path} icon={Play} label={null} quick onDone={onChanged} />
      )}
      {running && (
        <>
          <ActionButton catalog={catalog} actionKey={`${kind}.shutdown`} target={target} path={path} icon={Power} label={null} quick onDone={onChanged} />
          <ActionButton catalog={catalog} actionKey={`${kind}.reboot`} target={target} path={path} icon={RotateCcw} label={null} quick onDone={onChanged} />
        </>
      )}
      {paused && (
        <ActionButton catalog={catalog} actionKey={`${kind}.resume`} target={target} path={path} icon={PlayCircle} label={null} quick onDone={onChanged} />
      )}
    </div>
  );
}

export function GuestActionBar({ kind, catalog, target, vmid, name, status, onChanged, onDeleted }) {
  const path = { vmid };
  const running = status === 'running';
  const common = { catalog, target, path, onDone: onChanged };
  return (
    <div>
      <h4 className="form-section-title">Energia</h4>
      <div className="px-action-bar">
        <ActionButton {...common} actionKey={`${kind}.start`} icon={Play} quick />
        <ActionButton {...common} actionKey={`${kind}.shutdown`} icon={Power} />
        <ActionButton {...common} actionKey={`${kind}.reboot`} icon={RotateCcw} quick={running} />
        <ActionButton {...common} actionKey={`${kind}.stop`} icon={Square} />
        {kind === 'qemu' && <ActionButton {...common} actionKey="qemu.reset" icon={RotateCcw} />}
        <ActionButton {...common} actionKey={`${kind}.suspend`} icon={Pause} quick />
        <ActionButton {...common} actionKey={`${kind}.resume`} icon={PlayCircle} quick />
      </div>

      <h4 className="form-section-title">Ciclo de vida</h4>
      <div className="px-action-bar">
        <ActionButton {...common} actionKey={`${kind}.clone`} icon={Copy} initialParams={{ name: name ? `${name}-clone` : undefined }} />
        <ActionButton {...common} actionKey={`${kind}.migrate`} icon={MoveRight} />
        <ActionButton {...common} actionKey={`${kind}.remote_migrate`} icon={Globe} confirmText={name || String(vmid)} />
        <ActionButton {...common} actionKey={`${kind}.config.update`} icon={Settings2} />
        <ActionButton {...common} actionKey={`${kind}.resize`} icon={Maximize2} />
        <ActionButton {...common} actionKey={kind === 'qemu' ? 'qemu.move_disk' : 'lxc.move_volume'} icon={HardDriveDownload} />
        <ActionButton {...common} actionKey={`${kind}.template`} icon={FileStack} confirmText={name || String(vmid)} />
        {kind === 'qemu' && <ActionButton {...common} actionKey="qemu.unlink" icon={Trash2} />}
        <ActionButton
          catalog={catalog}
          target={target}
          path={path}
          actionKey={`${kind}.delete`}
          icon={Trash2}
          confirmText={name || String(vmid)}
          description="Remove o convidado e, com purge, também de jobs de backup, replicação e HA."
          onDone={onChanged}
          onAfterClose={onDeleted}
        />
      </div>

      {kind === 'qemu' && (
        <>
          <h4 className="form-section-title">Console e cloud-init</h4>
          <div className="px-action-bar">
            <ActionButton {...common} actionKey="qemu.sendkey" icon={Keyboard} />
            <ActionButton {...common} actionKey="qemu.cloudinit.regenerate" icon={RefreshCw} quick />
          </div>
          <h4 className="form-section-title">Guest agent</h4>
          <div className="px-action-bar">
            <ActionButton {...common} actionKey="qemu.agent.ping" icon={Bot} quick />
            <ActionButton {...common} actionKey="qemu.agent.fsfreeze-freeze" icon={Bot} quick />
            <ActionButton {...common} actionKey="qemu.agent.fsfreeze-thaw" icon={Bot} quick />
            <ActionButton {...common} actionKey="qemu.agent.exec" icon={Bot} />
            <ActionButton {...common} actionKey="qemu.agent.exec-status" icon={Bot} />
            <ActionButton {...common} actionKey="qemu.agent.set-user-password" icon={Bot} />
            <ActionButton {...common} actionKey="qemu.agent.fsfreeze-status" icon={Bot} quick />
            <ActionButton {...common} actionKey="qemu.agent.fstrim" icon={Bot} quick />
            <ActionButton {...common} actionKey="qemu.agent.file-write" icon={Bot} />
            <ActionButton {...common} actionKey="qemu.agent.shutdown" icon={Bot} />
            {['ram', 'disk', 'hybrid'].map((mode) => (
              <ActionButton key={mode} {...common} actionKey={`qemu.agent.suspend-${mode}`} icon={Bot} />
            ))}
          </div>
        </>
      )}
    </div>
  );
}

export function GuestSnapshots({ kind, catalog, target, vmid }) {
  return (
    <ResourceTable
      catalog={catalog}
      target={target}
      readPath={`/${kind}/${vmid}/snapshot`}
      title="Snapshots"
      transform={(data) => (Array.isArray(data) ? data.filter((s) => s.name !== 'current') : [])}
      rowKey={(s) => s.name}
      columns={[
        { key: 'name', label: 'Nome' },
        { key: 'description', label: 'Descrição' },
        { key: 'snaptime', label: 'Data', render: (s) => (s.snaptime ? new Date(s.snaptime * 1000).toLocaleString() : '-') },
        { key: 'vmstate', label: 'RAM', render: (s) => (s.vmstate ? 'sim' : '-') },
        { key: 'parent', label: 'Pai' },
      ]}
      create={{ action: `${kind}.snapshot.create`, path: { vmid }, label: 'Criar snapshot' }}
      update={{ action: `${kind}.snapshot.update`, path: (s) => ({ vmid, snapname: s.name }), initialParams: (s) => ({ description: s.description }) }}
      remove={{ action: `${kind}.snapshot.delete`, path: (s) => ({ vmid, snapname: s.name }) }}
      rowActions={(s, reload) => (
        <>
          <ActionButton
            catalog={catalog}
            actionKey={`${kind}.snapshot.rollback`}
            target={target}
            path={{ vmid, snapname: s.name }}
            icon={Undo2}
            label={null}
            confirmText={s.name}
            onDone={reload}
          />
        </>
      )}
      emptyText="Nenhum snapshot."
    />
  );
}

export function GuestSnapshotWithRam({ catalog, target, vmid, onDone }) {
  return <ActionButton catalog={catalog} actionKey="qemu.snapshot.create.vmstate" target={target} path={{ vmid }} icon={Camera} onDone={onDone} />;
}

export function GuestFirewall({ kind, catalog, target, vmid }) {
  const [ipset, setIpset] = useState('');
  const base = `/${kind}/${vmid}/firewall`;
  const fw = `firewall.${kind}`;
  return (
    <>
    <div className="px-action-bar">
      <ActionButton catalog={catalog} target={target} actionKey={`${fw}.options.update`} path={{ vmid }} icon={ShieldCheck} />
    </div>
    <ResourceTable
      catalog={catalog}
      target={target}
      readPath={`/${kind}/${vmid}/firewall/rules`}
      title="Regras de firewall"
      rowKey={(r) => r.pos}
      columns={[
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
      ]}
      create={{ action: `firewall.${kind}.rule.create`, path: { vmid }, initialParams: { type: 'in', action: 'ACCEPT', enable: 1 }, label: 'Nova regra' }}
      update={{ action: `firewall.${kind}.rule.update`, path: (r) => ({ vmid, pos: r.pos }) }}
      remove={{ action: `firewall.${kind}.rule.delete`, path: (r) => ({ vmid, pos: r.pos }) }}
      emptyText="Sem regras."
    />
    <ResourceTable
      catalog={catalog} target={target} readPath={`${base}/aliases`} title="Aliases"
      rowKey={(a) => a.name}
      columns={[{ key: 'name', label: 'Nome' }, { key: 'cidr', label: 'CIDR' }, { key: 'comment', label: 'Comentário' }]}
      create={{ action: `${fw}.alias.create`, path: { vmid }, label: 'Novo alias' }}
      update={{ action: `${fw}.alias.update`, path: (a) => ({ vmid, name: a.name }), initialParams: (a) => ({ cidr: a.cidr, comment: a.comment }) }}
      remove={{ action: `${fw}.alias.delete`, path: (a) => ({ vmid, name: a.name }) }}
      emptyText="Sem aliases."
    />
    <ResourceTable
      catalog={catalog} target={target} readPath={`${base}/ipset`} title="IPSets"
      rowKey={(i) => i.name}
      columns={[{ key: 'name', label: 'Nome' }, { key: 'comment', label: 'Comentário' }]}
      create={{ action: `${fw}.ipset.create`, path: { vmid }, label: 'Novo IPSet' }}
      remove={{ action: `${fw}.ipset.delete`, path: (i) => ({ vmid, name: i.name }), confirmText: (i) => i.name }}
      rowActions={(i) => (
        <button type="button" className="btn btn-secondary btn-sm" onClick={() => setIpset(i.name)}>entradas</button>
      )}
      emptyText="Sem IPSets."
    />
    {ipset && (
      <ResourceTable
        catalog={catalog} target={target} readPath={`${base}/ipset/${ipset}`} title={`Entradas de ${ipset}`}
        rowKey={(e) => e.cidr}
        columns={[{ key: 'cidr', label: 'CIDR' }, { key: 'nomatch', label: 'Nomatch' }, { key: 'comment', label: 'Comentário' }]}
        create={{ action: `${fw}.ipset.entry.add`, path: { vmid, name: ipset }, label: 'Adicionar' }}
        update={{ action: `${fw}.ipset.entry.update`, path: (e) => ({ vmid, name: ipset, cidr: e.cidr }), initialParams: (e) => ({ comment: e.comment }) }}
        remove={{ action: `${fw}.ipset.entry.delete`, path: (e) => ({ vmid, name: ipset, cidr: e.cidr }) }}
        emptyText="IPSet vazio."
      />
    )}
    </>
  );
}
