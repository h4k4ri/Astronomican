import React, { useCallback, useEffect, useState } from 'react';
import { Archive, Database, Eraser, FolderPlus, Lock, Pencil, RefreshCw, ShieldCheck, Scissors, StickyNote, Trash2, Unlock } from 'lucide-react';
import { KeyValue, Section, UsageBar, EmptyState } from '../../../shared/components/ui';
import ActionButton from '../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../shared/components/actions/ResourceTable';
import { formatBytes } from '../../../shared/utils/format';
import { pbsService } from '../services/pbsService';

const ts = (v) => (v ? new Date(v * 1000).toLocaleString() : '-');

function snapshotParams(s) {
  return { 'backup-type': s['backup-type'], 'backup-id': s['backup-id'], 'backup-time': s['backup-time'], ...(s.ns ? { ns: s.ns } : {}) };
}

function DatastoreDetail({ catalog, target, store, ns }) {
  const [gc, setGc] = useState(null);
  const [status, setStatus] = useState(null);
  const [error, setError] = useState('');
  const nsParams = ns ? { ns } : undefined;

  const load = useCallback(async () => {
    setError('');
    try {
      const [g, s] = await Promise.all([
        pbsService.read(target, `/admin/datastore/${store}/gc`).catch(() => null),
        pbsService.read(target, `/admin/datastore/${store}/status`, { verbose: 1 }),
      ]);
      setGc(g);
      setStatus(s);
    } catch (err) {
      setError(err.message);
    }
  }, [target.id, store]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    load();
  }, [load]);

  const path = { store };
  return (
    <>
      <Section
        icon={Database}
        title={`Datastore ${store}`}
        subtitle="Coleta de lixo, verificação, poda e configuração."
        actions={(
          <div className="px-action-bar">
            <button type="button" className="btn btn-secondary btn-sm" onClick={load} title="Recarregar"><RefreshCw size={14} /></button>
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.gc" path={path} icon={Eraser} label="Coleta de lixo" quick onDone={load} />
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.verify" path={path} icon={ShieldCheck} label="Verificar" onDone={load} />
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.prune-datastore" path={path} icon={Scissors} label="Podar" onDone={load} />
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.namespace.create" path={path} icon={FolderPlus} label="Namespace" />
            <ActionButton catalog={catalog} target={target} actionKey="config.datastore.update" path={{ name: store }} icon={Pencil} label="Configurar" onDone={load} />
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.mount" path={path} label="Montar" />
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.unmount" path={path} label="Desmontar" />
            <ActionButton catalog={catalog} target={target} actionKey="config.datastore.delete" path={{ name: store }} icon={Trash2} label="Remover" confirmText={store} />
          </div>
        )}
      >
        {error && <div className="error-message">{error}</div>}
        <div className="pbs-grid">
          <div>
            <h4 className="pbs-subtitle">Uso</h4>
            {status ? (
              <>
                <UsageBar used={status.used} total={status.total} />
                <KeyValue items={[
                  ['Total', formatBytes(status.total)],
                  ['Usado', formatBytes(status.used)],
                  ['Livre', formatBytes(status.avail)],
                  ['Grupos', status.counts ? Object.entries(status.counts).map(([k, v]) => `${k}: ${v?.groups ?? 0}/${v?.snapshots ?? 0}`).join(' · ') : '-'],
                ]} />
              </>
            ) : <p className="text-muted">-</p>}
          </div>
          <div>
            <h4 className="pbs-subtitle">Última coleta de lixo</h4>
            {gc ? (
              <KeyValue items={[
                ['Tarefa', gc.upid ? <code className="pbs-upid">{gc.upid}</code> : '-'],
                ['Chunks removidos', gc['removed-chunks']],
                ['Bytes removidos', formatBytes(gc['removed-bytes'])],
                ['Chunks pendentes', gc['pending-chunks']],
                ['Desduplicação', gc['disk-bytes'] ? `${(gc['index-data-bytes'] / gc['disk-bytes']).toFixed(2)}x` : '-'],
                ['Próxima', gc['next-run'] ? ts(gc['next-run']) : gc.schedule || '-'],
              ]} />
            ) : <p className="text-muted">Sem dados.</p>}
          </div>
        </div>
      </Section>

      <ResourceTable
        catalog={catalog} target={target} readPath={`/admin/datastore/${store}/namespace`} title="Namespaces"
        rowKey={(n) => n.ns || '(raiz)'}
        columns={[{ key: 'ns', label: 'Namespace', render: (n) => n.ns || '(raiz)' }, { key: 'comment', label: 'Comentário' }]}
        rowActions={(n) => n.ns && (
          <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.namespace.delete" path={path}
            initialParams={{ ns: n.ns }} icon={Trash2} label={null} confirmText={n.ns} />
        )}
      />

      <ResourceTable
        catalog={catalog} target={target} readPath={`/admin/datastore/${store}/groups`} readParams={nsParams} title="Grupos de backup"
        rowKey={(g) => `${g['backup-type']}/${g['backup-id']}`}
        columns={[
          { key: 'backup-type', label: 'Tipo' },
          { key: 'backup-id', label: 'ID' },
          { key: 'backup-count', label: 'Snapshots' },
          { key: 'last-backup', label: 'Último backup', render: (g) => ts(g['last-backup']) },
          { key: 'owner', label: 'Dono' },
          { key: 'comment', label: 'Comentário' },
        ]}
        rowActions={(g, reload) => {
          const groupParams = { 'backup-type': g['backup-type'], 'backup-id': g['backup-id'], ...(ns ? { ns } : {}) };
          return (
            <>
              <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.prune" path={path} initialParams={{ ...groupParams, 'dry-run': true }} icon={Scissors} label={null} onDone={reload} />
              <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.group-notes.update" path={path} initialParams={groupParams} icon={StickyNote} label={null} onDone={reload} />
              <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.change-owner" path={path} initialParams={groupParams} label="dono" onDone={reload} />
              <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.groups.delete" path={path} initialParams={groupParams} icon={Trash2} label={null}
                confirmText={g['backup-id']} onDone={reload} />
            </>
          );
        }}
        emptyText="Nenhum grupo de backup."
      />

      <ResourceTable
        catalog={catalog} target={target} readPath={`/admin/datastore/${store}/snapshots`} readParams={nsParams} title="Snapshots"
        rowKey={(s) => `${s['backup-type']}/${s['backup-id']}/${s['backup-time']}`}
        transform={(d) => (Array.isArray(d) ? [...d].sort((a, b) => b['backup-time'] - a['backup-time']) : [])}
        columns={[
          { key: 'backup-type', label: 'Tipo' },
          { key: 'backup-id', label: 'ID' },
          { key: 'backup-time', label: 'Data', render: (s) => ts(s['backup-time']) },
          { key: 'size', label: 'Tamanho', render: (s) => formatBytes(s.size) },
          { key: 'verification', label: 'Verificação', render: (s) => s.verification?.state || '-' },
          { key: 'protected', label: 'Protegido', render: (s) => (s.protected ? 'sim' : '-') },
          { key: 'comment', label: 'Comentário' },
        ]}
        rowActions={(s, reload) => (
          <>
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.protected.update" path={path}
              initialParams={{ ...snapshotParams(s), protected: !s.protected }} icon={s.protected ? Unlock : Lock} label={null} onDone={reload} />
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.notes.update" path={path}
              initialParams={snapshotParams(s)} icon={StickyNote} label={null} onDone={reload} />
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.verify" path={path}
              initialParams={snapshotParams(s)} icon={ShieldCheck} label={null} onDone={reload} />
            <ActionButton catalog={catalog} target={target} actionKey="admin.datastore.snapshots.delete" path={path}
              initialParams={snapshotParams(s)} icon={Trash2} label={null} onDone={reload} />
          </>
        )}
        emptyText="Nenhum snapshot."
      />
    </>
  );
}

function DatastoreSection({ catalog, target }) {
  const [usage, setUsage] = useState(null);
  const [error, setError] = useState('');
  const [selected, setSelected] = useState('');
  const [ns, setNs] = useState('');

  const load = useCallback(async () => {
    setError('');
    try {
      const list = await pbsService.read(target, '/status/datastore-usage');
      const arr = Array.isArray(list) ? list : [];
      setUsage(arr);
      setSelected((cur) => cur || arr[0]?.store || '');
    } catch (err) {
      setError(err.message);
      setUsage([]);
    }
  }, [target.id]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    load();
  }, [load]);

  return (
    <>
      <Section
        icon={Archive}
        title="Datastores"
        subtitle="Uso e previsão de lotação de cada datastore."
        actions={(
          <div className="px-action-bar">
            <button type="button" className="btn btn-secondary btn-sm" onClick={load} title="Recarregar"><RefreshCw size={14} /></button>
            <ActionButton catalog={catalog} target={target} actionKey="config.datastore.create" label="Novo datastore" className="btn btn-primary btn-sm" onDone={load} />
          </div>
        )}
      >
        {error && <div className="error-message">{error}</div>}
        {usage === null ? (
          <div className="loading"><div className="spinner"></div></div>
        ) : usage.length === 0 ? (
          <EmptyState icon={Archive} title="Nenhum datastore" description="Crie um datastore ou verifique as permissões do token (Datastore.Audit)." />
        ) : (
          <div className="pbs-stores">
            {usage.map((d) => (
              <button
                type="button"
                key={d.store}
                className={`pbs-store ${selected === d.store ? 'pbs-store--active' : ''}`}
                onClick={() => { setSelected(d.store); setNs(''); }}
              >
                <div className="pbs-store__name"><Database size={14} /> {d.store}</div>
                {d.error ? <div className="text-danger text-sm">{d.error}</div> : <UsageBar used={d.used} total={d.total} compact />}
                <div className="text-muted text-sm">
                  {d['estimated-full-date'] > 0 ? `Cheio em ~${new Date(d['estimated-full-date'] * 1000).toLocaleDateString()}` : 'Sem previsão de lotação'}
                  {d['mount-status'] && d['mount-status'] !== 'nonremovable' ? ` · ${d['mount-status']}` : ''}
                </div>
              </button>
            ))}
          </div>
        )}
      </Section>
      {selected && (
        <>
          <div className="pbs-inline mb-2">
            <label className="text-muted text-sm" htmlFor="pbs-ns">Namespace</label>
            <input id="pbs-ns" className="form-input" placeholder="(raiz)" value={ns} onChange={(e) => setNs(e.target.value.trim())} />
          </div>
          <DatastoreDetail key={`${selected}|${ns}`} catalog={catalog} target={target} store={selected} ns={ns} />
        </>
      )}
    </>
  );
}

export default DatastoreSection;
