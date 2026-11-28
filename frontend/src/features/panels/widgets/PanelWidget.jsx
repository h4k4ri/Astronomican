import React, { useEffect, useState } from 'react';
import { AlertCircle } from 'lucide-react';
import { WIDGET_TYPES, TIMEFRAMES, parseConfig, isLegacyWidget } from './catalog';
import { METRICS, NODE_METRICS, SERIES, GUEST_SORTS, clusterResources, nodeRRD, topGuests } from './data';
import { formatBytes } from '../../proxmox/components/tabs/utils';
import './widgets.css';

function useAsync(load, deps) {
  const [state, setState] = useState({ data: null, error: '', loading: true });
  useEffect(() => {
    let alive = true;
    setState((s) => ({ ...s, loading: true, error: '' }));
    load()
      .then((data) => alive && setState({ data, error: '', loading: false }))
      .catch((err) => alive && setState({ data: null, error: err.message || 'Falha ao carregar', loading: false }));
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
  return state;
}

function Stat({ config, big }) {
  const metric = METRICS[config.metric];
  const { data, error, loading } = useAsync(() => clusterResources(config.connection_id), [config.connection_id]);
  if (!metric) return <WidgetMessage text="Métrica não configurada." />;
  if (error) return <WidgetMessage error text={error} />;
  const value = loading || !data ? '…' : metric.compute(data);
  return (
    <div className={big ? 'pw-counter' : 'pw-stat'}>
      <span className="pw-stat__value">
        {value}
        {metric.unit && !loading && <small>{metric.unit}</small>}
      </span>
      <span className="pw-stat__label">{metric.label}</span>
      <PartialNote data={data} />
    </div>
  );
}

function NodeBars({ config }) {
  const metric = NODE_METRICS[config.node_metric] || NODE_METRICS.cpu;
  const { data, error, loading } = useAsync(() => clusterResources(config.connection_id), [config.connection_id]);
  if (error) return <WidgetMessage error text={error} />;
  if (loading || !data) return <WidgetMessage text="Carregando…" />;
  const nodes = data.filter((x) => x.type === 'node').sort((a, b) => metric.value(b) - metric.value(a));
  if (nodes.length === 0) return <WidgetMessage text="Nenhum nó." />;
  return (
    <>
    <PartialNote data={data} />
    <ul className="pw-bars">
      {nodes.map((n) => {
        const v = metric.value(n);
        return (
          <li key={n.id}>
            <span className="pw-bars__name">{n.node}</span>
            <div className="progress"><div className="progress__bar" style={{ width: `${Math.min(100, v)}%` }} /></div>
            <span className="pw-bars__value">{v}%</span>
          </li>
        );
      })}
    </ul>
    </>
  );
}

function Sparkline({ config }) {
  const series = SERIES[config.series] || SERIES.cpu;
  const timeframe = config.timeframe || 'hour';
  const { data, error, loading } = useAsync(
    () => (config.node_id ? nodeRRD(config.node_id, timeframe) : Promise.resolve(null)),
    [config.node_id, timeframe],
  );
  if (!config.node_id) return <WidgetMessage text="Escolha um nó na configuração do widget." />;
  if (error) return <WidgetMessage error text={error} />;
  if (loading || !Array.isArray(data)) return <WidgetMessage text="Carregando…" />;
  const points = data.filter((e) => e && e.time).map((e) => [Number(e.time), series.value(e)]);
  if (points.length < 2) return <WidgetMessage text="Sem dados no período." />;

  const W = 300;
  const H = 90;
  const xs = points.map((p) => p[0]);
  const ys = points.map((p) => p[1]);
  const [x0, x1] = [Math.min(...xs), Math.max(...xs)];
  const yMax = Math.max(...ys, series.unit === '%' ? 100 : 1);
  const x = (v) => ((v - x0) / (x1 - x0 || 1)) * W;
  const y = (v) => H - (v / yMax) * (H - 6) - 3;
  const line = points.map((p, i) => `${i ? 'L' : 'M'}${x(p[0]).toFixed(1)},${y(p[1]).toFixed(1)}`).join(' ');
  const last = ys[ys.length - 1];
  const fmt = (v) => (series.unit === 'B/s' ? `${formatBytes(v)}/s` : `${v.toFixed(1)}${series.unit || ''}`);

  return (
    <div className="pw-spark">
      <div className="pw-spark__head">
        <span className="pw-stat__value pw-stat__value--sm">{fmt(last)}</span>
        <span className="pw-stat__label">{series.label} · {TIMEFRAMES[timeframe]}</span>
      </div>
      <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" className="pw-spark__svg" aria-hidden="true">
        <path d={`${line} L${W},${H} L0,${H} Z`} className="pw-spark__area" />
        <path d={line} className="pw-spark__line" />
      </svg>
    </div>
  );
}

function TopGuests({ config }) {
  const sort = GUEST_SORTS[config.sort] ? config.sort : 'cpu';
  const limit = Math.max(1, Math.min(20, Number(config.limit) || 5));
  const { data, error, loading } = useAsync(() => clusterResources(config.connection_id), [config.connection_id]);
  if (error) return <WidgetMessage error text={error} />;
  if (loading || !data) return <WidgetMessage text="Carregando…" />;
  const rows = topGuests(data, sort, limit);
  if (rows.length === 0) return <WidgetMessage text="Nenhum convidado ligado." />;
  return (
    <>
    <PartialNote data={data} />
    <table className="pw-table">
      <tbody>
        {rows.map((g) => (
          <tr key={g.id}>
            <td><span className="badge badge-secondary">{g.vmid}</span></td>
            <td className="pw-table__name">{g.name || g.id}</td>
            <td className="pw-table__muted">{g.node}</td>
            <td className="pw-table__value">{GUEST_SORTS[sort].format(g)}</td>
          </tr>
        ))}
      </tbody>
    </table>
    </>
  );
}

// In "all clusters" mode a cluster that did not answer is left out of the
// numbers; say so, or the total looks complete.
function PartialNote({ data }) {
  const failed = data?.partial;
  if (!Array.isArray(failed) || failed.length === 0) return null;
  return (
    <div className="pw-message pw-message--error" title={failed.join(', ')}>
      <AlertCircle size={14} />
      <span>Incompleto: {failed.length} cluster(s) sem resposta</span>
    </div>
  );
}

function WidgetMessage({ text, error }) {
  return (
    <div className={`pw-message ${error ? 'pw-message--error' : ''}`}>
      {error && <AlertCircle size={14} />}
      <span>{text}</span>
    </div>
  );
}

/** Renders a saved widget with live data. `actions` sits in its header. */
function PanelWidget({ widget, actions }) {
  const config = parseConfig(widget.config);
  const type = WIDGET_TYPES[widget.type];
  let body;
  if (!type) {
    body = <WidgetMessage text={`Tipo desconhecido: ${widget.type}`} />;
  } else if (isLegacyWidget(widget.type, config)) {
    body = (
      <div className="pw-stat">
        <span className="pw-stat__value">{config.value ?? 0}</span>
        <span className="pw-stat__label">{config.subtitle || 'Valor fixo (edite para usar dados reais)'}</span>
      </div>
    );
  } else if (widget.type === 'stat_card') body = <Stat config={config} />;
  else if (widget.type === 'counter') body = <Stat config={config} big />;
  else if (widget.type === 'chart_bar') body = <NodeBars config={config} />;
  else if (widget.type === 'chart_line') body = <Sparkline config={config} />;
  else body = <TopGuests config={config} />;

  return (
    <article className={`pw pw--${widget.type}`}>
      <header className="pw__header">
        <div className="pw__heading">
          <span className="pw__kind">{type?.label || 'Widget'}</span>
          <h4 className="pw__title">{widget.title}</h4>
        </div>
        {actions && <div className="pw__actions">{actions}</div>}
      </header>
      <div className="pw__body">{body}</div>
    </article>
  );
}

export default PanelWidget;
