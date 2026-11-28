import React, { useEffect, useMemo, useState } from 'react';
import { Search } from 'lucide-react';
import { Section } from '../../../shared/components/ui';
import { pbsService, PBS_NODE } from '../services/pbsService';

const PARAM_RE = /\{([a-z0-9-]+)\}/g;

// Generic read over every PBS GET (read-only, gated per area), driven by the
// catalog the backend generates from the PBS API schema.
function ExplorerSection({ target }) {
  const [catalog, setCatalog] = useState({ reads: [], excluded: [] });
  const [catalogError, setCatalogError] = useState('');
  const [filter, setFilter] = useState('');
  const [selected, setSelected] = useState(null);
  const [pathValues, setPathValues] = useState({});
  const [queryValues, setQueryValues] = useState({});
  const [input, setInput] = useState('/');
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    pbsService.readCatalog().then((c) => setCatalog(c || { reads: [], excluded: [] })).catch((err) => setCatalogError(err.message));
  }, []);

  const load = async (path, params) => {
    setLoading(true);
    setError('');
    try {
      setData(await pbsService.read(target, path, params));
      setInput(path);
    } catch (err) {
      setError(err.message);
      setData(null);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load('/');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target.id]);

  const pick = (e) => {
    setSelected(e);
    const pv = {};
    [...e.path.matchAll(PARAM_RE)].forEach(([, name]) => {
      pv[name] = name === 'node' ? PBS_NODE : '';
    });
    setPathValues(pv);
    setQueryValues({});
  };

  const runSelected = (ev) => {
    ev.preventDefault();
    const path = selected.path.replace(PARAM_RE, (_, name) => pathValues[name] || '');
    load(path, queryValues);
  };

  const groups = useMemo(() => {
    const q = filter.trim().toLowerCase();
    const out = {};
    (catalog.reads || []).forEach((r) => {
      if (q && !`${r.path} ${r.description}`.toLowerCase().includes(q)) return;
      const top = r.path.split('/')[1] || '/';
      (out[top] = out[top] || []).push(r);
    });
    return Object.entries(out);
  }, [catalog, filter]);

  const children = Array.isArray(data)
    ? data.map((d) => d && (d.subdir || d.store || d.name || d.id)).filter((x) => x !== undefined && x !== null && typeof x !== 'object')
    : [];
  const crumbs = input.split('/').filter(Boolean);

  return (
    <div className="pbs-explorer">
      <Section title="Endpoints de leitura" subtitle={`${(catalog.reads || []).length} GETs da API do PBS. Cada área exige a permissão pbs.<área>.read.`}>
        {catalogError && <div className="error-message">{catalogError}</div>}
        <input className="form-input mb-2" placeholder="Filtrar caminhos" value={filter} onChange={(e) => setFilter(e.target.value)} />
        <div className="pbs-explorer__list">
          {groups.map(([top, reads]) => (
            <div key={top}>
              <div className="pbs-subtitle">/{top}</div>
              {reads.map((r) => (
                <button
                  key={r.path}
                  type="button"
                  className={`pbs-explorer__item ${selected?.path === r.path ? 'active' : ''} ${r.allowed ? '' : 'pbs-explorer__item--denied'}`}
                  title={r.description}
                  onClick={() => pick(r)}
                >
                  <code>{r.path}</code>
                </button>
              ))}
            </div>
          ))}
        </div>
        {(catalog.excluded || []).length > 0 && (
          <details className="mt-2">
            <summary className="text-muted text-sm">{catalog.excluded.length} endpoints fora de propósito</summary>
            <ul className="text-sm">
              {catalog.excluded.map((x) => (
                <li key={`${x.method} ${x.path}`}><code>{x.method} {x.path}</code> — {x.reason}</li>
              ))}
            </ul>
          </details>
        )}
      </Section>

      <Section title="Resultado">
        {selected && (
          <form className="pbs-explorer__form" onSubmit={runSelected}>
            <div className="text-sm"><code>GET {selected.path}</code> — {selected.description} <span className="text-muted">({selected.permission})</span></div>
            {Object.keys(pathValues).map((name) => (
              <label key={name} className="pbs-inline">
                <span className="form-label">{`{${name}}`} *</span>
                <input className="form-input" required value={pathValues[name]} onChange={(e) => setPathValues((v) => ({ ...v, [name]: e.target.value }))} />
              </label>
            ))}
            {(selected.params || []).map((p) => (
              <label key={p.name} className="pbs-inline" title={p.help}>
                <span className="form-label">{p.name}{p.required ? ' *' : ''}</span>
                {p.enum ? (
                  <select className="form-input" value={queryValues[p.name] || ''} required={p.required}
                    onChange={(e) => setQueryValues((v) => ({ ...v, [p.name]: e.target.value }))}>
                    <option value="">(padrão)</option>
                    {p.enum.map((o) => <option key={o} value={o}>{o}</option>)}
                  </select>
                ) : (
                  <input className="form-input" required={p.required} value={queryValues[p.name] || ''}
                    placeholder={p.type === 'bool' ? '1 / 0' : ''}
                    onChange={(e) => setQueryValues((v) => ({ ...v, [p.name]: e.target.value }))} />
                )}
              </label>
            ))}
            <button type="submit" className="btn btn-primary btn-sm"><Search size={14} /> GET</button>
          </form>
        )}
        <form className="px-explorer-path" onSubmit={(e) => { e.preventDefault(); load(input.startsWith('/') ? input : `/${input}`); }}>
          <input className="form-input" value={input} onChange={(e) => setInput(e.target.value)} />
          <button type="submit" className="btn btn-secondary btn-sm"><Search size={14} /> GET</button>
        </form>
        <div className="px-explorer-crumbs">
          <button type="button" onClick={() => load('/')}>/</button>
          {crumbs.map((c, i) => (
            <React.Fragment key={i}>
              <button type="button" onClick={() => load(`/${crumbs.slice(0, i + 1).join('/')}`)}>{c}</button>
              {i < crumbs.length - 1 && <span>/</span>}
            </React.Fragment>
          ))}
        </div>
        {loading && <div className="loading"><div className="spinner"></div></div>}
        {error && <div className="error-message">{error}</div>}
        {!loading && children.length > 0 && (
          <div className="px-action-bar">
            {children.map((c) => (
              <button key={c} type="button" className="btn btn-secondary btn-sm" onClick={() => load(`${input === '/' ? '' : input}/${c}`)}>{String(c)}</button>
            ))}
          </div>
        )}
        {!loading && data !== null && <pre className="px-task__log" style={{ maxHeight: 520 }}>{JSON.stringify(data, null, 2)}</pre>}
      </Section>
    </div>
  );
}

export default ExplorerSection;
