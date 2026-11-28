import React, { useCallback, useEffect, useState } from 'react';
import { Plus, Trash2, Send, Pencil, Share2, Power, MessageSquare } from 'lucide-react';
import { api } from '../../../shared/services/api';
import { PageHeader, Section, EmptyState, Loading, Modal, useConfirm, useToast } from '../../../shared/components/ui';
import { useAuth } from '../../auth/context/AuthContext';

const EMPTY = { name: '', webhook_url: '', channel: '', username: 'Astronomican', icon_emoji: ':robot_face:' };

function parseConfig(config) {
  if (!config) return {};
  if (typeof config === 'object') return config;
  try {
    return JSON.parse(config);
  } catch {
    return {};
  }
}

// Webhook URLs are credentials: show only enough to recognise them.
const maskWebhook = (url) => (url ? `${url.slice(0, 34)}…` : '—');

function SlackForm({ integration, onSave, onClose }) {
  const cfg = parseConfig(integration?.config);
  const [form, setForm] = useState(integration ? { ...EMPTY, ...cfg, name: integration.name, webhook_url: '' } : EMPTY);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const set = (k) => (e) => setForm((f) => ({ ...f, [k]: e.target.value }));

  const submit = async (e) => {
    e.preventDefault();
    if (!form.name.trim() || (!integration && !form.webhook_url.trim())) {
      setError('Nome e Webhook URL são obrigatórios.');
      return;
    }
    if (form.webhook_url && !/^https:\/\/hooks\.slack\.com\//.test(form.webhook_url.trim())) {
      setError('A URL deve ser um Incoming Webhook do Slack (https://hooks.slack.com/…).');
      return;
    }
    setSaving(true);
    setError('');
    try {
      const config = {
        webhook_url: form.webhook_url.trim() || cfg.webhook_url,
        channel: form.channel.trim(),
        username: form.username.trim(),
        icon_emoji: form.icon_emoji.trim(),
      };
      await onSave({ name: form.name.trim(), config: JSON.stringify(config) });
    } catch (err) {
      setError(err.message || 'Falha ao salvar');
      setSaving(false);
    }
  };

  return (
    <Modal
      icon={MessageSquare}
      kicker="Slack"
      title={integration ? 'Editar integração' : 'Nova integração com Slack'}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn btn-secondary" onClick={onClose} disabled={saving}>Cancelar</button>
          <button type="submit" form="slack-form" className="btn btn-primary" disabled={saving}>{saving ? 'Salvando…' : 'Salvar'}</button>
        </>
      }
    >
      <form id="slack-form" onSubmit={submit}>
        <div className="form-group">
          <label className="form-label" htmlFor="sl-name">Nome *</label>
          <input id="sl-name" className="form-input" value={form.name} onChange={set('name')} maxLength={120} data-autofocus />
        </div>
        <div className="form-group">
          <label className="form-label" htmlFor="sl-url">Webhook URL {integration ? '(deixe vazio para manter a atual)' : '*'}</label>
          <input id="sl-url" className="form-input" type="password" autoComplete="off" value={form.webhook_url} onChange={set('webhook_url')}
            placeholder={integration ? maskWebhook(cfg.webhook_url) : 'https://hooks.slack.com/services/…'} />
        </div>
        <div className="form-row">
          <div className="form-group">
            <label className="form-label" htmlFor="sl-channel">Canal</label>
            <input id="sl-channel" className="form-input" value={form.channel} onChange={set('channel')} placeholder="#infra" />
          </div>
          <div className="form-group">
            <label className="form-label" htmlFor="sl-user">Nome do remetente</label>
            <input id="sl-user" className="form-input" value={form.username} onChange={set('username')} />
          </div>
        </div>
        <div className="form-group">
          <label className="form-label" htmlFor="sl-emoji">Ícone (emoji do Slack)</label>
          <input id="sl-emoji" className="form-input" value={form.icon_emoji} onChange={set('icon_emoji')} />
        </div>
        {error && <div className="error-message">{error}</div>}
      </form>
    </Modal>
  );
}

function IntegrationsPage() {
  const confirm = useConfirm();
  const toast = useToast();
  const { permissions } = useAuth();
  const canWrite = permissions.includes('integrations.write');
  const canDelete = permissions.includes('integrations.delete');
  const canTest = permissions.includes('integrations.execute');
  const [integrations, setIntegrations] = useState([]);
  const [loading, setLoading] = useState(true);
  const [editing, setEditing] = useState(null); // { integration? }
  const [testing, setTesting] = useState(false);

  const load = useCallback(async () => {
    try {
      const data = await api.get('/integrations');
      // The API answers { integrations: [...], total }.
      setIntegrations(Array.isArray(data) ? data : Array.isArray(data?.integrations) ? data.integrations : []);
    } catch (err) {
      toast.error(`Falha ao carregar integrações: ${err.message}`);
    } finally {
      setLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    load();
  }, [load]);

  const save = async (data) => {
    const current = editing?.integration;
    await (current ? api.put(`/integrations/${current.id}`, data) : api.post('/integrations', { type: 'slack', ...data }));
    toast.success(current ? 'Integração atualizada' : 'Integração criada');
    setEditing(null);
    load();
  };

  const toggle = async (integration) => {
    try {
      await api.put(`/integrations/${integration.id}`, { is_enabled: !integration.is_enabled });
      toast.success(integration.is_enabled ? 'Integração desativada' : 'Integração ativada');
      load();
    } catch (err) {
      toast.error(err.message);
    }
  };

  const remove = async (integration) => {
    const ok = await confirm({ title: 'Excluir integração', message: `Excluir “${integration.name}”? Os alertas deixarão de ser enviados.`, confirmLabel: 'Excluir', danger: true });
    if (!ok) return;
    try {
      await api.delete(`/integrations/${integration.id}`);
      toast.success('Integração excluída');
      load();
    } catch (err) {
      toast.error(err.message);
    }
  };

  const test = async () => {
    setTesting(true);
    try {
      await api.post('/integrations/slack/test', { message: 'Teste de integração Astronomican + Slack: funcionando.' });
      toast.success('Mensagem de teste enviada ao Slack.');
    } catch (err) {
      toast.error(err.message || 'Falha ao enviar a mensagem de teste');
    } finally {
      setTesting(false);
    }
  };

  if (loading) return <div className="page"><Loading /></div>;
  const hasEnabledSlack = integrations.some((i) => i.type === 'slack' && i.is_enabled);

  return (
    <div className="page">
      <PageHeader
        icon={Share2}
        title="Integrações"
        subtitle="Envie alertas e notificações do ambiente para outras ferramentas."
        actions={
          <>
            {canTest && (
              <button type="button" className="btn btn-secondary" onClick={test} disabled={testing || !hasEnabledSlack}
                title={hasEnabledSlack ? undefined : 'Ative uma integração com Slack para testar'}>
                <Send size={16} /> {testing ? 'Enviando…' : 'Enviar teste'}
              </button>
            )}
            {canWrite && (
              <button type="button" className="btn btn-primary" onClick={() => setEditing({})}>
                <Plus size={16} /> Nova integração
              </button>
            )}
          </>
        }
      />

      <Section flush={integrations.length > 0}>
        {integrations.length === 0 ? (
          <EmptyState
            icon={Share2}
            title="Nenhuma integração"
            description="Conecte um canal do Slack para receber alertas dos robôs e do ambiente."
            action={canWrite && <button type="button" className="btn btn-primary" onClick={() => setEditing({})}><Plus size={16} /> Conectar Slack</button>}
          />
        ) : (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr><th>Nome</th><th>Tipo</th><th>Canal</th><th>Webhook</th><th>Estado</th><th></th></tr>
              </thead>
              <tbody>
                {integrations.map((i) => {
                  const cfg = parseConfig(i.config);
                  return (
                    <tr key={i.id}>
                      <td>{i.name}</td>
                      <td><span className="badge badge-info">{i.type}</span></td>
                      <td>{cfg.channel || '—'}</td>
                      <td><code className="text-xs">{maskWebhook(cfg.webhook_url)}</code></td>
                      <td><span className={`badge ${i.is_enabled ? 'badge-success' : 'badge-secondary'}`}>{i.is_enabled ? 'ativa' : 'inativa'}</span></td>
                      <td>
                        <div className="px-row-actions">
                          {canWrite && (
                            <>
                              <button type="button" className="btn btn-secondary btn-sm" onClick={() => toggle(i)} title={i.is_enabled ? 'Desativar' : 'Ativar'} aria-label={i.is_enabled ? 'Desativar' : 'Ativar'}>
                                <Power size={14} />
                              </button>
                              <button type="button" className="btn btn-secondary btn-sm" onClick={() => setEditing({ integration: i })} aria-label="Editar">
                                <Pencil size={14} />
                              </button>
                            </>
                          )}
                          {canDelete && (
                            <button type="button" className="btn btn-secondary btn-sm px-btn-danger-outline" onClick={() => remove(i)} aria-label="Excluir">
                              <Trash2 size={14} />
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Section>

      {editing && <SlackForm integration={editing.integration} onSave={save} onClose={() => setEditing(null)} />}
    </div>
  );
}

export default IntegrationsPage;
