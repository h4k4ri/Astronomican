import React, { useMemo, useState } from 'react';
import { CheckCircle2, PlugZap, Search } from 'lucide-react';
import { EmptyState, KeyValue, Section } from '../../../shared/components/ui';
import { SEVERITY, SEVERITY_ORDER, TRIGGER, fmtDateTime, fmtDuration } from './format';
import { StatusBadge } from './RobotCard';

const SLACK_STATUS = {
  sent: 'enviado',
  failed: 'falhou',
  not_configured: 'não configurado',
  nothing_to_send: 'nada novo para enviar',
};

function FindingsTable({ findings }) {
  return (
    <div className="table-responsive">
      <table className="table rb-table">
        <thead>
          <tr>
            <th>Conexão</th>
            <th>Nó</th>
            <th>Recurso</th>
            <th>Mensagem</th>
            <th>Valor / limite</th>
          </tr>
        </thead>
        <tbody>
          {findings.map((f, i) => (
            <tr key={`${f.fingerprint || i}-${i}`}>
              <td>{f.connection_name || '—'}</td>
              <td>{f.node || '—'}</td>
              <td>{f.resource ? <code className="rb-code">{f.resource}</code> : '—'}</td>
              <td className="rb-table__msg">{f.message}</td>
              <td className="rb-nowrap">
                {f.value || '—'}
                {f.threshold && <span className="rb-muted"> / {f.threshold}</span>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ReportView({ execution }) {
  const report = execution.report;
  const [query, setQuery] = useState('');

  const groups = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = (report?.findings || []).filter(
      (f) => !q || [f.connection_name, f.node, f.resource, f.message, f.check].some((v) => (v || '').toLowerCase().includes(q)),
    );
    return SEVERITY_ORDER.map((sev) => ({ sev, items: list.filter((f) => f.severity === sev) })).filter((g) => g.items.length > 0);
  }, [report, query]);

  const n = report?.notification;
  const failedConns = (report?.connections || []).filter((c) => c.status === 'error');

  return (
    <div className="rb-report">
      <KeyValue
        items={[
          ['Situação', <StatusBadge key="s" status={execution.status} />],
          ['Gatilho', `${TRIGGER[execution.trigger] || execution.trigger}${execution.triggered_by_name ? ` · ${execution.triggered_by_name}` : ''}`],
          ['Início', fmtDateTime(execution.started_at)],
          ['Duração', fmtDuration(execution.duration_ms)],
          ['Conexões verificadas', String(execution.connections_checked ?? (report?.connections || []).length)],
          ['Achados', `${execution.critical_count} crítico(s), ${execution.warning_count} aviso(s), ${execution.info_count} informativo(s)`],
          ...(n ? [['Notificação', `Slack: ${SLACK_STATUS[n.slack] || n.slack}${n.slack_error ? ` (${n.slack_error})` : ''} · ${n.new} novo(s), ${n.resolved} resolvido(s)${n.in_app ? ` · ${n.in_app} no app` : ''}`]] : []),
        ]}
      />

      {execution.status === 'failed' && execution.error_message && <div className="error-message">{execution.error_message}</div>}
      {report?.legacy && <p className="rb-muted rb-small">Relatório do antigo robô “Health Check”, convertido para o formato atual.</p>}

      {failedConns.length > 0 && (
        <Section icon={PlugZap} title="Conexões com falha">
          <ul className="rb-list">
            {failedConns.map((c) => (
              <li key={c.id}>
                <strong>{c.name}</strong> — <span className="rb-muted">{c.error}</span>
              </li>
            ))}
          </ul>
        </Section>
      )}

      {report && (report.findings || []).length > 0 && (
        <div className="rb-report__filter">
          <Search size={14} aria-hidden="true" />
          <input className="form-input" placeholder="Filtrar por nó, recurso ou mensagem" value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
      )}

      {report && groups.length === 0 && !query && execution.status !== 'failed' && (
        <EmptyState icon={CheckCircle2} title="Nenhum problema encontrado" description="Todas as verificações passaram nesta execução." />
      )}

      {groups.map(({ sev, items }) => {
        const s = SEVERITY[sev];
        return (
          <Section key={sev} icon={s.icon} title={`${s.plural} (${items.length})`} className={`rb-sev rb-sev--${sev}`} flush>
            <FindingsTable findings={items} />
          </Section>
        );
      })}
      {report?.findings_truncated && <p className="rb-muted rb-small">Lista limitada aos primeiros {report.findings.length} achados; os totais acima incluem todos.</p>}

      {(report?.resolved || []).length > 0 && (
        <Section icon={CheckCircle2} title={`Resolvidos nesta execução (${report.resolved.length})`} className="rb-sev rb-sev--resolved">
          <ul className="rb-list">
            {report.resolved.map((r) => (
              <li key={r.fingerprint}>
                <span className="rb-muted">{[r.connection_name, r.node].filter(Boolean).join(' / ')}</span> {r.message}
              </li>
            ))}
          </ul>
        </Section>
      )}
    </div>
  );
}

export default ReportView;
