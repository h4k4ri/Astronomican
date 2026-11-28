import React, { useState } from 'react';
import { FileText, Square } from 'lucide-react';
import { Modal } from '../../../shared/components/ui';
import ActionButton from '../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../shared/components/actions/ResourceTable';
import TaskProgress from '../../../shared/components/actions/TaskProgress';
import { PBS_NODE } from '../services/pbsService';

const ts = (v) => (v ? new Date(v * 1000).toLocaleString() : '-');

function TasksSection({ catalog, target }) {
  const [errorsOnly, setErrorsOnly] = useState(false);
  const [running, setRunning] = useState(false);
  const [open, setOpen] = useState(null);

  const params = { limit: 100, ...(errorsOnly ? { errors: 1 } : {}), ...(running ? { running: 1 } : {}) };

  return (
    <>
      <div className="pbs-inline mb-2">
        <label className="pbs-check"><input type="checkbox" checked={errorsOnly} onChange={(e) => setErrorsOnly(e.target.checked)} /> Só com erro</label>
        <label className="pbs-check"><input type="checkbox" checked={running} onChange={(e) => setRunning(e.target.checked)} /> Só em execução</label>
      </div>
      <ResourceTable
        catalog={catalog} target={target} readPath={`/nodes/${PBS_NODE}/tasks`} readParams={params} title="Tarefas"
        rowKey={(t) => t.upid}
        columns={[
          { key: 'starttime', label: 'Início', render: (t) => ts(t.starttime) },
          { key: 'endtime', label: 'Fim', render: (t) => ts(t.endtime) },
          { key: 'worker_type', label: 'Tipo' },
          { key: 'worker_id', label: 'Objeto' },
          { key: 'user', label: 'Usuário' },
          { key: 'status', label: 'Status', render: (t) => t.status || 'executando' },
        ]}
        rowActions={(t, reload) => (
          <>
            <button type="button" className="btn btn-secondary btn-sm" title="Log" onClick={() => setOpen(t)}><FileText size={14} /></button>
            {!t.endtime && (
              <ActionButton catalog={catalog} target={target} actionKey="nodes.tasks.delete" path={{ node: PBS_NODE, upid: t.upid }}
                icon={Square} label={null} onDone={reload} />
            )}
          </>
        )}
        emptyText="Nenhuma tarefa."
      />
      {open && (
        <Modal title={`${open.worker_type} ${open.worker_id || ''}`} kicker="Tarefa do PBS" size="lg" onClose={() => setOpen(null)}>
          <TaskProgress target={target} node={open.node || PBS_NODE} upid={open.upid} />
        </Modal>
      )}
    </>
  );
}

export default TasksSection;
