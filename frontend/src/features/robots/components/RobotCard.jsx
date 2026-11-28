import React from 'react';
import { CalendarClock, History, Play, Settings2 } from 'lucide-react';
import { STATUS, TRIGGER, describeCron, fmtDateTime, fmtDuration, fmtRelative } from './format';

export function StatusBadge({ status }) {
  const s = STATUS[status];
  if (!s) return <span className="badge badge-secondary">Nunca executado</span>;
  const Icon = s.icon;
  return (
    <span className={`badge ${s.badge} rb-badge`}>
      <Icon size={12} className={status === 'running' ? 'spinning' : ''} aria-hidden="true" /> {s.label}
    </span>
  );
}

export function CountChips({ critical = 0, warning = 0, emptyLabel = 'Nenhum alerta' }) {
  if (!critical && !warning) return <span className="rb-chip rb-chip--ok">{emptyLabel}</span>;
  return (
    <>
      {critical > 0 && <span className="rb-chip rb-chip--critical">{critical} crítico{critical > 1 ? 's' : ''}</span>}
      {warning > 0 && <span className="rb-chip rb-chip--warning">{warning} aviso{warning > 1 ? 's' : ''}</span>}
    </>
  );
}

function Switch({ checked, onChange, disabled, label }) {
  return (
    <label className={`rb-switch ${disabled ? 'rb-switch--disabled' : ''}`} title={label}>
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} disabled={disabled} aria-label={label} />
      <span className="rb-switch__track" aria-hidden="true"><span className="rb-switch__thumb" /></span>
    </label>
  );
}

function RobotCard({ robot, running, canWrite, canExecute, onToggle, onExecute, onConfigure, onHistory }) {
  const last = robot.last_execution;
  const status = running ? 'running' : last?.status;
  const cfg = robot.config;
  const open = robot.stats?.open_alerts || {};

  return (
    <article className={`rb-card ${!cfg.is_enabled ? 'rb-card--disabled' : ''} rb-card--${status || 'never'}`}>
      <header className="rb-card__header">
        <div className="rb-card__title-wrap">
          <h3 className="rb-card__title">{robot.name}</h3>
          <StatusBadge status={status} />
        </div>
        {canWrite ? (
          <Switch checked={cfg.is_enabled} onChange={(v) => onToggle(robot, v)} label={cfg.is_enabled ? 'Desativar agendamento' : 'Ativar agendamento'} />
        ) : (
          <span className={`badge ${cfg.is_enabled ? 'badge-success' : 'badge-secondary'}`}>{cfg.is_enabled ? 'Ativo' : 'Inativo'}</span>
        )}
      </header>

      <p className="rb-card__desc">{robot.description}</p>

      <div className="rb-card__alerts" aria-label="Alertas em aberto">
        <span className="rb-card__label">Em aberto</span>
        <CountChips critical={open.critical} warning={open.warning} />
      </div>

      <dl className="rb-card__meta">
        <div>
          <dt>Última execução</dt>
          <dd title={fmtDateTime(last?.started_at)}>
            {last ? (
              <>
                {fmtRelative(last.started_at)}
                <span className="rb-muted"> · {TRIGGER[last.trigger] || last.trigger} · {fmtDuration(last.duration_ms)}</span>
              </>
            ) : (
              '—'
            )}
          </dd>
        </div>
        <div>
          <dt>Próxima</dt>
          <dd title={cfg.cron_expression}>
            {cfg.cron_error ? (
              <span className="rb-text-danger">cron inválido</span>
            ) : robot.next_run_at ? (
              <>
                <CalendarClock size={12} aria-hidden="true" /> {fmtRelative(robot.next_run_at)}
                <span className="rb-muted"> · {describeCron(cfg.cron_expression)}</span>
              </>
            ) : (
              <span className="rb-muted">sem agendamento</span>
            )}
          </dd>
        </div>
      </dl>
      {last?.status === 'failed' && last.error_message && <p className="rb-card__error">{last.error_message}</p>}

      <footer className="ui-toolbar rb-card__actions">
        {canExecute && (
          <button type="button" className="btn btn-primary btn-sm" onClick={() => onExecute(robot)} disabled={running}>
            <Play size={14} /> {running ? 'Executando…' : 'Executar agora'}
          </button>
        )}
        {canWrite && (
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => onConfigure(robot)}>
            <Settings2 size={14} /> Configurar
          </button>
        )}
        <button
          type="button"
          className="btn btn-ghost btn-sm rb-card__history"
          onClick={() => onHistory(robot)}
          title="Histórico de execuções"
          aria-label="Histórico de execuções"
        >
          <History size={14} />
          {robot.stats?.total_executions > 0 && <span>{robot.stats.total_executions}</span>}
        </button>
      </footer>
    </article>
  );
}

export default RobotCard;
