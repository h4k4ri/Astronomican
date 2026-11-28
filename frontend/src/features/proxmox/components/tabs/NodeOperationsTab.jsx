import React, { useState } from 'react';
import { Play, Square, MoveRight, RotateCcw, Power, Wifi, RefreshCw, Settings2, Archive, Award, Database, Pause, Eraser, Upload, Trash2, KeyRound, FileText, Download, Scissors } from 'lucide-react';
import { useActionCatalog } from '../../../../shared/hooks/useActionCatalog';
import ActionButton from '../../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../../shared/components/actions/ResourceTable';
import { formatBytes } from './utils';
import { Tabs, Loading, Section } from '../../../../shared/components/ui';
import '../../../../shared/components/actions/actions.css';

// Services, network, storage, firewall, DNS, time and APT have their own
// node tabs; this one holds what has no other home.
const SUBTABS = [
  { id: 'node', label: 'Ações do nó' },
  { id: 'backup', label: 'Backup' },
  { id: 'ceph', label: 'Ceph' },
  { id: 'replication', label: 'Replicação' },
  { id: 'certificates', label: 'Certificados' },
  { id: 'disks', label: 'Discos' },
  { id: 'system', label: 'Sistema' },
];

function NodeActions({ catalog, target, nodeName }) {
  const common = { catalog, target };
  return (
    <>
      <Section title="Convidados" subtitle="Ações em todas as VMs e containers deste nó">
        <div className="px-action-bar">
          <ActionButton {...common} actionKey="node.startall" icon={Play} />
          <ActionButton {...common} actionKey="node.stopall" icon={Square} confirmText={nodeName} />
          <ActionButton {...common} actionKey="node.migrateall" icon={MoveRight} />
          <ActionButton {...common} actionKey="node.suspendall" icon={Pause} confirmText={nodeName} />
        </div>
      </Section>
      <Section title="Host">
        <div className="px-action-bar">
          <ActionButton {...common} actionKey="node.reboot" icon={RotateCcw} confirmText={nodeName} />
          <ActionButton {...common} actionKey="node.shutdown" icon={Power} confirmText={nodeName} />
          <ActionButton {...common} actionKey="node.wakeonlan" icon={Wifi} quick />
          <ActionButton {...common} actionKey="node.config.update" icon={Settings2} />
        </div>
      </Section>
    </>
  );
}

function BackupPanel({ catalog, target }) {
  return (
    <>
      <div className="px-action-bar">
        <ActionButton catalog={catalog} target={target} actionKey="backup.run" icon={Archive} className="btn btn-primary btn-sm"
          initialParams={{ mode: 'snapshot', compress: 'zstd' }} />
      </div>
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/tasks"
        readParams={{ typefilter: 'vzdump', limit: 50 }}
        title="Backups recentes neste nó"
        rowKey={(t) => t.upid}
        columns={[
          { key: 'starttime', label: 'Início', render: (t) => (t.starttime ? new Date(t.starttime * 1000).toLocaleString() : '-') },
          { key: 'id', label: 'Convidado' },
          { key: 'user', label: 'Usuário' },
          { key: 'status', label: 'Status' },
        ]}
        emptyText="Nenhum backup recente."
      />
    </>
  );
}

function flattenOsds(tree) {
  const out = [];
  const walk = (n) => {
    if (!n) return;
    if (n.type === 'osd') out.push(n);
    (n.children || []).forEach(walk);
  };
  walk(tree?.root || tree);
  return out;
}

function CephPanel({ catalog, target }) {
  return (
    <>
      <div className="px-action-bar">
        {['start', 'stop', 'restart'].map((op) => (
          <ActionButton key={op} catalog={catalog} target={target} actionKey={`ceph.service.${op}`} icon={Database} />
        ))}
        <ActionButton catalog={catalog} target={target} actionKey="ceph.restart-bulk.node" icon={RefreshCw} />
        <ActionButton catalog={catalog} target={target} actionKey="ceph.init" icon={Database} />
      </div>
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/ceph/osd"
        title="OSDs"
        transform={flattenOsds}
        rowKey={(o) => o.id}
        columns={[
          { key: 'name', label: 'OSD' },
          { key: 'host', label: 'Host' },
          { key: 'status', label: 'Status' },
          { key: 'in', label: 'In', render: (o) => (o.in ? 'sim' : 'não') },
          { key: 'device_class', label: 'Classe' },
          { key: 'percent_used', label: 'Uso %', render: (o) => (o.percent_used != null ? `${Number(o.percent_used).toFixed(1)}%` : '-') },
        ]}
        create={{ action: 'ceph.osd.create', label: 'Criar OSD' }}
        remove={{ action: 'ceph.osd.delete', path: (o) => ({ osdid: o.id }), confirmText: (o) => o.name }}
        rowActions={(o, reload) => (
          <>
            <ActionButton catalog={catalog} target={target} actionKey="ceph.osd.in" path={{ osdid: o.id }} label="in" quick onDone={reload} />
            <ActionButton catalog={catalog} target={target} actionKey="ceph.osd.out" path={{ osdid: o.id }} label="out" onDone={reload} />
            <ActionButton catalog={catalog} target={target} actionKey="ceph.osd.scrub" path={{ osdid: o.id }} label="scrub" onDone={reload} />
          </>
        )}
        emptyText="Ceph não configurado neste nó."
      />
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/ceph/pool"
        title="Pools"
        rowKey={(p) => p.pool_name || p.name}
        columns={[
          { key: 'pool_name', label: 'Pool' },
          { key: 'size', label: 'Réplicas' },
          { key: 'min_size', label: 'Mín.' },
          { key: 'pg_num', label: 'PGs' },
          { key: 'bytes_used', label: 'Usado', render: (p) => formatBytes(p.bytes_used) },
        ]}
        create={{ action: 'ceph.pool.create', label: 'Criar pool' }}
        update={{ action: 'ceph.pool.update', path: (p) => ({ name: p.pool_name }) }}
        remove={{ action: 'ceph.pool.delete', path: (p) => ({ name: p.pool_name }), confirmText: (p) => p.pool_name }}
        emptyText="Sem pools."
      />
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/ceph/mon"
        title="Monitores"
        rowKey={(m) => m.name}
        columns={[
          { key: 'name', label: 'Monitor' },
          { key: 'host', label: 'Host' },
          { key: 'addr', label: 'Endereço' },
          { key: 'quorum', label: 'Quórum', render: (m) => (m.quorum ? 'sim' : 'não') },
        ]}
        create={{ action: 'ceph.mon.create', label: 'Criar monitor' }}
        remove={{ action: 'ceph.mon.delete', path: (m) => ({ monid: m.name }), confirmText: (m) => m.name }}
        emptyText="Sem monitores."
      />
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/ceph/mgr"
        title="Managers"
        rowKey={(m) => m.name}
        columns={[
          { key: 'name', label: 'Manager' },
          { key: 'host', label: 'Host' },
          { key: 'state', label: 'Estado' },
          { key: 'addr', label: 'Endereço' },
        ]}
        create={{ action: 'ceph.mgr.create', label: 'Criar manager' }}
        remove={{ action: 'ceph.mgr.delete', path: (m) => ({ monid: m.name }), confirmText: (m) => m.name }}
        emptyText="Sem managers."
      />
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/ceph/fs"
        title="CephFS"
        rowKey={(f) => f.name}
        columns={[
          { key: 'name', label: 'Nome' },
          { key: 'metadata_pool', label: 'Pool de metadados' },
          { key: 'data_pool', label: 'Pool de dados' },
        ]}
        create={{ action: 'ceph.fs.create', label: 'Criar CephFS' }}
        remove={{ action: 'ceph.fs.delete', path: (f) => ({ name: f.name }), confirmText: (f) => f.name }}
        emptyText="Sem CephFS."
      />
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/ceph/mds"
        title="Servidores de metadados (MDS)"
        rowKey={(m) => m.name}
        columns={[
          { key: 'name', label: 'MDS' },
          { key: 'host', label: 'Host' },
          { key: 'state', label: 'Estado' },
          { key: 'addr', label: 'Endereço' },
        ]}
        create={{ action: 'ceph.mds.create', label: 'Criar MDS' }}
        remove={{ action: 'ceph.mds.delete', path: (m) => ({ name: m.name }), confirmText: (m) => m.name }}
        emptyText="Sem MDS."
      />
    </>
  );
}

function ReplicationPanel({ catalog, target }) {
  return (
    <ResourceTable
      catalog={catalog}
      target={target}
      readPath="/replication"
      title="Jobs de replicação deste nó"
      rowKey={(j) => j.id}
      columns={[
        { key: 'id', label: 'Job' },
        { key: 'guest', label: 'Convidado' },
        { key: 'target', label: 'Destino' },
        { key: 'schedule', label: 'Agenda' },
        { key: 'last_sync', label: 'Último sync', render: (j) => (j.last_sync ? new Date(j.last_sync * 1000).toLocaleString() : '-') },
        { key: 'fail_count', label: 'Falhas' },
        { key: 'error', label: 'Erro' },
      ]}
      rowActions={(j, reload) => (
        <ActionButton catalog={catalog} target={target} actionKey="replication.run" path={{ id: j.id }} icon={RefreshCw} label={null} quick onDone={reload} />
      )}
      emptyText="Nenhum job de replicação."
    />
  );
}

function CertificatesPanel({ catalog, target }) {
  return (
    <>
      <div className="px-action-bar">
        <ActionButton catalog={catalog} target={target} actionKey="acme.cert.order" icon={Award} />
        <ActionButton catalog={catalog} target={target} actionKey="acme.cert.renew" icon={Award} />
        <ActionButton catalog={catalog} target={target} actionKey="acme.cert.revoke" icon={Trash2} />
        <ActionButton catalog={catalog} target={target} actionKey="cert.custom.upload" icon={Upload} />
        <ActionButton catalog={catalog} target={target} actionKey="cert.custom.delete" icon={Trash2} />
      </div>
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/certificates/info"
        title="Certificados do nó"
        rowKey={(c) => c.filename}
        columns={[
          { key: 'filename', label: 'Arquivo' },
          { key: 'subject', label: 'Assunto' },
          { key: 'issuer', label: 'Emissor' },
          { key: 'notafter', label: 'Válido até', render: (c) => (c.notafter ? new Date(c.notafter * 1000).toLocaleDateString() : '-') },
          { key: 'fingerprint', label: 'Fingerprint SHA-256' },
        ]}
      />
    </>
  );
}

const lvmGroups = (tree) => (tree?.children || []).map((vg) => ({ ...vg, pvs: (vg.children || []).map((pv) => pv.name).join(', ') }));

function DisksPanel({ catalog, target }) {
  const common = { catalog, target };
  return (
    <>
      <ResourceTable
        {...common} readPath="/disks/list" title="Discos físicos"
        rowKey={(d) => d.devpath}
        columns={[
          { key: 'devpath', label: 'Dispositivo' },
          { key: 'type', label: 'Tipo' },
          { key: 'size', label: 'Tamanho', render: (d) => formatBytes(d.size) },
          { key: 'model', label: 'Modelo' },
          { key: 'used', label: 'Uso' },
          { key: 'gpt', label: 'GPT', render: (d) => (d.gpt ? 'sim' : 'não') },
          { key: 'health', label: 'Saúde' },
        ]}
        rowActions={(d, reload) => (
          <>
            <ActionButton {...common} actionKey="disk.initgpt" initialParams={{ disk: d.devpath }} label="GPT" confirmText={d.devpath} onDone={reload} />
            <ActionButton {...common} actionKey="disk.wipe" initialParams={{ disk: d.devpath }} icon={Eraser} label={null} confirmText={d.devpath} onDone={reload} />
          </>
        )}
      />
      <ResourceTable
        {...common} readPath="/disks/zfs" title="Pools ZFS"
        rowKey={(z) => z.name}
        columns={[
          { key: 'name', label: 'Pool' },
          { key: 'size', label: 'Tamanho', render: (z) => formatBytes(z.size) },
          { key: 'alloc', label: 'Alocado', render: (z) => formatBytes(z.alloc) },
          { key: 'free', label: 'Livre', render: (z) => formatBytes(z.free) },
          { key: 'health', label: 'Saúde' },
        ]}
        create={{ action: 'disk.zfs.create', initialParams: { raidlevel: 'single', compression: 'on', ashift: 12, add_storage: 1 }, label: 'Criar pool ZFS' }}
        remove={{ action: 'disk.zfs.delete', path: (z) => ({ name: z.name }), confirmText: (z) => z.name }}
        emptyText="Nenhum pool ZFS."
      />
      <ResourceTable
        {...common} readPath="/disks/lvm" title="Volume groups LVM" transform={lvmGroups}
        rowKey={(v) => v.name}
        columns={[
          { key: 'name', label: 'VG' },
          { key: 'size', label: 'Tamanho', render: (v) => formatBytes(v.size) },
          { key: 'free', label: 'Livre', render: (v) => formatBytes(v.free) },
          { key: 'pvs', label: 'Volumes físicos' },
        ]}
        create={{ action: 'disk.lvm.create', initialParams: { add_storage: 1 }, label: 'Criar VG' }}
        remove={{ action: 'disk.lvm.delete', path: (v) => ({ name: v.name }), confirmText: (v) => v.name }}
        emptyText="Nenhum volume group."
      />
      <ResourceTable
        {...common} readPath="/disks/lvmthin" title="Thin pools LVM"
        rowKey={(t) => `${t.vg}/${t.lv}`}
        columns={[
          { key: 'lv', label: 'Thin pool' },
          { key: 'vg', label: 'VG' },
          { key: 'lv_size', label: 'Tamanho', render: (t) => formatBytes(t.lv_size) },
          { key: 'used', label: 'Usado', render: (t) => formatBytes(t.used) },
        ]}
        create={{ action: 'disk.lvmthin.create', initialParams: { add_storage: 1 }, label: 'Criar thin pool' }}
        rowActions={(t, reload) => (
          <ActionButton {...common} actionKey="disk.lvmthin.delete" path={{ name: t.lv }} initialParams={{ 'volume-group': t.vg }} icon={Trash2} label={null} confirmText={t.lv} onDone={reload} />
        )}
        emptyText="Nenhum thin pool."
      />
      <ResourceTable
        {...common} readPath="/disks/directory" title="Diretórios montados"
        rowKey={(d) => d.path}
        columns={[
          { key: 'path', label: 'Caminho' },
          { key: 'device', label: 'Dispositivo' },
          { key: 'type', label: 'Sistema de arquivos' },
          { key: 'options', label: 'Opções' },
        ]}
        create={{ action: 'disk.directory.create', initialParams: { filesystem: 'ext4', add_storage: 1 }, label: 'Criar diretório' }}
        remove={{ action: 'disk.directory.delete', path: (d) => ({ name: String(d.path).split('/').pop() }), confirmText: (d) => d.path }}
        emptyText="Nenhum diretório."
      />
    </>
  );
}

function SystemPanel({ catalog, target }) {
  const common = { catalog, target };
  return (
    <>
      <Section title="Assinatura">
        <div className="px-action-bar">
          <ActionButton {...common} actionKey="node.subscription.set" icon={KeyRound} />
          <ActionButton {...common} actionKey="node.subscription.check" icon={RefreshCw} quick />
          <ActionButton {...common} actionKey="node.subscription.delete" icon={Trash2} />
        </div>
      </Section>
      <Section title="Sistema">
        <div className="px-action-bar">
          <ActionButton {...common} actionKey="node.hosts.update" icon={FileText} />
          <ActionButton {...common} actionKey="node.apt.repository.add" icon={Download} />
          <ActionButton {...common} actionKey="node.apt.repository.toggle" icon={Settings2} />
          <ActionButton {...common} actionKey="storage.template.download" icon={Download} />
        </div>
      </Section>
      <ResourceTable
        {...common} readPath="/tasks" readParams={{ source: 'active' }} title="Tarefas em execução"
        rowKey={(t) => t.upid}
        columns={[
          { key: 'type', label: 'Tipo' },
          { key: 'id', label: 'Alvo' },
          { key: 'user', label: 'Usuário' },
          { key: 'starttime', label: 'Início', render: (t) => (t.starttime ? new Date(t.starttime * 1000).toLocaleString() : '-') },
        ]}
        rowActions={(t, reload) => (
          <ActionButton {...common} actionKey="node.task.stop" path={{ upid: t.upid }} icon={Square} label="parar" onDone={reload} />
        )}
        emptyText="Nenhuma tarefa em execução."
      />
      <ResourceTable
        {...common} readPath="/storage" readParams={{ content: 'backup' }} title="Storages de backup"
        rowKey={(s) => s.storage}
        columns={[
          { key: 'storage', label: 'Storage' },
          { key: 'type', label: 'Tipo' },
          { key: 'used', label: 'Usado', render: (s) => formatBytes(s.used) },
          { key: 'avail', label: 'Livre', render: (s) => formatBytes(s.avail) },
        ]}
        rowActions={(s, reload) => (
          <ActionButton {...common} actionKey="backup.prune" path={{ storage: s.storage }} icon={Scissors} label="podar" confirmText={s.storage} onDone={reload} />
        )}
        emptyText="Nenhum storage de backup."
      />
    </>
  );
}

function NodeOperationsTab({ nodeId, connectionId, nodeName }) {
  const catalog = useActionCatalog();
  const [sub, setSub] = useState('node');
  if (!nodeId) return null;
  const target = { type: 'node', id: nodeId, connectionId };
  const props = { catalog, target, nodeName };

  return (
    <div>
      <Tabs items={SUBTABS} value={sub} onChange={setSub} className="mb-4" />
      {catalog.loading ? (
        <Loading />
      ) : (
        <>
          {sub === 'node' && <NodeActions {...props} />}
          {sub === 'backup' && <BackupPanel {...props} />}
          {sub === 'ceph' && <CephPanel {...props} />}
          {sub === 'replication' && <ReplicationPanel {...props} />}
          {sub === 'certificates' && <CertificatesPanel {...props} />}
          {sub === 'disks' && <DisksPanel {...props} />}
          {sub === 'system' && <SystemPanel {...props} />}
        </>
      )}
    </div>
  );
}

export default NodeOperationsTab;
