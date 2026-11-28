import React, { useCallback, useEffect, useState } from 'react';
import { ChevronDown, ChevronRight, Cpu, RefreshCw, RotateCw, ShieldOff, Trash2 } from 'lucide-react';
import { Section, EmptyState } from '../../../shared/components/ui';
import { useConfirm, useToast } from '../../../shared/components/ui';
import { useAuth } from '../../auth/context/AuthContext';
import { agentsService } from '../services/agentsService';
import { daysUntil, fmtDate } from './format';
import ImageCachePanel from './ImageCachePanel';
import AgentJobsTable from './AgentJobsTable';
import RotateTokenModal from './RotateTokenModal';

function StatusBadge({ agent }) {
  if (agent.revoked) return <span className="badge badge-danger">revogado</span>;
  if (agent.online) return <span className="badge badge-success">online</span>;
  return <span className="badge badge-secondary">offline</span>;
}

function CertExpiry({ value }) {
  const days = daysUntil(value);
  if (days === null) return '-';
  const cls = days < 0 ? 'text-danger' : days < 7 ? 'text-warning' : '';
  return (
    <span className={cls} title={fmtDate(value)}>
      {new Date(value).toLocaleDateString()} {days < 0 ? '(expirado)' : `(${days} d)`}
    </span>
  );
}

function TokenStatus({ agent }) {
  if (agent.revoked) return <span className="text-muted">invalidado</span>;
  if (!agent.has_token) return <span className="badge badge-danger" title="Inscrito antes dos tokens de agente: reinscreva o nó">sem token</span>;
  const when = agent.token_rotated_at || agent.token_created_at;
  return (
    <div>
      <div className="text-sm" title={fmtDate(when)}>
        {agent.token_rotated_at ? 'rotacionado' : 'criado'} {when ? new Date(when).toLocaleDateString() : ''}
      </div>
      {agent.token_delivery === 'stream_pending' && <span className="badge badge-warning">aguardando confirmação do agente</span>}
      {agent.token_grace_active && (
        <span className="badge badge-info" title="O token anterior ainda é aceito">carência até {fmtDate(agent.token_grace_until)}</span>
      )}
    </div>
  );
}

function AgentsList() {
  const confirm = useConfirm();
  const toast = useToast();
  const { hasAnyPermission } = useAuth();
  const canDelete = hasAnyPermission(['agents.delete']);
  const canWrite = hasAnyPermission(['agents.write']);
  const [rotating, setRotating] = useState(null);
  const [agents, setAgents] = useState(null);
  const [error, setError] = useState('');
  const [open, setOpen] = useState('');

  const load = useCallback(() => {
    agentsService.list()
      .then((list) => { setAgents(Array.isArray(list) ? list : []); setError(''); })
      .catch((e) => { setError(e.message); setAgents((a) => a || []); });
  }, []);

  useEffect(() => {
    load();
    const t = setInterval(load, 15000);
    return () => clearInterval(t);
  }, [load]);

  const revoke = async (a) => {
    const ok = await confirm({
      title: 'Revogar agente',
      message: `O agente do nó ${a.node_name} é desconectado agora e o certificado dele passa a ser recusado. Deploys nesse nó voltam a usar SSH. Para reativar, gere um novo token e reinstale.`,
      confirmLabel: 'Revogar',
      danger: true,
    });
    if (!ok) return;
    try {
      await agentsService.revoke(a.id);
      toast.success('Agente revogado');
      load();
    } catch (e) {
      toast.error(e.message);
    }
  };

  const remove = async (a) => {
    const ok = await confirm({
      title: 'Remover agente',
      message: `Remove o registro do agente revogado do nó ${a.node_name} e o histórico de jobs dele.`,
      confirmLabel: 'Remover',
      danger: true,
    });
    if (!ok) return;
    try {
      await agentsService.remove(a.id);
      toast.success('Agente removido');
      load();
    } catch (e) {
      toast.error(e.message);
    }
  };

  return (
    <Section
      icon={Cpu}
      title="Agentes"
      subtitle="Com o agente online, imagens, templates e deploys do cloud-init nesse nó rodam por ele; sem agente, por SSH."
      actions={<button type="button" className="btn btn-secondary btn-sm" onClick={load}><RefreshCw size={14} /> Atualizar</button>}
    >
      {error && <div className="error-message">{error}</div>}
      {agents && agents.length === 0 && (
        <EmptyState icon={Cpu} title="Nenhum agente inscrito" description="Gere um token na aba Inscrição e rode o comando no nó." />
      )}
      {agents && agents.length > 0 && (
        <div className="table-responsive">
          <table className="table">
            <thead>
              <tr><th></th><th>Nó</th><th>Cluster</th><th>Hostname</th><th>Versão</th><th>Status</th><th>Último contato</th><th>Certificado expira</th><th>Token</th><th></th></tr>
            </thead>
            <tbody>
              {agents.map((a) => (
                <React.Fragment key={a.id}>
                  <tr>
                    <td>
                      <button type="button" className="btn btn-ghost btn-sm" onClick={() => setOpen(open === a.id ? '' : a.id)} title="Detalhes">
                        {open === a.id ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                      </button>
                    </td>
                    <td><strong>{a.node_name || '-'}</strong></td>
                    <td>{a.connection_name || '-'}</td>
                    <td>{a.hostname || '-'}</td>
                    <td>{a.version || '-'}</td>
                    <td><StatusBadge agent={a} /></td>
                    <td>{fmtDate(a.last_seen_at)}{a.last_ip ? <div className="text-muted text-sm">{a.last_ip}</div> : null}</td>
                    <td>{a.revoked ? '-' : <CertExpiry value={a.cert_not_after} />}</td>
                    <td><TokenStatus agent={a} /></td>
                    <td><div className="flex gap-sm">
                      {canWrite && !a.revoked && (
                        <button type="button" className="btn btn-secondary btn-sm" onClick={() => setRotating(a)} title="Rotacionar token">
                          <RotateCw size={14} /> Rotacionar token
                        </button>
                      )}
                      {canDelete && !a.revoked && (
                        <button type="button" className="btn btn-secondary btn-sm px-btn-danger-outline" onClick={() => revoke(a)} title="Revogar">
                          <ShieldOff size={14} /> Revogar
                        </button>
                      )}
                      {canDelete && a.revoked && (
                        <button type="button" className="btn btn-secondary btn-sm px-btn-danger-outline" onClick={() => remove(a)} title="Remover">
                          <Trash2 size={14} />
                        </button>
                      )}
                    </div></td>
                  </tr>
                  {open === a.id && (
                    <tr className="agents-detail">
                      <td colSpan={10}>
                        <div className="text-muted text-sm mb-2">
                          ID {a.id} · serial do certificado {a.cert_serial} · inscrito em {fmtDate(a.created_at)}
                          {a.revoked_at ? ` · revogado em ${fmtDate(a.revoked_at)}` : ''}
                        </div>
                        {!a.revoked && <ImageCachePanel agent={a} />}
                        <h4 className="mt-3">Jobs deste agente</h4>
                        <AgentJobsTable agentId={a.id} limit={20} />
                      </td>
                    </tr>
                  )}
                </React.Fragment>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {rotating && <RotateTokenModal agent={rotating} onClose={() => { setRotating(null); load(); }} onDone={load} />}
    </Section>
  );
}

export default AgentsList;
