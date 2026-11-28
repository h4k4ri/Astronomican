import React, { useCallback, useEffect, useState } from 'react';
import { Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react';
import { serviceFor } from './TaskProgress';
import ActionButton from './ActionButton';

function cell(value) {
  if (value === undefined || value === null || value === '') return '-';
  if (typeof value === 'boolean') return value ? 'sim' : 'não';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

/**
 * Lists a Proxmox collection (generic read) with create/edit/delete actions.
 *
 * props:
 *  catalog, target, readPath, readParams
 *  title, columns: [{ key, label, render? }]
 *  rowKey(row)               stable key
 *  create: { action, path?, initialParams? }
 *  update: { action, path(row), initialParams?(row) }
 *  remove: { action, path(row), confirmText?(row) }
 *  rowActions(row, refresh)  extra buttons
 *  transform(data)           normalise the API payload to an array
 *  emptyText
 */
function ResourceTable({ catalog, target, readPath, readParams, title, columns, rowKey, create, update, remove, rowActions, transform, emptyText }) {
  const [rows, setRows] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const data = await serviceFor(target).read(target, readPath, readParams);
      const list = transform ? transform(data) : Array.isArray(data) ? data : [];
      setRows(list);
    } catch (err) {
      setError(err.message || 'Falha ao carregar');
      setRows([]);
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target.type, target.id, readPath, JSON.stringify(readParams || {})]);

  useEffect(() => {
    load();
  }, [load]);

  const hasRowActions = update || remove || rowActions;

  return (
    <div className="card px-resource">
      <div className="card-header flex-between">
        <h3 className="card-title">{title}</h3>
        <div className="flex gap-sm">
          <button type="button" className="btn btn-secondary btn-sm" onClick={load} title="Recarregar">
            <RefreshCw size={14} />
          </button>
          {create && (
            <ActionButton
              catalog={catalog}
              actionKey={create.action}
              target={target}
              path={create.path}
              initialParams={create.initialParams}
              icon={Plus}
              className="btn btn-primary btn-sm"
              label={create.label || 'Adicionar'}
              onDone={load}
            />
          )}
        </div>
      </div>
      {/* Spinner only on the first load: reloading must not unmount the rows,
          whose buttons may own an open dialog that shows the finished task. */}
      {loading && rows.length === 0 && !error ? (
        <div className="loading"><div className="spinner"></div></div>
      ) : error ? (
        <div className="error-message">{error}</div>
      ) : rows.length === 0 ? (
        <div className="empty-state"><p className="text-muted">{emptyText || 'Nada encontrado.'}</p></div>
      ) : (
        <div className="table-responsive">
          <table className="table">
            <thead>
              <tr>
                {columns.map((c) => (
                  <th key={c.key}>{c.label}</th>
                ))}
                {hasRowActions && <th>Ações</th>}
              </tr>
            </thead>
            <tbody>
              {rows.map((row, i) => (
                <tr key={rowKey ? rowKey(row) : i}>
                  {columns.map((c) => (
                    <td key={c.key}>{c.render ? c.render(row) : cell(row[c.key])}</td>
                  ))}
                  {hasRowActions && (
                    <td>
                      <div className="px-row-actions">
                        {rowActions?.(row, load)}
                        {update && (
                          <ActionButton
                            catalog={catalog}
                            actionKey={update.action}
                            target={target}
                            path={update.path(row)}
                            initialParams={update.initialParams?.(row)}
                            icon={Pencil}
                            label={null}
                            onDone={load}
                          />
                        )}
                        {remove && (
                          <ActionButton
                            catalog={catalog}
                            actionKey={remove.action}
                            target={target}
                            path={remove.path(row)}
                            confirmText={remove.confirmText?.(row)}
                            icon={Trash2}
                            label={null}
                            onDone={load}
                          />
                        )}
                      </div>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

export default ResourceTable;
