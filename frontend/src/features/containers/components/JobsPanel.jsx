import React, { useMemo, useState } from 'react';
import { ListChecks, Trash2, ChevronDown, ChevronRight, XCircle } from 'lucide-react';
import TaskProgress from '../../../shared/components/actions/TaskProgress';
import { EmptyState, Section } from '../../../shared/components/ui';

const STATE_BADGE = {
  pending: ['badge-secondary', 'enviando'],
  running: ['badge-info', 'executando'],
  ok: ['badge-success', 'concluída'],
  failed: ['badge-danger', 'falhou'],
};

const fmt = (iso) => {
  try {
    return new Date(iso).toLocaleString('pt-BR');
  } catch {
    return iso;
  }
};

function JobRow({ job, onUpdate }) {
  const [open, setOpen] = useState(job.state === 'running' || job.state === 'pending');
  const [cls, label] = STATE_BADGE[job.state] || STATE_BADGE.pending;
  const target = { type: 'node', id: job.nodeId, connectionId: job.connectionId };
  return (
    <li className="ct-job">
      <button type="button" className="ct-job__head" onClick={() => setOpen((v) => !v)} aria-expanded={open}>
        {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
        <span className="ct-job__title">{job.label}</span>
        <span className="text-muted text-xs">{job.node}</span>
        <span className={`badge ${cls}`}>{label}</span>
      </button>
      {(open || job.state === 'running') && (
        // A running task stays mounted while collapsed so its state keeps updating.
        <div className="ct-job__body" hidden={!open}>
          {job.error && (
            <div className="ct-alert ct-alert--danger"><XCircle size={14} /> {job.error}</div>
          )}
          {job.upid && (
            <TaskProgress
              target={target}
              node={job.node}
              upid={job.upid}
              onFinished={(s) => {
                const ok = s.exitstatus === 'OK' || String(s.exitstatus || '').startsWith('WARNINGS');
                if (job.state !== (ok ? 'ok' : 'failed')) onUpdate(job.id, { state: ok ? 'ok' : 'failed', error: ok ? '' : s.exitstatus });
              }}
            />
          )}
        </div>
      )}
    </li>
  );
}

/** Task list, with bulk deploys grouped and a progress bar per batch. */
function JobsPanel({ jobs, onUpdate, onClear }) {
  const groups = useMemo(() => {
    const map = new Map();
    jobs.forEach((j) => {
      const key = j.batchId || j.id;
      if (!map.has(key)) map.set(key, { key, title: j.batchLabel || j.label, at: j.at, jobs: [] });
      map.get(key).jobs.push(j);
    });
    return [...map.values()];
  }, [jobs]);

  return (
    <Section
      icon={ListChecks}
      title="Tarefas"
      subtitle="Criações e downloads disparados nesta página, acompanhados pelo UPID no Proxmox."
      actions={
        jobs.length > 0 && (
          <button type="button" className="btn btn-secondary btn-sm" onClick={onClear}>
            <Trash2 size={14} /> Limpar concluídas
          </button>
        )
      }
    >
      {groups.length === 0 ? (
        <EmptyState icon={ListChecks} title="Nenhuma tarefa ainda" description="Crie um container ou baixe um template para acompanhar o progresso aqui." />
      ) : (
        <div className="ct-batches">
          {groups.map((g) => {
            const done = g.jobs.filter((j) => j.state === 'ok').length;
            const failed = g.jobs.filter((j) => j.state === 'failed').length;
            const total = g.jobs.length;
            const pct = Math.round(((done + failed) / total) * 100);
            return (
              <div key={g.key} className="ct-batch">
                <div className="ct-batch__head">
                  <strong>{g.title}</strong>
                  <span className="text-muted text-xs">{fmt(g.at)}</span>
                  <span className="text-sm">
                    {done}/{total} concluídas{failed > 0 && <span className="text-danger"> · {failed} com falha</span>}
                  </span>
                </div>
                {total > 1 && (
                  <div className="ct-progress" aria-label={`${pct}%`}>
                    <div className={`ct-progress__bar ${failed ? 'ct-progress__bar--warn' : ''}`} style={{ width: `${pct}%` }} />
                  </div>
                )}
                <ul className="ct-jobs">
                  {g.jobs.map((j) => <JobRow key={j.id} job={j} onUpdate={onUpdate} />)}
                </ul>
              </div>
            );
          })}
        </div>
      )}
    </Section>
  );
}

export default JobsPanel;
