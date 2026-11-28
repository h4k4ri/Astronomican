import React from 'react';
import { Play } from 'lucide-react';
import ActionButton from '../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../shared/components/actions/ResourceTable';

const ts = (v) => (v ? new Date(v * 1000).toLocaleString() : '-');

const statusColumns = [
  { key: 'schedule', label: 'Agenda' },
  { key: 'last-run-state', label: 'Último resultado', render: (j) => j['last-run-state'] || '-' },
  { key: 'last-run-endtime', label: 'Última execução', render: (j) => ts(j['last-run-endtime']) },
  { key: 'next-run', label: 'Próxima', render: (j) => ts(j['next-run']) },
  { key: 'comment', label: 'Comentário' },
];

function runButton(catalog, target, actionKey, id, reload) {
  return <ActionButton catalog={catalog} target={target} actionKey={actionKey} path={{ id }} icon={Play} label={null} quick onDone={reload} />;
}

// Sync, verify, prune and tape backup jobs: configuration (/config/*) and
// state (/admin/*) in one table each, with "run now".
function JobsSection({ catalog, target }) {
  return (
    <>
      <ResourceTable
        catalog={catalog} target={target} readPath="/admin/sync" title="Jobs de sincronização"
        rowKey={(j) => j.id}
        columns={[
          { key: 'id', label: 'ID' },
          { key: 'sync-direction', label: 'Direção', render: (j) => j['sync-direction'] || 'pull' },
          { key: 'store', label: 'Datastore local' },
          { key: 'remote', label: 'Remoto', render: (j) => (j.remote ? `${j.remote}:${j['remote-store']}` : j['remote-store'] || '-') },
          ...statusColumns,
        ]}
        create={{ action: 'config.sync.create', label: 'Novo job' }}
        update={{ action: 'config.sync.update', path: (j) => ({ id: j.id }), initialParams: (j) => ({ schedule: j.schedule, comment: j.comment }) }}
        remove={{ action: 'config.sync.delete', path: (j) => ({ id: j.id }), confirmText: (j) => j.id }}
        rowActions={(j, reload) => runButton(catalog, target, 'admin.sync.run', j.id, reload)}
        emptyText="Nenhum job de sincronização."
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/admin/verify" title="Jobs de verificação"
        rowKey={(j) => j.id}
        columns={[{ key: 'id', label: 'ID' }, { key: 'store', label: 'Datastore' }, { key: 'ns', label: 'Namespace' }, ...statusColumns]}
        create={{ action: 'config.verify.create', initialParams: { 'ignore-verified': true, 'outdated-after': 30 }, label: 'Novo job' }}
        update={{ action: 'config.verify.update', path: (j) => ({ id: j.id }), initialParams: (j) => ({ schedule: j.schedule, comment: j.comment }) }}
        remove={{ action: 'config.verify.delete', path: (j) => ({ id: j.id }), confirmText: (j) => j.id }}
        rowActions={(j, reload) => runButton(catalog, target, 'admin.verify.run', j.id, reload)}
        emptyText="Nenhum job de verificação."
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/admin/prune" title="Jobs de poda"
        rowKey={(j) => j.id}
        columns={[
          { key: 'id', label: 'ID' },
          { key: 'store', label: 'Datastore' },
          { key: 'keep', label: 'Retenção', render: (j) => ['last', 'hourly', 'daily', 'weekly', 'monthly', 'yearly']
            .filter((k) => j[`keep-${k}`]).map((k) => `${k}=${j[`keep-${k}`]}`).join(' ') || '-' },
          ...statusColumns,
        ]}
        create={{ action: 'config.prune.create', initialParams: { schedule: 'daily', 'keep-daily': 7, 'keep-weekly': 4 }, label: 'Novo job' }}
        update={{ action: 'config.prune.update', path: (j) => ({ id: j.id }), initialParams: (j) => ({ schedule: j.schedule, comment: j.comment }) }}
        remove={{ action: 'config.prune.delete', path: (j) => ({ id: j.id }), confirmText: (j) => j.id }}
        rowActions={(j, reload) => runButton(catalog, target, 'admin.prune.run', j.id, reload)}
        emptyText="Nenhum job de poda."
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/tape/backup" title="Jobs de backup em fita"
        rowKey={(j) => j.id}
        columns={[{ key: 'id', label: 'ID' }, { key: 'store', label: 'Datastore' }, { key: 'pool', label: 'Media pool' }, { key: 'drive', label: 'Drive' }, ...statusColumns]}
        create={{ action: 'config.tape-backup-job.create', label: 'Novo job' }}
        update={{ action: 'config.tape-backup-job.update', path: (j) => ({ id: j.id }) }}
        remove={{ action: 'config.tape-backup-job.delete', path: (j) => ({ id: j.id }), confirmText: (j) => j.id }}
        rowActions={(j, reload) => runButton(catalog, target, 'tape.backup.run-job', j.id, reload)}
        emptyText="Nenhum job de fita."
      />
      <ResourceTable
        catalog={catalog} target={target} readPath="/config/remote" title="Remotos (outros PBS)"
        rowKey={(r) => r.name}
        columns={[{ key: 'name', label: 'Nome' }, { key: 'host', label: 'Host' }, { key: 'port', label: 'Porta' }, { key: 'auth-id', label: 'Auth ID' }, { key: 'comment', label: 'Comentário' }]}
        create={{ action: 'config.remote.create', label: 'Novo remoto' }}
        update={{ action: 'config.remote.update', path: (r) => ({ name: r.name }), initialParams: (r) => ({ host: r.host, comment: r.comment }) }}
        remove={{ action: 'config.remote.delete', path: (r) => ({ name: r.name }), confirmText: (r) => r.name }}
        emptyText="Nenhum remoto."
      />
    </>
  );
}

export default JobsSection;
