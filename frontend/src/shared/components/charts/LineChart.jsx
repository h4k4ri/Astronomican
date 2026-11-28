import React from 'react';

// Dependency-free SVG line chart shared by the node and guest metric views.
// series: [{ label, color (CSS var), points: [{ x: unix seconds, y }] }]

function formatTick(seconds, span) {
  const d = new Date(seconds * 1000);
  if (span > 2 * 86400) return d.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit' });
  return d.toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' });
}

function LineChart({ series, height = 180, yLabel, yFormat = (v) => v.toFixed(2), xTicks = 4 }) {
  const width = 720;
  const padding = { top: 16, right: 16, bottom: 28, left: 56 };
  const innerW = width - padding.left - padding.right;
  const innerH = height - padding.top - padding.bottom;

  const allPoints = series.flatMap((s) => s.points);
  if (allPoints.length === 0) {
    return (
      <div className="empty-state" style={{ minHeight: height }}>
        <h3 className="empty-state-title">Sem dados para plotar</h3>
      </div>
    );
  }

  const xs = allPoints.map((p) => p.x);
  const ys = allPoints.map((p) => p.y);
  const minX = Math.min(...xs);
  const maxX = Math.max(...xs);
  const minY = Math.min(0, ...ys);
  const rawMaxY = Math.max(...ys, 0);
  const maxY = rawMaxY === 0 ? 1 : rawMaxY * 1.1;

  const xScale = (x) => padding.left + ((x - minX) / (maxX - minX || 1)) * innerW;
  const yScale = (y) => padding.top + innerH - ((y - minY) / (maxY - minY || 1)) * innerH;

  const yTicks = 4;
  const yTickValues = Array.from({ length: yTicks + 1 }, (_, i) => (minY + ((maxY - minY) * i) / yTicks));
  const xTickValues = Array.from({ length: xTicks + 1 }, (_, i) => Math.floor(minX + ((maxX - minX) * i) / xTicks));

  const buildPath = (points) => {
    if (points.length === 0) return '';
    return points
      .map((p, i) => `${i === 0 ? 'M' : 'L'} ${xScale(p.x).toFixed(2)} ${yScale(p.y).toFixed(2)}`)
      .join(' ');
  };

  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      preserveAspectRatio="xMidYMid meet"
      style={{ width: '100%', height: 'auto', display: 'block' }}
    >
      {yTickValues.map((v, i) => {
        const y = yScale(v);
        return (
          <g key={`y-${i}`}>
            <line x1={padding.left} x2={width - padding.right} y1={y} y2={y} strokeWidth="1" style={{ stroke: 'var(--chart-grid)' }} />
            <text x={padding.left - 8} y={y + 4} textAnchor="end" fontSize="10" style={{ fill: 'var(--chart-axis)' }}>
              {yFormat(v)}
            </text>
          </g>
        );
      })}
      {xTickValues.map((v, i) => {
        const x = xScale(v);
        return (
          <g key={`x-${i}`}>
            <line x1={x} x2={x} y1={padding.top} y2={height - padding.bottom} strokeWidth="1" style={{ stroke: 'var(--chart-grid)', opacity: 0.6 }} />
            <text x={x} y={height - padding.bottom + 16} textAnchor="middle" fontSize="10" style={{ fill: 'var(--chart-axis)' }}>
              {formatTick(v, maxX - minX)}
            </text>
          </g>
        );
      })}
      {yLabel && (
        <text
          x={12}
          y={padding.top + innerH / 2}
          textAnchor="middle"
          fontSize="10"
          style={{ fill: 'var(--chart-axis)' }}
          transform={`rotate(-90 12 ${padding.top + innerH / 2})`}
        >
          {yLabel}
        </text>
      )}
      {series.map((s) => (
        <path
          key={s.label}
          d={buildPath(s.points)}
          fill="none"
          style={{ stroke: s.color }}
          strokeWidth="2"
          strokeLinejoin="round"
          strokeLinecap="round"
        />
      ))}
    </svg>
  );
}

export default LineChart;
