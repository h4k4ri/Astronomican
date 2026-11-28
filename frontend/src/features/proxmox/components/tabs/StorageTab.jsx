import React, { useCallback, useEffect, useState } from 'react';
import { Download, FolderOpen } from 'lucide-react';
import { useActionCatalog } from '../../../../shared/hooks/useActionCatalog';
import ActionButton from '../../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../../shared/components/actions/ResourceTable';
import { UsageBar } from '../../../../shared/components/ui';
import { pveService } from '../../../../shared/services/pveService';
import { formatAge, formatBytes, formatDateTime } from '../../../../shared/utils/format';

const BACKUP_AGE_WARN = 2 * 86400;

function usage(s) {
  if (!s.total) return '—';
  return <UsageBar used={s.used} total={s.total} />;
}

const hasBackupContent = (s) => String(s.content || '').split(',').includes('backup');

/** Newest backup per backup-capable storage: { [storage]: { ctime, count } | { error } }. */
function useBackupAges(nodeId, storages) {
  const [ages, setAges] = useState({});
  const key = storages.filter((s) => hasBackupContent(s) && s.active).map((s) => s.storage).join(',');

  useEffect(() => {
    if (!nodeId || !key) return undefined;
    let cancelled = false;
    key.split(',').forEach((name) => {
      pveService
        .readNode(nodeId, `/storage/${name}/content`, { content: 'backup' })
        .then((list) => {
          const items = Array.isArray(list) ? list : [];
          const ctime = items.reduce((max, v) => Math.max(max, Number(v.ctime) || 0), 0);
          if (!cancelled) setAges((a) => ({ ...a, [name]: { ctime, count: items.length } }));
        })
        .catch(() => !cancelled && setAges((a) => ({ ...a, [name]: { error: true } })));
    });
    return () => {
      cancelled = true;
    };
  }, [nodeId, key]);

  return ages;
}

function BackupAge({ storage, ages }) {
  if (!hasBackupContent(storage)) return <span className="text-muted">—</span>;
  const info = ages[storage.storage];
  if (!storage.active) return <span className="text-muted">inativo</span>;
  if (!info) return <span className="text-muted">…</span>;
  if (info.error) return <span className="text-muted">indisponível</span>;
  if (!info.ctime) return <span className="badge badge-warning">nenhum backup</span>;
  const old = Date.now() / 1000 - info.ctime > BACKUP_AGE_WARN;
  return (
    <span title={`${formatDateTime(info.ctime)} · ${info.count} arquivo(s)`} className={old ? 'text-warning' : ''}>
      {formatAge(info.ctime)}
      <span className="text-muted text-xs"> · {info.count}</span>
    </span>
  );
}

function StorageTab({ nodeId, connectionId }) {
  const catalog = useActionCatalog();
  const target = { type: 'node', id: nodeId, connectionId };
  const [selected, setSelected] = useState('');
  const [storages, setStorages] = useState([]);
  const ages = useBackupAges(nodeId, storages);
  const captureStorages = useCallback((data) => {
    const list = Array.isArray(data) ? data : [];
    setStorages(list);
    return list;
  }, []);

  return (
    <>
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/storage"
        title="Storages"
        rowKey={(s) => s.storage}
        transform={captureStorages}
        columns={[
          { key: 'storage', label: 'Storage', render: (s) => <code>{s.storage}</code> },
          { key: 'type', label: 'Tipo' },
          { key: 'content', label: 'Conteúdo' },
          { key: 'shared', label: 'Compartilhado', render: (s) => (s.shared ? 'sim' : 'não') },
          { key: 'enabled', label: 'Habilitado', render: (s) => <span className={`badge ${s.enabled === 0 ? 'badge-secondary' : 'badge-success'}`}>{s.enabled === 0 ? 'não' : 'sim'}</span> },
          { key: 'active', label: 'Ativo', render: (s) => <span className={`badge ${s.active ? 'badge-success' : 'badge-secondary'}`}>{s.active ? 'sim' : 'não'}</span> },
          { key: 'used', label: 'Uso', render: usage },
          { key: 'avail', label: 'Disponível', render: (s) => (s.total ? formatBytes(s.avail) : '—') },
          { key: 'backup', label: 'Último backup', render: (s) => <BackupAge storage={s} ages={ages} /> },
        ]}
        rowActions={(s) => (
          <>
            <button type="button" className={`btn btn-secondary btn-sm ${selected === s.storage ? 'is-active' : ''}`}
              onClick={() => setSelected(s.storage)} title="Ver conteúdo" aria-label={`Ver conteúdo de ${s.storage}`}>
              <FolderOpen size={14} />
            </button>
            <ActionButton catalog={catalog} target={target} actionKey="storage.download_url" path={{ storage: s.storage }} icon={Download} label={null} />
            <ActionButton catalog={catalog} target={target} actionKey="storage.oci.pull" path={{ storage: s.storage }} label="OCI" />
          </>
        )}
        emptyText="Nenhum storage neste nó."
      />
      {selected && (
        <ResourceTable
          catalog={catalog}
          target={target}
          readPath={`/storage/${selected}/content`}
          title={`Conteúdo de ${selected}`}
          rowKey={(v) => v.volid}
          columns={[
            { key: 'volid', label: 'Volume', render: (v) => <code>{v.volid}</code> },
            { key: 'content', label: 'Tipo' },
            { key: 'format', label: 'Formato' },
            { key: 'size', label: 'Tamanho', render: (v) => formatBytes(v.size) },
            { key: 'vmid', label: 'VMID' },
            { key: 'protected', label: 'Protegido', render: (v) => (v.protected ? 'sim' : '—') },
            { key: 'notes', label: 'Notas' },
          ]}
          create={{ action: 'storage.content.allocate', path: { storage: selected }, label: 'Alocar volume' }}
          update={{ action: 'storage.content.update', path: (v) => ({ storage: selected, volume: v.volid }), initialParams: (v) => ({ notes: v.notes }) }}
          remove={{ action: 'storage.content.delete', path: (v) => ({ storage: selected, volume: v.volid }), confirmText: (v) => v.volid }}
          rowActions={(v, reload) => (
            <ActionButton catalog={catalog} target={target} actionKey="storage.content.copy" path={{ storage: selected, volume: v.volid }} label="copiar" onDone={reload} />
          )}
          emptyText="Storage vazio."
        />
      )}
    </>
  );
}

export default StorageTab;
