import React, { useCallback, useEffect, useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { agentsService } from '../services/agentsService';
import { fmtDate } from './format';

const JOB_LABELS = {
  image_download: 'Baixar imagem',
  image_list: 'Listar cache',
  image_delete: 'Apagar imagem',
  template_create: 'Criar template',
  template_delete: 'Apagar template',
  vm_deploy: 'Deploy de VM',
  vm_power: 'Ligar/desligar VM',
  vm_delete: 'Apagar VM',
};

const STATUS_BADGE = {
  completed: 'badge-success',
  failed: 'badge-danger',
  running: 'badge-info',
  pending: 'badge-warning',
};

/** Jobs dispatched to agents; agentId filters to one agent. */
function AgentJobsTable({ agentId = '', limit = 50 }) {
  const [jobs, setJobs] = useState([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const load = useCallback(() => {
    setLoading(true);
    agentsService.jobs(agentId, limit)
      .then((list) => { setJobs(Array.isArray(list) ? list : []); setError(''); })
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false));
  }, [agentId, limit]);

  useEffect(() => {
    load();
    const t = setInterval(load, 10000);
    return () => clearInterval(t);
  }, [load]);

  return (
    <div>
      <div className="flex gap-sm mb-2" style={{ justifyContent: 'flex-end' }}>
        <button type="button" className="btn btn-secondary btn-sm" onClick={load} disabled={loading} title="Atualizar">
          <RefreshCw size={14} /> Atualizar
        </button>
      </div>
      {error && <div className="error-message">{error}</div>}
      <div className="table-responsive">
        <table className="table">
          <thead>
            <tr><th>Criado</th>{!agentId && <th>Nó</th>}<th>Tipo</th><th>Status</th><th>Etapa</th><th>Progresso</th><th>Mensagem</th></tr>
          </thead>
          <tbody>
            {jobs.map((j) => (
              <tr key={j.id}>
                <td>{fmtDate(j.created_at)}</td>
                {!agentId && <td>{j.node_name || '-'}</td>}
                <td>{JOB_LABELS[j.type] || j.type}</td>
                <td><span className={`badge ${STATUS_BADGE[j.status] || 'badge-secondary'}`}>{j.status}</span></td>
                <td>{j.stage || '-'}</td>
                <td>{j.progress}%</td>
                <td className="agents-msg">
                  {j.error_message ? <span className="text-danger">{j.error_message}</span> : (j.message || '-')}
                  {j.upid && <div className="text-muted text-sm agents-mono">{j.upid}</div>}
                </td>
              </tr>
            ))}
            {jobs.length === 0 && <tr><td colSpan={agentId ? 6 : 7} className="text-muted">Nenhum job.</td></tr>}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export default AgentJobsTable;
