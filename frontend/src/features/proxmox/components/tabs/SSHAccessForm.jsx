import React, { useEffect, useState } from 'react';
import { KeyRound, Lock, Trash2, Fingerprint } from 'lucide-react';
import { nodesService } from '../../../nodes/services/nodesService';
import { useConfirm, useToast } from '../../../../shared/components/ui';

function SSHAccessForm({ access, saving, message, form, onChangeForm, onSave, onDelete, embedded = false }) {
  const confirm = useConfirm();
  const toast = useToast();
  const [isEditorOpen, setIsEditorOpen] = useState(false);
  const [hostKey, setHostKey] = useState(access?.host_key_fingerprint || '');
  const [hostKeyMsg, setHostKeyMsg] = useState('');
  useEffect(() => {
    setHostKey(access?.host_key_fingerprint || '');
  }, [access?.host_key_fingerprint]);

  const forgetHostKey = async () => {
    if (!(await confirm({ title: 'Esquecer chave do host', message: 'A próxima conexão vai confiar na chave que o servidor apresentar. Faça isso só se o nó foi reinstalado ou a chave foi trocada.', confirmLabel: 'Esquecer chave', danger: true }))) return;
    try {
      await nodesService.forgetNodeSSHHostKey(access.node_id);
      setHostKey('');
      setHostKeyMsg('Chave esquecida. A próxima conexão registrará a nova chave.');
    } catch (err) {
      setHostKeyMsg(err.message || 'Falha ao esquecer a chave');
    }
  };

  const hasSavedAccess = Boolean(access?.host || access?.username || access?.has_password || access?.has_private_key);
  const hasAnyConfig = Boolean(
    access?.host ||
    access?.username ||
    access?.has_password ||
    access?.has_private_key ||
    form.host ||
    form.username ||
    form.password ||
    form.private_key ||
    form.passphrase
  );

  const updateField = (field, value) => {
    onChangeForm((current) => ({
      ...current,
      [field]: value,
    }));
  };

  return (
    <div className={embedded ? 'ssh-access-inline' : 'ssh-access-layout'}>
      <div className={embedded ? 'ssh-access-summary-panel' : 'card ssh-access-summary'}>
        {hasSavedAccess && (
          <div className="ssh-host-key text-sm mb-2">
            <Fingerprint size={14} />{' '}
            {hostKey ? (
              <>
                Chave do host fixada: <code>{hostKey}</code>{' '}
                <button type="button" className="btn btn-secondary btn-sm" onClick={forgetHostKey}>Esquecer chave</button>
              </>
            ) : (
              <span className="text-muted">Chave do host ainda não registrada: será fixada na primeira conexão.</span>
            )}
            {hostKeyMsg && <div className="text-muted mt-1">{hostKeyMsg}</div>}
          </div>
        )}
        <div className={embedded ? 'ssh-access-inline-header' : 'card-header'}>
          <h3 className="card-title">
            <KeyRound size={18} style={{ marginRight: 8 }} />
            Estado do acesso SSH
          </h3>
          <div className="ssh-access-header-actions">
            <span className={`badge ${hasSavedAccess ? 'badge-success' : 'badge-secondary'}`}>
              {hasSavedAccess ? 'Configurado' : 'Não configurado'}
            </span>
            <button
              type="button"
              className="btn btn-secondary btn-sm ssh-access-toggle"
              onClick={() => setIsEditorOpen((current) => !current)}
            >
              {isEditorOpen ? 'Fechar' : 'Configurar SSH'}
            </button>
          </div>
        </div>

        <div className="ssh-access-meta">
          <div>
            <span className="cluster-stat-label">Host</span>
            <strong>{access?.host || '-'}</strong>
          </div>
          <div>
            <span className="cluster-stat-label">Porta</span>
            <strong>{access?.port || 22}</strong>
          </div>
          <div>
            <span className="cluster-stat-label">Usuário</span>
            <strong>{access?.username || '-'}</strong>
          </div>
          <div>
            <span className="cluster-stat-label">Autenticação</span>
            <strong>{access?.auth_type || '-'}</strong>
          </div>
        </div>
        <div className="ssh-access-badges">
          <span className={`badge ${access?.has_password ? 'badge-success' : 'badge-secondary'}`}>Senha</span>
          <span className={`badge ${access?.has_private_key ? 'badge-success' : 'badge-secondary'}`}>Chave</span>
          <span className={`badge ${access?.has_passphrase ? 'badge-success' : 'badge-secondary'}`}>Passphrase</span>
        </div>

        {!hasAnyConfig && (
          <div className="ssh-access-empty-state">
            <p>Nenhuma credencial SSH cadastrada para este nó.</p>
          </div>
        )}
      </div>

      {isEditorOpen && (
        <div className={embedded ? 'ssh-access-form-panel' : 'card'}>
          <div className={embedded ? 'ssh-access-inline-header' : 'card-header'}>
            <h3 className="card-title">
              <Lock size={18} style={{ marginRight: 8 }} />
              Cadastrar ou atualizar credenciais
            </h3>
          </div>

          <div className="form-row">
            <div className="form-group">
              <label className="form-label">Host</label>
              <input
                className="form-input"
                value={form.host}
                onChange={(event) => updateField('host', event.target.value)}
                placeholder="192.168.1.10"
              />
            </div>
            <div className="form-group" style={{ maxWidth: 140 }}>
              <label className="form-label">Porta</label>
              <input
                className="form-input"
                type="number"
                min="1"
                max="65535"
                value={form.port}
                onChange={(event) => updateField('port', event.target.value)}
              />
            </div>
          </div>

          <div className="form-row">
            <div className="form-group">
              <label className="form-label">Usuário</label>
              <input
                className="form-input"
                value={form.username}
                onChange={(event) => updateField('username', event.target.value)}
                placeholder="root"
              />
            </div>
            <div className="form-group">
              <label className="form-label">Tipo de autenticação</label>
              <select
                className="form-input"
                value={form.auth_type}
                onChange={(event) => updateField('auth_type', event.target.value)}
              >
                <option value="password">Senha</option>
                <option value="key">Chave SSH</option>
              </select>
            </div>
          </div>

          {form.auth_type === 'password' ? (
            <div className="form-group">
              <label className="form-label">Senha</label>
              <input
                className="form-input"
                type="password"
                value={form.password}
                onChange={(event) => updateField('password', event.target.value)}
                placeholder="Senha de acesso"
              />
            </div>
          ) : (
            <>
              <div className="form-group">
                <label className="form-label">Chave privada</label>
                <textarea
                  className="form-input ssh-key-input"
                  rows="8"
                  value={form.private_key}
                  onChange={(event) => updateField('private_key', event.target.value)}
                  placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                />
              </div>
              <div className="form-group">
                <label className="form-label">Passphrase</label>
                <input
                  className="form-input"
                  type="password"
                  value={form.passphrase}
                  onChange={(event) => updateField('passphrase', event.target.value)}
                  placeholder="Opcional"
                />
              </div>
            </>
          )}

          {message && (
            <div className={`alert ${message.toLowerCase().includes('falha') ? 'alert-error' : 'alert-success'}`}>
              {message}
            </div>
          )}

          <div className="ssh-access-actions">
            <button className="btn btn-primary" onClick={onSave} disabled={saving}>
              {saving ? 'Salvando...' : 'Salvar credenciais'}
            </button>
            <button className="btn btn-secondary" onClick={onDelete} disabled={saving || !hasSavedAccess}>
              <Trash2 size={16} />
              Remover
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

export default SSHAccessForm;
