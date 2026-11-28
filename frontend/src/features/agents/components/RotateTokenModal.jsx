import React, { useState } from 'react';
import { Copy, RotateCw } from 'lucide-react';
import { Modal, useToast } from '../../../shared/components/ui';
import { agentsService } from '../services/agentsService';
import { fmtDate } from './format';

/**
 * Rotates an agent's token. The new token is shown once, with the command to
 * store it on the node. When the agent is online the server also pushes it
 * over the agent's stream (the agent writes the file and acknowledges).
 */
function RotateTokenModal({ agent, onClose, onDone }) {
  const toast = useToast();
  const [grace, setGrace] = useState(15);
  const [deliver, setDeliver] = useState(true);
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState(null);
  const [error, setError] = useState('');

  const rotate = async (e) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      const res = await agentsService.rotateToken(agent.id, { graceMinutes: grace, deliver });
      setResult(res);
      onDone?.();
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  const copy = (text) => navigator.clipboard?.writeText(text).then(() => toast.success('Copiado'), () => toast.error('Não foi possível copiar'));

  return (
    <Modal kicker="Agents" title={`Rotacionar token — ${agent.node_name}`} onClose={onClose}>
      {!result && (
        <form onSubmit={rotate}>
          <p className="text-sm">
            Gera um novo token para o agente. O token atual continua valendo durante o período de carência, para dar tempo de
            atualizar o arquivo no nó.
          </p>
          <div className="agents-form mt-2">
            <label style={{ minWidth: 160 }}>
              <span className="text-sm">Carência (minutos)</span>
              <input className="form-input" type="number" min={1} max={1440} value={grace} onChange={(e) => setGrace(e.target.value)} />
            </label>
            <label style={{ flexDirection: 'row', alignItems: 'center', gap: 8 }}>
              <input type="checkbox" checked={deliver} onChange={(e) => setDeliver(e.target.checked)} disabled={!agent.online} />
              <span className="text-sm">Entregar pelo canal do agente {agent.online ? '' : '(agente offline)'}</span>
            </label>
          </div>
          {error && <div className="error-message mt-2">{error}</div>}
          <div className="flex gap-sm mt-3" style={{ justifyContent: 'flex-end' }}>
            <button type="button" className="btn btn-secondary btn-sm" onClick={onClose}>Cancelar</button>
            <button type="submit" className="btn btn-primary btn-sm" disabled={busy}><RotateCw size={14} /> Rotacionar</button>
          </div>
        </form>
      )}
      {result && (
        <div className="px-token-reveal">
          <strong>Copie agora: o novo token não será exibido de novo.</strong>
          <div className="flex gap-sm mt-2" style={{ alignItems: 'center' }}>
            <code className="agents-mono">{result.token}</code>
            <button type="button" className="btn btn-secondary btn-sm" onClick={() => copy(result.token)}><Copy size={14} /></button>
          </div>
          {result.delivery === 'stream_pending' ? (
            <p className="text-sm mt-2">
              Enviado ao agente pelo canal mTLS: ele grava em <code>{result.token_file}</code> e confirma; o token antigo vale até
              a confirmação (no máximo até {fmtDate(result.grace_until)}). Use o comando abaixo só se a confirmação não chegar.
            </p>
          ) : (
            <p className="text-sm mt-2">
              Atualize o arquivo no nó (como root). O token antigo vale até <strong>{fmtDate(result.grace_until) || 'agora'}</strong>;
              o agente relê o arquivo ao reconectar, sem reiniciar o serviço.
            </p>
          )}
          <div className="flex gap-sm" style={{ alignItems: 'center', justifyContent: 'space-between' }}>
            <span className="text-sm"><strong>Atualizar o token no nó</strong></span>
            <button type="button" className="btn btn-secondary btn-sm" onClick={() => copy(result.update_command)}><Copy size={14} /> Copiar</button>
          </div>
          <pre className="px-task__log agents-command">{result.update_command}</pre>
          <div className="flex gap-sm mt-3" style={{ justifyContent: 'flex-end' }}>
            <button type="button" className="btn btn-primary btn-sm" onClick={onClose}>Fechar</button>
          </div>
        </div>
      )}
    </Modal>
  );
}

export default RotateTokenModal;
