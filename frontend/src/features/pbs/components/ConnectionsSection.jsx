import React, { useState } from 'react';
import { CheckCircle, Pencil, Plug, Plus, ShieldCheck, Trash2, XCircle } from 'lucide-react';
import { Modal, Section, EmptyState, useConfirm, useToast } from '../../../shared/components/ui';
import { useAuth } from '../../auth/context/AuthContext';
import { pbsService } from '../services/pbsService';

const EMPTY = { name: '', api_url: '', fingerprint: '', token_id: '', token_secret: '' };

function ConnectionForm({ initial, onClose, onSaved }) {
  const isEdit = Boolean(initial?.id);
  const [form, setForm] = useState(() => (initial ? { ...EMPTY, ...initial, token_secret: '' } : EMPTY));
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [cert, setCert] = useState(null);
  const [certLoading, setCertLoading] = useState(false);
  const [certError, setCertError] = useState('');

  const set = (k) => (e) => setForm((f) => ({ ...f, [k]: e.target.value }));

  const fetchFingerprint = async () => {
    setCert(null);
    setCertError('');
    if (!form.api_url) {
      setCertError('Informe a URL da API primeiro.');
      return;
    }
    setCertLoading(true);
    try {
      setCert(await pbsService.fetchFingerprint(form.api_url.trim()));
    } catch (err) {
      setCertError(err.message || 'Falha ao ler o certificado');
    } finally {
      setCertLoading(false);
    }
  };

  const submit = async (e) => {
    e.preventDefault();
    setSaving(true);
    setError('');
    const payload = {
      name: form.name.trim(),
      api_url: form.api_url.trim(),
      fingerprint: form.fingerprint.trim(),
      token_id: form.token_id.trim(),
    };
    if (form.token_secret) payload.token_secret = form.token_secret;
    try {
      const saved = isEdit
        ? await pbsService.updateConnection(initial.id, payload)
        : await pbsService.createConnection(payload);
      onSaved(saved);
    } catch (err) {
      setError(err.message || 'Falha ao salvar');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      kicker="Proxmox Backup Server"
      title={isEdit ? `Editar ${initial.name}` : 'Nova conexão PBS'}
      description="A conexão é validada no PBS antes de salvar. O segredo do token fica criptografado no banco."
      onClose={onClose}
      size="lg"
    >
      <form className="pbs-form" onSubmit={submit}>
        <div className="form-group">
          <label className="form-label">Nome *</label>
          <input className="form-input" value={form.name} onChange={set('name')} required maxLength={120} />
        </div>
        <div className="form-group">
          <label className="form-label">URL da API *</label>
          <input className="form-input" value={form.api_url} onChange={set('api_url')} required placeholder="https://pbs.exemplo.com:8007" />
          <small className="px-param-help">Sem porta, usa 8007 (porta padrão da API do PBS).</small>
        </div>
        <div className="form-group">
          <label className="form-label">Fingerprint SHA-256 do certificado</label>
          <div className="pbs-inline">
            <input className="form-input" value={form.fingerprint} onChange={set('fingerprint')} placeholder="AA:BB:CC:…" />
            <button type="button" className="btn btn-secondary btn-sm" onClick={fetchFingerprint} disabled={certLoading}>
              <ShieldCheck size={14} /> {certLoading ? 'Lendo…' : 'Obter do servidor'}
            </button>
          </div>
          <small className="px-param-help">
            Obrigatório para o certificado autoassinado do PBS. Confira com <code>proxmox-backup-manager cert info</code> no servidor.
          </small>
          {certError && <div className="error-message">{certError}</div>}
          {cert && (
            <div className="pbs-cert">
              <div><strong>Fingerprint:</strong> <code>{cert.fingerprint}</code></div>
              <div><strong>Assunto:</strong> {cert.subject}</div>
              <div><strong>Emissor:</strong> {cert.issuer}</div>
              <div><strong>Validade:</strong> {new Date(cert.not_before).toLocaleDateString()} – {new Date(cert.not_after).toLocaleDateString()}</div>
              <div>{cert.self_signed ? 'Autoassinado' : 'Emitido por CA'}{cert.ca_trusted ? ' · confiável pelo sistema' : ''}</div>
              <button type="button" className="btn btn-primary btn-sm mt-1" onClick={() => setForm((f) => ({ ...f, fingerprint: cert.fingerprint }))}>
                Usar este fingerprint
              </button>
            </div>
          )}
        </div>
        <div className="form-group">
          <label className="form-label">API token ID *</label>
          <input className="form-input" value={form.token_id} onChange={set('token_id')} required placeholder="usuario@pbs!astronomican" />
        </div>
        <div className="form-group">
          <label className="form-label">Segredo do token {isEdit ? '(vazio mantém o atual)' : '*'}</label>
          <input
            className="form-input"
            type="password"
            autoComplete="new-password"
            value={form.token_secret}
            onChange={set('token_secret')}
            required={!isEdit}
          />
          <small className="px-param-help">Enviado ao PBS como <code>Authorization: PBSAPIToken=id:segredo</code>.</small>
        </div>
        {error && <div className="error-message">{error}</div>}
        <div className="px-dialog__footer">
          <button type="button" className="btn btn-secondary" onClick={onClose} disabled={saving}>Cancelar</button>
          <button type="submit" className="btn btn-primary" disabled={saving}>{saving ? 'Validando…' : 'Salvar'}</button>
        </div>
      </form>
    </Modal>
  );
}

function ConnectionsSection({ connections, onChanged, onOpen }) {
  const { hasPermission } = useAuth();
  const confirm = useConfirm();
  const toast = useToast();
  const [editing, setEditing] = useState(null); // {} for new
  const [testing, setTesting] = useState('');
  const canWrite = hasPermission('pbs.connections', 'write');
  const canDelete = hasPermission('pbs.connections', 'delete');
  const canTest = hasPermission('pbs.connections', 'execute');

  const test = async (c) => {
    setTesting(c.id);
    try {
      const res = await pbsService.testConnection(c.id);
      if (res?.success) toast.success(`${c.name}: ${res.message} ${res.version ? `(PBS ${res.version})` : ''}`);
      else toast.error(`${c.name}: ${res?.error || res?.message}`);
      onChanged();
    } catch (err) {
      toast.error(err.message);
    } finally {
      setTesting('');
    }
  };

  const remove = async (c) => {
    const ok = await confirm({
      title: 'Excluir conexão PBS',
      message: `A conexão "${c.name}" será removida do Astronomican. Nada é alterado no PBS.`,
      confirmLabel: 'Excluir',
      danger: true,
      typeToConfirm: c.name,
    });
    if (!ok) return;
    try {
      await pbsService.deleteConnection(c.id);
      toast.success('Conexão excluída');
      onChanged();
    } catch (err) {
      toast.error(err.message);
    }
  };

  return (
    <Section
      icon={Plug}
      title="Conexões PBS"
      subtitle="Servidores Proxmox Backup Server gerenciados por API token."
      actions={canWrite && (
        <button type="button" className="btn btn-primary btn-sm" onClick={() => setEditing({})}>
          <Plus size={14} /> Nova conexão
        </button>
      )}
    >
      {connections.length === 0 ? (
        <EmptyState
          icon={Plug}
          title="Nenhum PBS cadastrado"
          description="Cadastre um Proxmox Backup Server com um API token (usuario@realm!token) para ver datastores, jobs e tarefas."
        />
      ) : (
        <div className="table-responsive">
          <table className="table">
            <thead>
              <tr>
                <th>Nome</th><th>URL</th><th>Token</th><th>Versão</th><th>Última verificação</th><th>Ações</th>
              </tr>
            </thead>
            <tbody>
              {connections.map((c) => (
                <tr key={c.id}>
                  <td><button type="button" className="pbs-link" onClick={() => onOpen(c)}>{c.name}</button></td>
                  <td><code>{c.api_url}</code></td>
                  <td><code>{c.token_id}</code></td>
                  <td>{c.version || '-'}</td>
                  <td>
                    {c.last_error ? (
                      <span className="text-danger" title={c.last_error}><XCircle size={14} /> erro</span>
                    ) : c.last_checked_at ? (
                      <span className="text-success"><CheckCircle size={14} /> {new Date(c.last_checked_at).toLocaleString()}</span>
                    ) : '-'}
                  </td>
                  <td>
                    <div className="px-row-actions">
                      {canTest && (
                        <button type="button" className="btn btn-secondary btn-sm" onClick={() => test(c)} disabled={testing === c.id}>
                          {testing === c.id ? 'Testando…' : 'Testar'}
                        </button>
                      )}
                      {canWrite && (
                        <button type="button" className="btn btn-secondary btn-sm" title="Editar" onClick={() => setEditing(c)}>
                          <Pencil size={14} />
                        </button>
                      )}
                      {canDelete && (
                        <button type="button" className="btn btn-secondary btn-sm px-btn-danger-outline" title="Excluir" onClick={() => remove(c)}>
                          <Trash2 size={14} />
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {editing && (
        <ConnectionForm
          initial={editing.id ? editing : null}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            toast.success('Conexão PBS salva');
            onChanged();
          }}
        />
      )}
    </Section>
  );
}

export default ConnectionsSection;
