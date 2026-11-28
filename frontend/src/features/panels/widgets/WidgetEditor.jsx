import React, { useEffect, useState } from 'react';
import { LayoutGrid } from 'lucide-react';
import { Modal } from '../../../shared/components/ui';
import { WIDGET_TYPES, TIMEFRAMES, parseConfig } from './catalog';
import { METRICS, NODE_METRICS, SERIES, GUEST_SORTS, listConnections, listNodes } from './data';
import { loadErrorMessage } from '../../../shared/utils/loadError';

/** Create or edit a widget. onSave({ type, title, config }) */
function WidgetEditor({ widget, onSave, onClose }) {
  const initialType = widget?.type && WIDGET_TYPES[widget.type] ? widget.type : 'stat_card';
  const [type, setType] = useState(initialType);
  const [title, setTitle] = useState(widget?.title || '');
  const [config, setConfig] = useState(() => ({ ...WIDGET_TYPES[initialType].defaults, ...parseConfig(widget?.config) }));
  const [connections, setConnections] = useState([]);
  const [nodes, setNodes] = useState([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    listConnections().then((c) => setConnections(Array.isArray(c) ? c : [])).catch((err) => setError(loadErrorMessage('os clusters', err)));
    listNodes().then((n) => setNodes(Array.isArray(n) ? n : [])).catch((err) => setError(loadErrorMessage('os nós', err)));
  }, []);

  const spec = WIDGET_TYPES[type];
  const set = (k, v) => setConfig((c) => ({ ...c, [k]: v }));
  const changeType = (t) => {
    setType(t);
    setConfig((c) => ({ ...WIDGET_TYPES[t].defaults, ...pick(c, WIDGET_TYPES[t].fields) }));
  };

  const submit = async (e) => {
    e.preventDefault();
    setSaving(true);
    setError('');
    try {
      const clean = pick(config, spec.fields);
      if (clean.limit) clean.limit = Number(clean.limit);
      await onSave({ type, title: title.trim() || spec.label, config: clean });
    } catch (err) {
      setError(err.message || 'Falha ao salvar');
      setSaving(false);
    }
  };

  const field = (name) => {
    switch (name) {
      case 'connection_id':
        return (
          <Select key={name} label="Cluster" value={config.connection_id} onChange={(v) => set(name, v)}
            options={[['all', 'Todos os clusters'], ...connections.map((c) => [c.id, c.name])]} />
        );
      case 'metric':
        return <Select key={name} label="Métrica" value={config.metric} onChange={(v) => set(name, v)}
          options={Object.entries(METRICS).map(([k, m]) => [k, m.label])} />;
      case 'node_metric':
        return <Select key={name} label="Comparar" value={config.node_metric} onChange={(v) => set(name, v)}
          options={Object.entries(NODE_METRICS).map(([k, m]) => [k, m.label])} />;
      case 'node_id':
        return <Select key={name} label="Nó" value={config.node_id || ''} required onChange={(v) => set(name, v)}
          options={[['', 'Selecione…'], ...nodes.map((n) => [n.id, n.node_name])]} />;
      case 'series':
        return <Select key={name} label="Série" value={config.series} onChange={(v) => set(name, v)}
          options={Object.entries(SERIES).map(([k, s]) => [k, s.label])} />;
      case 'timeframe':
        return <Select key={name} label="Período" value={config.timeframe} onChange={(v) => set(name, v)}
          options={Object.entries(TIMEFRAMES)} />;
      case 'sort':
        return <Select key={name} label="Ordenar por" value={config.sort} onChange={(v) => set(name, v)}
          options={Object.entries(GUEST_SORTS).map(([k, s]) => [k, s.label])} />;
      case 'limit':
        return (
          <div className="form-group" key={name}>
            <label className="form-label" htmlFor="w-limit">Quantidade</label>
            <input id="w-limit" className="form-input" type="number" min={1} max={20} value={config.limit}
              onChange={(e) => set(name, e.target.value)} />
          </div>
        );
      default:
        return null;
    }
  };

  return (
    <Modal
      icon={LayoutGrid}
      kicker="Widget"
      title={widget ? 'Editar widget' : 'Novo widget'}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn btn-secondary" onClick={onClose} disabled={saving}>Cancelar</button>
          <button type="submit" form="widget-editor" className="btn btn-primary" disabled={saving}>
            {saving ? 'Salvando…' : 'Salvar'}
          </button>
        </>
      }
    >
      <form id="widget-editor" onSubmit={submit}>
        <div className="pw-type-grid" role="radiogroup" aria-label="Tipo de widget">
          {Object.entries(WIDGET_TYPES).map(([k, t]) => (
            <button key={k} type="button" role="radio" aria-checked={type === k}
              className={`pw-type ${type === k ? 'is-selected' : ''}`} onClick={() => changeType(k)}>
              <strong>{t.label}</strong>
              <span>{t.description}</span>
            </button>
          ))}
        </div>
        <div className="form-group">
          <label className="form-label" htmlFor="w-title">Título</label>
          <input id="w-title" className="form-input" value={title} placeholder={spec.label}
            onChange={(e) => setTitle(e.target.value)} maxLength={120} data-autofocus />
        </div>
        {spec.fields.map(field)}
        {error && <div className="error-message">{error}</div>}
      </form>
    </Modal>
  );
}

function Select({ label, value, onChange, options, required }) {
  const id = `w-${label}`;
  return (
    <div className="form-group">
      <label className="form-label" htmlFor={id}>{label}</label>
      <select id={id} className="form-input" value={value ?? ''} required={required} onChange={(e) => onChange(e.target.value)}>
        {options.map(([v, l]) => (
          <option key={v} value={v}>{l}</option>
        ))}
      </select>
    </div>
  );
}

function pick(obj, keys) {
  const out = {};
  keys.forEach((k) => {
    if (obj[k] !== undefined && obj[k] !== '') out[k] = obj[k];
  });
  return out;
}

export default WidgetEditor;
