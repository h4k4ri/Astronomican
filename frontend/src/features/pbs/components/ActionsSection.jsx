import React, { useMemo, useState } from 'react';
import { Search } from 'lucide-react';
import { Section } from '../../../shared/components/ui';
import ActionButton from '../../../shared/components/actions/ActionButton';
import { PBS_NODE } from '../services/pbsService';

// Every PBS action in the registry, grouped, each runnable from its own
// form. The registry is generated from the PBS API schema, so this view
// covers the whole management surface of the API.
function ActionsSection({ catalog, target }) {
  const [filter, setFilter] = useState('');
  const [showDenied, setShowDenied] = useState(false);

  const groups = useMemo(() => {
    const q = filter.trim().toLowerCase();
    const out = {};
    catalog.list.forEach((a) => {
      if (!showDenied && !a.allowed) return;
      if (q && !`${a.key} ${a.label} ${a.path} ${a.group}`.toLowerCase().includes(q)) return;
      (out[a.group] = out[a.group] || []).push(a);
    });
    return Object.entries(out).sort(([a], [b]) => a.localeCompare(b));
  }, [catalog.list, filter, showDenied]);

  const allowed = catalog.list.filter((a) => a.allowed).length;

  return (
    <Section
      title="Ações do PBS"
      subtitle={`${catalog.list.length} ações geradas da API do Proxmox Backup Server; você pode executar ${allowed}.`}
      actions={(
        <div className="pbs-inline">
          <Search size={14} />
          <input className="form-input" placeholder="Filtrar (ex.: datastore, tape, sync)" value={filter} onChange={(e) => setFilter(e.target.value)} />
          <label className="pbs-check"><input type="checkbox" checked={showDenied} onChange={(e) => setShowDenied(e.target.checked)} /> Mostrar sem permissão</label>
        </div>
      )}
    >
      {groups.length === 0 && <p className="text-muted">Nenhuma ação encontrada.</p>}
      {groups.map(([group, actions]) => (
        <div key={group} className="pbs-action-group">
          <h4 className="pbs-subtitle">{group}</h4>
          <div className="table-responsive">
            <table className="table pbs-actions-table">
              <tbody>
                {actions.map((a) => (
                  <tr key={a.key}>
                    <td className="pbs-actions-table__label">
                      {a.label}
                      {a.destructive && <span className="pbs-badge pbs-badge--danger">destrutiva</span>}
                    </td>
                    <td><code>{a.method} {a.path}</code></td>
                    <td className="text-muted text-sm">{a.permission}</td>
                    <td>
                      {a.allowed ? (
                        <ActionButton
                          catalog={catalog}
                          target={target}
                          actionKey={a.key}
                          path={a.path_params?.includes('node') ? { node: PBS_NODE } : undefined}
                          label="Executar"
                        />
                      ) : <span className="text-muted text-sm">sem permissão</span>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      ))}
    </Section>
  );
}

export default ActionsSection;
