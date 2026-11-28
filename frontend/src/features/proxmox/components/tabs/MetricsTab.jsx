import React from 'react';
import { Activity, List, Network } from 'lucide-react';
import { formatUptime } from './utils';
import LineChart from '../../../../shared/components/charts/LineChart';

function MetricsTab({ rrddata, journal, netstat, loading, timeframe = 'hour', onTimeframeChange }) {
  const points = (key) =>
    (rrddata || [])
      .map((entry) => {
        const x = Number(entry.time);
        const y = Number(entry[key]);
        return Number.isFinite(x) && Number.isFinite(y) ? { x, y } : null;
      })
      .filter(Boolean)
      .sort((a, b) => a.x - b.x);

  const cpuPctPoints = points('cpu').map((p) => ({ x: p.x, y: p.y * 100 }));
  const iowaitPctPoints = points('iowait').map((p) => ({ x: p.x, y: p.y * 100 }));
  const memPctPoints = (() => {
    const result = [];
    for (const entry of rrddata || []) {
      const x = Number(entry.time);
      const total = Number(entry.memtotal);
      const used = Number(entry.memused);
      if (Number.isFinite(x) && total > 0 && Number.isFinite(used)) {
        result.push({ x, y: (used / total) * 100 });
      }
    }
    return result.sort((a, b) => a.x - b.x);
  })();
  const netInPoints = points('netin');
  const netOutPoints = points('netout').map((p) => ({ x: p.x, y: -p.y }));
  const loadPoints = points('loadavg');

  const hasRrd = rrddata && rrddata.length > 0;
  const hasJournal = Array.isArray(journal) && journal.length > 0;
  const hasNetstat = Array.isArray(netstat) && netstat.length > 0;

  return (
    <div>
      <div className="card mb-4">
        <div className="card-header" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
          <h3 className="card-title">
            <Activity size={18} style={{ marginRight: 8 }} />RRD
          </h3>
          <div style={{ display: 'flex', gap: 4 }}>
            {['hour', 'day', 'week', 'month'].map((tf) => (
              <button
                key={tf}
                type="button"
                className={`btn btn-sm ${timeframe === tf ? 'btn-primary' : 'btn-secondary'}`}
                onClick={() => onTimeframeChange && onTimeframeChange(tf)}
              >
                {tf}
              </button>
            ))}
            <span className="badge badge-info ml-2">{rrddata?.length || 0}</span>
          </div>
        </div>
        {hasRrd ? (
          <div style={{ display: 'grid', gap: 16, padding: 4 }}>
            <div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 12, marginBottom: 6, fontSize: 13 }}>
                <strong>CPU</strong>
                <span style={{ color: 'var(--chart-1)' }}>● uso</span>
                <span style={{ color: 'var(--chart-2)' }}>● iowait</span>
              </div>
              <LineChart
                series={[
                  { label: 'cpu', color: 'var(--chart-1)', points: cpuPctPoints },
                  { label: 'iowait', color: 'var(--chart-2)', points: iowaitPctPoints },
                ]}
                yLabel="%"
                yFormat={(v) => `${v.toFixed(0)}%`}
              />
            </div>
            <div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 12, marginBottom: 6, fontSize: 13 }}>
                <strong>Memória</strong>
                <span style={{ color: 'var(--chart-3)' }}>● usada %</span>
              </div>
              <LineChart
                series={[{ label: 'memused', color: 'var(--chart-3)', points: memPctPoints }]}
                yLabel="%"
                yFormat={(v) => `${v.toFixed(0)}%`}
              />
            </div>
            <div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 12, marginBottom: 6, fontSize: 13 }}>
                <strong>Rede</strong>
                <span style={{ color: 'var(--chart-2)' }}>● in</span>
                <span style={{ color: 'var(--chart-4)' }}>● out</span>
              </div>
              <LineChart
                series={[
                  { label: 'netin', color: 'var(--chart-2)', points: netInPoints },
                  { label: 'netout', color: 'var(--chart-4)', points: netOutPoints },
                ]}
                yLabel="KiB/s"
                yFormat={(v) => (Math.abs(v) >= 1024 ? `${(v / 1024).toFixed(1)}M` : `${v.toFixed(0)}K`)}
              />
            </div>
            <div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 12, marginBottom: 6, fontSize: 13 }}>
                <strong>Load Average</strong>
                <span style={{ color: 'var(--chart-5)' }}>● loadavg</span>
              </div>
              <LineChart
                series={[{ label: 'loadavg', color: 'var(--chart-5)', points: loadPoints }]}
                yLabel="load"
                yFormat={(v) => v.toFixed(2)}
              />
            </div>
          </div>
        ) : (
          <div className="empty-state">
            <Activity size={48} className="empty-state-icon" />
            <h3 className="empty-state-title">Nenhuma métrica RRD encontrada</h3>
          </div>
        )}
      </div>

      <div className="card mb-4">
        <div className="card-header">
          <h3 className="card-title"><List size={18} style={{ marginRight: 8 }} />Journal</h3>
          {hasJournal && <span className="badge badge-info ml-2">{journal.length}</span>}
        </div>
        {hasJournal ? (
          <pre className="log-output" style={{ maxHeight: '420px', overflow: 'auto' }}>
            {journal.map((line, idx) => (
              <div key={idx} className="log-line">{typeof line === 'string' ? line : JSON.stringify(line)}</div>
            ))}
          </pre>
        ) : (
          <div className="empty-state">
            <List size={48} className="empty-state-icon" />
            <h3 className="empty-state-title">Nenhuma entrada de journal encontrada</h3>
          </div>
        )}
      </div>

      <div className="card">
        <div className="card-header">
          <h3 className="card-title"><Network size={18} style={{ marginRight: 8 }} />Netstat</h3>
          {hasNetstat && <span className="badge badge-info ml-2">{netstat.length}</span>}
        </div>
        {hasNetstat ? (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr>
                  {Object.keys(netstat[0] || {}).slice(0, 8).map((h) => (
                    <th key={h}>{h}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {netstat.slice(0, 50).map((row, idx) => (
                  <tr key={idx}>
                    {Object.keys(netstat[0] || {}).slice(0, 8).map((h) => (
                      <td key={h}>{row?.[h] ?? '-'}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="empty-state">
            <Network size={48} className="empty-state-icon" />
            <h3 className="empty-state-title">Nenhum dado de netstat encontrado</h3>
          </div>
        )}
      </div>
    </div>
  );
}

export default MetricsTab;
