import React, { useCallback, useEffect, useState } from 'react';
import { ArrowLeft, History, RefreshCw } from 'lucide-react';
import { EmptyState, Loading, Modal } from '../../../shared/components/ui';
import { robotsService } from '../services/robotsService';
import { TRIGGER, fmtDateTime, fmtDuration } from './format';
import { CountChips, StatusBadge } from './RobotCard';
import ReportView from './ReportView';

const PAGE = 20;

function HistoryModal({ robot, initialExecutionId, refreshKey, onClose }) {
  const [list, setList] = useState({ executions: [], total: 0 });
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [selected, setSelected] = useState(null); // full execution
  const [loadingReport, setLoadingReport] = useState(false);

  const load = useCallback(
    async (nextOffset) => {
      setLoading(true);
      setError('');
      try {
        setList(await robotsService.executions(robot.id, { limit: PAGE, offset: nextOffset }));
        setOffset(nextOffset);
      } catch (err) {
        setError(err.message);
      } finally {
        setLoading(false);
      }
    },
    [robot.id],
  );

  const open = useCallback(async (id) => {
    setLoadingReport(true);
    setError('');
    try {
      setSelected(await robotsService.execution(id));
    } catch (err) {
      setError(err.message);
    } finally {
      setLoadingReport(false);
    }
  }, []);

  useEffect(() => {
    load(0);
  }, [load, refreshKey]);

  useEffect(() => {
    if (initialExecutionId) open(initialExecutionId);
  }, [initialExecutionId, open]);

  // Refresh an open report that was still running when it was opened.
  useEffect(() => {
    if (selected?.status === 'running' && refreshKey) open(selected.id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [refreshKey]);

  return (
    <Modal
      size="xl"
      icon={History}
      kicker={selected ? 'Relatório da execução' : 'Histórico'}
      title={robot.name}
      onClose={onClose}
      footer={
        selected ? (
          <button type="button" className="btn btn-secondary" onClick={() => setSelected(null)}>
            <ArrowLeft size={14} /> Voltar ao histórico
          </button>
        ) : (
          <>
            <span className="rb-muted rb-small rb-grow">{list.total} execução(ões)</span>
            <button type="button" className="btn btn-secondary btn-sm" disabled={offset === 0 || loading} onClick={() => load(Math.max(0, offset - PAGE))}>Anterior</button>
            <button type="button" className="btn btn-secondary btn-sm" disabled={offset + PAGE >= list.total || loading} onClick={() => load(offset + PAGE)}>Próxima</button>
          </>
        )
      }
    >
      {error && <div className="error-message">{error}</div>}
      {loadingReport ? (
        <Loading />
      ) : selected ? (
        <ReportView execution={selected} />
      ) : loading ? (
        <Loading />
      ) : list.executions.length === 0 ? (
        <EmptyState icon={History} title="Nenhuma execução ainda" description="Execute o robô ou aguarde o próximo agendamento." />
      ) : (
        <>
          <div className="ui-toolbar rb-history__toolbar">
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => load(offset)}>
              <RefreshCw size={14} /> Atualizar
            </button>
          </div>
          <div className="table-responsive">
            <table className="table rb-table">
              <thead>
                <tr>
                  <th>Quando</th>
                  <th>Situação</th>
                  <th>Alertas</th>
                  <th>Gatilho</th>
                  <th>Conexões</th>
                  <th>Duração</th>
                </tr>
              </thead>
              <tbody>
                {list.executions.map((e) => (
                  <tr
                    key={e.id}
                    className="clickable-row"
                    tabIndex={0}
                    onClick={() => open(e.id)}
                    onKeyDown={(ev) => (ev.key === 'Enter' || ev.key === ' ') && (ev.preventDefault(), open(e.id))}
                  >
                    <td className="rb-nowrap">{fmtDateTime(e.started_at)}</td>
                    <td><StatusBadge status={e.status} /></td>
                    <td>
                      {e.status === 'failed' ? (
                        <span className="rb-muted rb-small" title={e.error_message}>{(e.error_message || '').slice(0, 60) || '—'}</span>
                      ) : e.status === 'running' ? (
                        '—'
                      ) : (
                        <CountChips critical={e.critical_count} warning={e.warning_count} emptyLabel="Nenhum" />
                      )}
                    </td>
                    <td>
                      {TRIGGER[e.trigger] || e.trigger}
                      {e.triggered_by_name && <span className="rb-muted"> · {e.triggered_by_name}</span>}
                    </td>
                    <td>{e.connections_checked}</td>
                    <td className="rb-nowrap">{fmtDuration(e.duration_ms)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </Modal>
  );
}

export default HistoryModal;
