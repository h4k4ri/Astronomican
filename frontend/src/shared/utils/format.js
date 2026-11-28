// Shared display formatters (pt-BR). Every helper accepts missing values and
// returns '-' for them, so callers can pass raw API fields straight in.

const UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];

const isMissing = (v) => v === null || v === undefined || v === '' || Number.isNaN(Number(v));

/** 1536 -> "1.5 KiB". */
export function formatBytes(bytes, digits = 1) {
  if (isMissing(bytes)) return '-';
  let value = Number(bytes);
  if (value === 0) return '0 B';
  let unit = 0;
  while (Math.abs(value) >= 1024 && unit < UNITS.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(unit === 0 ? 0 : digits)} ${UNITS[unit]}`;
}

/** Bytes per second. */
export function formatRate(bytesPerSecond) {
  if (isMissing(bytesPerSecond)) return '-';
  return `${formatBytes(bytesPerSecond)}/s`;
}

/** Seconds -> "3d 4h 12m" (drops leading zero parts). */
export function formatUptime(seconds) {
  if (isMissing(seconds)) return '-';
  const s = Math.max(0, Math.floor(Number(seconds)));
  if (s === 0) return '-';
  const days = Math.floor(s / 86400);
  const hours = Math.floor((s % 86400) / 3600);
  const minutes = Math.floor((s % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h ${minutes}m`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  if (minutes > 0) return `${minutes}m`;
  return `${s}s`;
}

/** used/total -> percent (0-100, one decimal), 0 when total is unknown. */
export function percent(used, total) {
  const u = Number(used);
  const t = Number(total);
  if (!t || !Number.isFinite(u) || !Number.isFinite(t)) return 0;
  return Math.round((u / t) * 1000) / 10;
}

export function formatPercent(value, digits = 1) {
  if (isMissing(value)) return '-';
  return `${Number(value).toFixed(digits)}%`;
}

/** Threshold level used by usage bars and badges: >90 danger, >80 warning. */
export function usageLevel(pct) {
  if (pct > 90) return 'danger';
  if (pct > 80) return 'warning';
  return 'ok';
}

/** Unix seconds -> "há 3 horas". */
export function formatAge(epochSeconds) {
  if (isMissing(epochSeconds) || !Number(epochSeconds)) return '-';
  const diff = Math.round(Date.now() / 1000 - Number(epochSeconds));
  const rtf = new Intl.RelativeTimeFormat('pt-BR', { numeric: 'auto' });
  if (Math.abs(diff) < 60) return rtf.format(-diff, 'second');
  if (Math.abs(diff) < 3600) return rtf.format(-Math.round(diff / 60), 'minute');
  if (Math.abs(diff) < 86400) return rtf.format(-Math.round(diff / 3600), 'hour');
  if (Math.abs(diff) < 86400 * 60) return rtf.format(-Math.round(diff / 86400), 'day');
  return rtf.format(-Math.round(diff / (86400 * 30)), 'month');
}

/** Unix seconds -> local date/time. */
export function formatDateTime(epochSeconds) {
  if (isMissing(epochSeconds) || !Number(epochSeconds)) return '-';
  return new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'short' }).format(new Date(Number(epochSeconds) * 1000));
}
