import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Settings2 } from 'lucide-react';
import { Modal, Loading } from '../../../shared/components/ui';
import { robotsService } from '../services/robotsService';
import { CRON_PRESETS, describeCron } from './format';
import { loadErrorMessage } from '../../../shared/utils/loadError';

const CRON_RE = /^\S+ \S+ \S+ \S+ \S+$/;

function toForm(robot) {
  const cfg = robot.config;
  const thresholds = {};
  for (const f of robot.threshold_schema || []) {
    const v = cfg.thresholds?.[f.key] ?? f.default;
    thresholds[f.key] = f.type === 'boolean' ? Boolean(v) : String(v);
  }
  return {
    is_enabled: cfg.is_enabled,
    cron_expression: cfg.cron_expression,
    thresholds,
    target_connection_ids: cfg.target_connection_ids || [],
    notify_integration_id: cfg.notify_integration_id || '',
    notify_min_severity: cfg.notify_min_severity || 'warning',
    notify_in_app: Boolean(cfg.notify_in_app),
  };
}

/** Client-side mirror of the API validation, for immediate feedback. */
function validate(schema, form) {
  const errors = {};
  const cron = form.cron_expression.trim().replace(/\s+/g, ' ');
  if (!CRON_RE.test(cron)) errors.cron_expression = 'Use 5 campos: minuto hora dia-do-mês mês dia-da-semana.';
  const values = {};
  for (const f of schema) {
    const raw = form.thresholds[f.key];
    if (f.type === 'boolean') {
      values[f.key] = Boolean(raw);
      continue;
    }
    const n = Number(String(raw).replace(',', '.'));
    if (String(raw).trim() === '' || !Number.isFinite(n)) {
      errors[f.key] = 'Informe um número.';
      continue;
    }
    if (f.type === 'integer' && !Number.isInteger(n)) errors[f.key] = 'Use um número inteiro.';
    else if (f.min !== undefined && n < f.min) errors[f.key] = `Mínimo ${f.min}.`;
    else if (f.max !== undefined && n > f.max) errors[f.key] = `Máximo ${f.max}.`;
    values[f.key] = n;
  }
  for (const f of schema) {
    if (f.not_above && !errors[f.key] && !errors[f.not_above] && values[f.key] > values[f.not_above]) {
      const other = schema.find((x) => x.key === f.not_above);
      errors[f.key] = `Não pode ser maior que "${other?.label || f.not_above}".`;
    }
  }
  return { errors, values, cron };
}

function ThresholdField({ field, value, error, onChange }) {
  const id = `th-${field.key}`;
  if (field.type === 'boolean') {
    return (
      <label className="rb-check rb-th--wide" htmlFor={id}>
        <input id={id} type="checkbox" checked={Boolean(value)} onChange={(e) => onChange(e.target.checked)} />
        <span>
          {field.label}
          {field.help && <small className="rb-muted rb-block">{field.help}</small>}
        </span>
      </label>
    );
  }
  return (
    <div className="form-group rb-th">
      <label className="form-label" htmlFor={id}>{field.label}</label>
      <div className="rb-input-unit">
        <input
          id={id}
          className={`form-input ${error ? 'rb-input--error' : ''}`}
          type="number"
          inputMode="decimal"
          min={field.min}
          max={field.max}
          step={field.type === 'integer' ? 1 : 'any'}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
        {field.unit && <span className="rb-input-unit__suffix">{field.unit}</span>}
      </div>
      {error ? <small className="rb-text-danger">{error}</small> : field.help && <small className="rb-muted">{field.help}</small>}
    </div>
  );
}

function ConfigModal({ robot, timezone, onClose, onSaved }) {
  const schema = useMemo(() => robot.threshold_schema || [], [robot]);
  const [form, setForm] = useState(() => toForm(robot));
  const [connections, setConnections] = useState(null);
  const [integrations, setIntegrations] = useState(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [touched, setTouched] = useState(false);
  const errorRef = useRef(null);
  const [listError, setListError] = useState('');

  useEffect(() => {
    if (error) errorRef.current?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  }, [error]);

  useEffect(() => {
    let alive = true;
    robotsService.connections().then((c) => alive && setConnections(c)).catch((err) => {
      if (!alive) return;
      setConnections([]);
      setListError((cur) => [cur, loadErrorMessage('as conexões', err)].filter(Boolean).join(' · '));
    });
    robotsService.slackIntegrations().then((i) => alive && setIntegrations(i)).catch((err) => {
      if (!alive) return;
      setIntegrations([]);
      setListError((cur) => [cur, loadErrorMessage('as integrações do Slack', err)].filter(Boolean).join(' · '));
    });
    return () => {
      alive = false;
    };
  }, []);

  const { errors, values, cron } = validate(schema, form);
  const hasErrors = Object.keys(errors).length > 0;
  const set = (patch) => setForm((f) => ({ ...f, ...patch }));
  const setTh = (key, v) => setForm((f) => ({ ...f, thresholds: { ...f.thresholds, [key]: v } }));
  const toggleTarget = (id) =>
    setForm((f) => ({
      ...f,
      target_connection_ids: f.target_connection_ids.includes(id) ? f.target_connection_ids.filter((x) => x !== id) : [...f.target_connection_ids, id],
    }));

  const currentIntegration = robot.config.notify_integration_id;
  const integrationOptions = useMemo(() => {
    const list = integrations || [];
    if (currentIntegration && !list.some((i) => i.id === currentIntegration)) {
      return [...list, { id: currentIntegration, name: `${robot.config.notify_integration_name || 'Integração'} (de outro usuário)` }];
    }
    return list;
  }, [integrations, currentIntegration, robot.config.notify_integration_name]);

  const submit = async (e) => {
    e.preventDefault();
    setTouched(true);
    if (hasErrors) return;
    setSaving(true);
    setError('');
    try {
      const saved = await robotsService.updateConfig(robot.id, {
        is_enabled: form.is_enabled,
        cron_expression: cron,
        thresholds: values,
        target_connection_ids: form.target_connection_ids,
        notify_integration_id: form.notify_integration_id || null,
        notify_min_severity: form.notify_min_severity,
        notify_in_app: form.notify_in_app,
      });
      onSaved(saved);
    } catch (err) {
      setError(err.message || 'Falha ao salvar');
      setSaving(false);
    }
  };

  const showErr = (k) => (touched || k === 'cron_expression' ? errors[k] : undefined);
  const knownIds = new Set((connections || []).map((c) => c.id));
  const staleTargets = form.target_connection_ids.filter((id) => connections && !knownIds.has(id));

  return (
    <Modal
      size="lg"
      icon={Settings2}
      kicker="Configurar robô"
      title={robot.name}
      description={robot.description}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn btn-secondary" onClick={onClose} disabled={saving}>Cancelar</button>
          <button type="submit" form="robot-config-form" className="btn btn-primary" disabled={saving || (touched && hasErrors)}>
            {saving ? 'Salvando…' : 'Salvar'}
          </button>
        </>
      }
    >
      <form id="robot-config-form" onSubmit={submit} className="rb-form" noValidate>
        <fieldset className="rb-fieldset">
          <legend>Agendamento</legend>
          <label className="rb-check">
            <input type="checkbox" checked={form.is_enabled} onChange={(e) => set({ is_enabled: e.target.checked })} data-autofocus />
            <span>Executar automaticamente</span>
          </label>
          <div className="rb-presets ui-toolbar" role="group" aria-label="Atalhos de agendamento">
            {CRON_PRESETS.map((p) => (
              <button
                key={p.value}
                type="button"
                className={`btn btn-sm ${cron === p.value ? 'btn-primary' : 'btn-secondary'}`}
                onClick={() => set({ cron_expression: p.value })}
              >
                {p.label}
              </button>
            ))}
          </div>
          <div className="form-group">
            <label className="form-label" htmlFor="rb-cron">Expressão cron (5 campos)</label>
            <input
              id="rb-cron"
              className={`form-input rb-mono ${showErr('cron_expression') ? 'rb-input--error' : ''}`}
              value={form.cron_expression}
              onChange={(e) => set({ cron_expression: e.target.value })}
              placeholder="*/15 * * * *"
              spellCheck={false}
            />
            {showErr('cron_expression') ? (
              <small className="rb-text-danger">{errors.cron_expression}</small>
            ) : (
              <small className="rb-muted">
                {describeCron(cron)}{timezone ? ` · fuso ${timezone}` : ''} · intervalo mínimo de 5 minutos. Padrão do robô: <code>{robot.default_cron}</code>
              </small>
            )}
          </div>
        </fieldset>

        {schema.length > 0 && (
          <fieldset className="rb-fieldset">
            <legend>Limites</legend>
            <div className="rb-th-grid">
              {schema.map((f) => (
                <ThresholdField key={f.key} field={f} value={form.thresholds[f.key]} error={showErr(f.key)} onChange={(v) => setTh(f.key, v)} />
              ))}
            </div>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => setForm((f) => ({ ...f, thresholds: toForm({ ...robot, config: { ...robot.config, thresholds: {} } }).thresholds }))}
            >
              Restaurar padrões
            </button>
          </fieldset>
        )}

        <fieldset className="rb-fieldset">
          <legend>Clusters verificados</legend>
          {connections === null ? (
            <Loading />
          ) : connections.length === 0 ? (
            <p className="rb-muted">Nenhuma conexão Proxmox cadastrada.</p>
          ) : (
            <>
              <p className="rb-muted rb-small">Nenhum marcado = todas as conexões ativas, inclusive as cadastradas depois.</p>
              <div className="rb-targets">
                {connections.map((c) => (
                  <label key={c.id} className={`rb-check rb-target ${!c.is_active ? 'rb-target--inactive' : ''}`}>
                    <input type="checkbox" checked={form.target_connection_ids.includes(c.id)} onChange={() => toggleTarget(c.id)} />
                    <span>
                      {c.name}
                      {!c.is_active && <small className="rb-muted"> (inativa)</small>}
                    </span>
                  </label>
                ))}
              </div>
              {staleTargets.length > 0 && (
                <p className="rb-text-danger rb-small">
                  {staleTargets.length} conexão(ões) selecionada(s) não existem mais.{' '}
                  <button type="button" className="btn btn-ghost btn-sm" onClick={() => set({ target_connection_ids: form.target_connection_ids.filter((id) => knownIds.has(id)) })}>
                    Remover
                  </button>
                </p>
              )}
            </>
          )}
        </fieldset>

        <fieldset className="rb-fieldset">
          <legend>Notificações</legend>
          <div className="form-row">
            <div className="form-group">
              <label className="form-label" htmlFor="rb-slack">Slack</label>
              <select id="rb-slack" className="form-input" value={form.notify_integration_id} onChange={(e) => set({ notify_integration_id: e.target.value })} disabled={integrations === null}>
                <option value="">Não enviar</option>
                {integrationOptions.map((i) => (
                  <option key={i.id} value={i.id}>
                    {i.name}{i.is_enabled === false ? ' (desativada)' : ''}
                  </option>
                ))}
              </select>
            </div>
            <div className="form-group">
              <label className="form-label" htmlFor="rb-sev">Severidade mínima</label>
              <select id="rb-sev" className="form-input" value={form.notify_min_severity} onChange={(e) => set({ notify_min_severity: e.target.value })}>
                <option value="warning">Avisos e críticos</option>
                <option value="critical">Somente críticos</option>
              </select>
            </div>
          </div>
          <label className="rb-check">
            <input type="checkbox" checked={form.notify_in_app} onChange={(e) => set({ notify_in_app: e.target.checked })} />
            <span>Notificar no Astronomican (usuários que podem configurar robôs)</span>
          </label>
          <p className="rb-muted rb-small">
            Uma mensagem resumida por execução, só com alertas novos; um alerta ainda aberto é reenviado após 6 h, e o fim de um alerta notificado gera “resolvido”.
          </p>
        </fieldset>

        {error && <div ref={errorRef} className="error-message" role="alert">{error}</div>}
        {listError && <div className="error-message" role="alert">{listError}</div>}
      </form>
    </Modal>
  );
}

export default ConfigModal;
