import React, { useEffect, useState } from 'react';
import { RefreshCw, ScrollText } from 'lucide-react';
import { pveService } from '../../../shared/services/pveService';
import '../../../shared/components/actions/actions.css';

const PAGE = 50;

function AuditPage() {
  const [entries, setEntries] = useState([]);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [kind, setKind] = useState('');
  const [action, setAction] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [open, setOpen] = useState(null);

  const load = async (nextOffset = offset) => {
    setLoading(true);
    setError('');
    try {
      const data = await pveService.audit({ kind, action, limit: PAGE, offset: nextOffset });
      setEntries(data?.entries || []);
      setTotal(data?.total || 0);
      setOffset(nextOffset);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load(0);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [kind]);

  return (
    <div className="page">
      <h1 className="page-title"><ScrollText size={22} /> Auditoria</h1>
      <p className="text-muted mb-3">
        Toda ação no Proxmox (com caminho e parâmetros, senhas ocultas) e toda requisição que altera algo na API.
      </p>
      <div className="card">
        <form className="px-explorer-path" onSubmit={(e) => { e.preventDefault(); load(0); }}>
          <select className="form-input" style={{ maxWidth: 200 }} value={kind} onChange={(e) => setKind(e.target.value)}>
            <option value="">Todos os tipos</option>
            <option value="action">Ações no Proxmox</option>
            <option value="http">Requisições da API</option>
          </select>
          <input className="form-input" placeholder="Filtrar por ação (ex.: qemu.delete, /users)" value={action} onChange={(e) => setAction(e.target.value)} />
          <button type="submit" className="btn btn-secondary btn-sm"><RefreshCw size={14} /> Buscar</button>
        </form>
        {error && <div className="error-message">{error}</div>}
        {loading ? (
          <div className="loading"><div className="spinner"></div></div>
        ) : (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr>
                  <th>Quando</th>
                  <th>Usuário</th>
                  <th>Tipo</th>
                  <th>Ação</th>
                  <th>Alvo</th>
                  <th>Resultado</th>
                  <th>IP</th>
                  <th>ms</th>
                </tr>
              </thead>
              <tbody>
                {entries.map((e) => (
                  <React.Fragment key={e.id}>
                    <tr className="clickable-row" onClick={() => setOpen(open === e.id ? null : e.id)}>
                      <td>{new Date(e.created_at).toLocaleString()}</td>
                      <td>{e.user_email || '-'}</td>
                      <td><span className={`badge ${e.kind === 'action' ? 'badge-info' : 'badge-secondary'}`}>{e.kind}</span></td>
                      <td><code>{e.action}</code></td>
                      <td><code className="text-xs">{e.target || '-'}</code></td>
                      <td>
                        <span className={`badge ${e.success ? 'badge-success' : 'badge-danger'}`}>
                          {e.success ? 'ok' : 'falha'}{e.status ? ` ${e.status}` : ''}
                        </span>
                      </td>
                      <td>{e.client_ip || '-'}</td>
                      <td>{e.duration_ms}</td>
                    </tr>
                    {open === e.id && (
                      <tr>
                        <td colSpan={8}>
                          {e.error && <div className="error-message">{e.error}</div>}
                          {e.upid && <div className="text-sm">UPID: <code>{e.upid}</code></div>}
                          {e.params && <pre className="px-task__log">{JSON.stringify(e.params, null, 2)}</pre>}
                        </td>
                      </tr>
                    )}
                  </React.Fragment>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <div className="flex-between mt-3" style={{ display: 'flex', alignItems: 'center' }}>
          <span className="text-muted text-sm">{total} registros</span>
          <div className="flex gap-sm">
            <button type="button" className="btn btn-secondary btn-sm" disabled={offset === 0} onClick={() => load(Math.max(0, offset - PAGE))}>Anterior</button>
            <button type="button" className="btn btn-secondary btn-sm" disabled={offset + PAGE >= total} onClick={() => load(offset + PAGE)}>Próxima</button>
          </div>
        </div>
      </div>
    </div>
  );
}

export default AuditPage;
