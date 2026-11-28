import React, { useEffect, useRef, useState } from 'react';
import { Activity, RefreshCw } from 'lucide-react';
import LineChart from '../../../../shared/components/charts/LineChart';
import { EmptyState, Loading } from '../../../../shared/components/ui';
import { formatBytes } from '../../../../shared/utils/format';
import { guestRRD } from '../../services/guestData';
import './guest.css';

const TIMEFRAMES = [
  { id: 'hour', label: 'Hora' },
  { id: 'day', label: 'Dia' },
  { id: 'week', label: 'Semana' },
];

const series = (rows, key, scale = 1) =>
  rows
    .map((e) => {
      const x = Number(e.time);
      const y = Number(e[key]);
      return Number.isFinite(x) && Number.isFinite(y) ? { x, y: y * scale } : null;
    })
    .filter(Boolean);

const bytesTick = (v) => formatBytes(Math.abs(v), 0);
const rateTick = (v) => `${formatBytes(Math.abs(v), 0)}/s`;

function Chart({ title, lines, yFormat }) {
  return (
    <div className="guest-panel">
      <div className="guest-chart__legend">
        <strong>{title}</strong>
        {lines.map((l) => (
          <span key={l.label}>
            <span className="guest-chart__swatch" style={{ background: l.color }} />
            {l.label}
          </span>
        ))}
      </div>
      <LineChart series={lines} height={170} yFormat={yFormat} />
    </div>
  );
}

/** "Métricas" tab: RRD charts of a VM or container. */
function GuestMetrics({ kind, nodeId, vmid }) {
  const [timeframe, setTimeframe] = useState('hour');
  const [rows, setRows] = useState(null);
  const [error, setError] = useState('');
  const [nonce, setNonce] = useState(0);
  const forceRef = useRef(false);

  useEffect(() => {
    let cancelled = false;
    setRows(null);
    setError('');
    const force = forceRef.current;
    forceRef.current = false;
    guestRRD(nodeId, kind, vmid, timeframe, { force })
      .then((data) => {
        if (cancelled) return;
        const list = (Array.isArray(data) ? data : []).filter((e) => Number.isFinite(Number(e.time)));
        list.sort((a, b) => a.time - b.time);
        setRows(list);
      })
      .catch((err) => !cancelled && setError(err.message || 'Falha ao carregar métricas'));
    return () => {
      cancelled = true;
    };
  }, [kind, nodeId, vmid, timeframe, nonce]);

  return (
    <div>
      <div className="guest-toolbar">
        <div className="guest-tf" role="group" aria-label="Período">
          {TIMEFRAMES.map((tf) => (
            <button
              key={tf.id}
              type="button"
              className={`btn btn-sm ${timeframe === tf.id ? 'btn-primary' : 'btn-secondary'}`}
              onClick={() => setTimeframe(tf.id)}
            >
              {tf.label}
            </button>
          ))}
        </div>
        <button type="button" className="btn btn-ghost btn-sm" onClick={() => { forceRef.current = true; setNonce((n) => n + 1); }} title="Recarregar">
          <RefreshCw size={14} /> Atualizar
        </button>
      </div>

      {error ? (
        <EmptyState icon={Activity} title="Métricas indisponíveis" description={error} />
      ) : !rows ? (
        <Loading />
      ) : rows.length === 0 ? (
        <EmptyState icon={Activity} title="Sem dados de RRD" description="O Proxmox ainda não coletou métricas deste convidado." />
      ) : (
        <div className="guest-charts">
          <Chart
            title="CPU"
            yFormat={(v) => `${v.toFixed(0)}%`}
            lines={[{ label: 'uso', color: 'var(--chart-1)', points: series(rows, 'cpu', 100) }]}
          />
          <Chart
            title="Memória"
            yFormat={bytesTick}
            lines={[
              { label: 'usada', color: 'var(--chart-3)', points: series(rows, 'mem') },
              { label: 'total', color: 'var(--chart-axis)', points: series(rows, 'maxmem') },
            ]}
          />
          <Chart
            title="Rede"
            yFormat={rateTick}
            lines={[
              { label: 'entrada', color: 'var(--chart-2)', points: series(rows, 'netin') },
              { label: 'saída', color: 'var(--chart-4)', points: series(rows, 'netout') },
            ]}
          />
          <Chart
            title="Disco"
            yFormat={rateTick}
            lines={[
              { label: 'leitura', color: 'var(--chart-5)', points: series(rows, 'diskread') },
              { label: 'escrita', color: 'var(--chart-1)', points: series(rows, 'diskwrite') },
            ]}
          />
        </div>
      )}
    </div>
  );
}

export default GuestMetrics;
