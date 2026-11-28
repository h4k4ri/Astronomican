import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Copy, KeyRound, Trash2 } from 'lucide-react';
import { Section } from '../../../shared/components/ui';
import { useConfirm, useToast } from '../../../shared/components/ui';
import { useAuth } from '../../auth/context/AuthContext';
import { agentsService, buildInstallCommand } from '../services/agentsService';
import { fmtDate } from './format';

function CopyBlock({ label, text }) {
  const toast = useToast();
  const copy = () => {
    navigator.clipboard?.writeText(text).then(() => toast.success('Copiado'), () => toast.error('Não foi possível copiar'));
  };
  return (
    <div className="mt-2">
      <div className="flex gap-sm" style={{ alignItems: 'center', justifyContent: 'space-between' }}>
        <span className="text-sm"><strong>{label}</strong></span>
        <button type="button" className="btn btn-secondary btn-sm" onClick={copy}><Copy size={14} /> Copiar</button>
      </div>
      <pre className="px-task__log agents-command">{text}</pre>
    </div>
  );
}

function tokenState(t) {
  if (t.used_at) return <span className="badge badge-secondary">usado</span>;
  if (new Date(t.expires_at) < new Date()) return <span className="badge badge-warning">expirado</span>;
  return <span className="badge badge-success">válido</span>;
}

/** One-time enrollment tokens and the install command for a node. */
function EnrollmentSection({ ca }) {
  const confirm = useConfirm();
  const toast = useToast();
  const { hasAnyPermission } = useAuth();
  const canWrite = hasAnyPermission(['agents.write']);
  const canDelete = hasAnyPermission(['agents.delete']);
  const [nodes, setNodes] = useState([]);
  const [tokens, setTokens] = useState([]);
  const [nodeId, setNodeId] = useState('');
  const [ttl, setTtl] = useState(60);
  const [created, setCreated] = useState(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    agentsService.listTokens().then((l) => setTokens(Array.isArray(l) ? l : [])).catch((e) => setError(e.message));
  }, []);

  useEffect(() => {
    load();
    agentsService.listNodes()
      .then((l) => setNodes((Array.isArray(l) ? l : []).slice().sort((a, b) => (a.node_name || '').localeCompare(b.node_name || ''))))
      .catch((e) => setError(`Não foi possível listar os nós: ${e.message}`));
  }, [load]);

  const create = async (e) => {
    e.preventDefault();
    if (!nodeId) return;
    setBusy(true);
    setError('');
    try {
      const res = await agentsService.createToken(nodeId, Number(ttl));
      setCreated({ ...res, node: nodes.find((n) => n.id === nodeId) });
      load();
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  const remove = async (t) => {
    const ok = await confirm({ title: 'Remover token', message: 'O token deixa de poder ser usado para inscrever um agente.', confirmLabel: 'Remover', danger: true });
    if (!ok) return;
    try {
      await agentsService.deleteToken(t.id);
      load();
    } catch (err) {
      toast.error(err.message);
    }
  };

  const installCommand = useMemo(() => {
    if (!created) return '';
    return buildInstallCommand({
      origin: window.location.origin,
      dist: ca?.dist || {},
      server: created.server,
      token: created.token,
      fingerprint: created.ca_fingerprint,
    });
  }, [created, ca]);

  const distMissing = ca && !(ca.dist && ca.dist['astronomican-agent-linux-amd64'] && ca.dist['install.sh']);

  return (
    <>
      {canWrite && (
        <Section icon={KeyRound} title="Novo token de inscrição" subtitle="Token de uso único, ligado a um nó. Inscrever de novo um nó revoga o agente anterior.">
          <form className="agents-form" onSubmit={create}>
            <label>
              <span className="text-sm">Nó</span>
              <select className="form-input" value={nodeId} onChange={(e) => setNodeId(e.target.value)} required>
                <option value="">Selecione…</option>
                {nodes.map((n) => <option key={n.id} value={n.id}>{n.node_name}{n.connection_name ? ` (${n.connection_name})` : ''}</option>)}
              </select>
            </label>
            <label style={{ minWidth: 120 }}>
              <span className="text-sm">Validade (min)</span>
              <input className="form-input" type="number" min={5} max={1440} value={ttl} onChange={(e) => setTtl(e.target.value)} />
            </label>
            <button type="submit" className="btn btn-primary btn-sm" disabled={busy || !nodeId}>Gerar token</button>
          </form>
          {error && <div className="error-message mt-2">{error}</div>}

          {created && (
            <div className="px-token-reveal mt-3">
              <strong>Copie agora: o token não será exibido de novo.</strong>
              <div className="text-sm mt-1">
                Nó <strong>{created.node?.node_name || created.enrollment?.node_id}</strong> · expira em {fmtDate(created.enrollment?.expires_at)}
              </div>
              {installCommand && <CopyBlock label="Instalar e inscrever (rode como root no nó)" text={installCommand} />}
              {distMissing && (
                <div className="text-warning text-sm">
                  O binário do agente não está disponível neste servidor (AGENT_DIST_DIR); gere com <code>make agent</code> e copie
                  <code> dist/agent/</code> para o nó, ou use o comando abaixo com o binário já instalado.
                </div>
              )}
              <CopyBlock label="Só inscrever (binário já instalado)" text={created.enroll_command} />
              <div className="text-sm text-muted mt-2">
                Fingerprint da CA: <code className="agents-mono">{created.ca_fingerprint}</code>. O agente recusa o servidor se a CA não bater.
                Libere a porta do gateway ({created.server}) do nó para o Astronomican; nada precisa ser aberto no nó.
              </div>
              <div className="text-sm text-muted mt-2">
                Este é o token de <strong>inscrição</strong> (uso único, <code>pxa_…</code>). Na inscrição o Astronomican gera o
                <strong> token próprio do agente</strong> (<code>psa_…</code>), que o nó grava em
                <code> /etc/astronomican-agent/agent-token.secret</code> (modo 0600, root) e envia em toda conexão junto com o
                certificado. Ele não aparece aqui; para trocá-lo use “Rotacionar token” na aba Agentes.
              </div>
            </div>
          )}
        </Section>
      )}

      <Section icon={KeyRound} title="Tokens">
        <div className="table-responsive">
          <table className="table">
            <thead><tr><th>Prefixo</th><th>Nó</th><th>Criado</th><th>Expira</th><th>Estado</th><th>Usado em</th><th></th></tr></thead>
            <tbody>
              {tokens.map((t) => (
                <tr key={t.id}>
                  <td><code>{t.token_prefix}…</code></td>
                  <td>{t.node_name || '-'}</td>
                  <td>{fmtDate(t.created_at)}</td>
                  <td>{fmtDate(t.expires_at)}</td>
                  <td>{tokenState(t)}</td>
                  <td>{fmtDate(t.used_at)}</td>
                  <td>
                    {canDelete && !t.used_at && (
                      <button type="button" className="btn btn-secondary btn-sm px-btn-danger-outline" onClick={() => remove(t)} title="Remover">
                        <Trash2 size={14} />
                      </button>
                    )}
                  </td>
                </tr>
              ))}
              {tokens.length === 0 && <tr><td colSpan={7} className="text-muted">Nenhum token.</td></tr>}
            </tbody>
          </table>
        </div>
      </Section>
    </>
  );
}

export default EnrollmentSection;
