import React from 'react';
import { formatBytes, percent, usageLevel } from '../../utils/format';
import './ui.css';

/**
 * Usage bar colored by threshold (>80% warning, >90% danger).
 * Pass used/total in bytes, or `pct` with a custom `label`.
 */
export function UsageBar({ used, total, pct, label, compact = false, title }) {
  const value = pct !== undefined && pct !== null ? Number(pct) : percent(used, total);
  if (!Number.isFinite(value) || ((pct === undefined || pct === null) && !Number(total))) {
    return <span className="text-muted">—</span>;
  }
  const level = usageLevel(value);
  const text = label !== undefined ? label : `${formatBytes(used)} / ${formatBytes(total)}`;
  return (
    <div className={`ui-usage ${compact ? 'ui-usage--compact' : ''}`} title={title || `${value.toFixed(1)}%`}>
      <div className="progress">
        <div className={`progress__bar progress__bar--${level}`} style={{ width: `${Math.min(100, Math.max(0, value))}%` }} />
      </div>
      {text && <span>{text}</span>}
    </div>
  );
}

/** Small "label: value" chip for compact metric strips. */
export function MetricChip({ icon: Icon, label, value, tone, title }) {
  return (
    <span className={`ui-metric-chip ${tone ? `ui-metric-chip--${tone}` : ''}`} title={title}>
      {Icon && <Icon size={13} aria-hidden="true" />}
      <span className="ui-metric-chip__label">{label}</span>
      <strong className="ui-metric-chip__value">{value}</strong>
    </span>
  );
}
