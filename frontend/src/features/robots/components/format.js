import { AlertOctagon, AlertTriangle, CheckCircle2, Info, Loader2, XCircle } from 'lucide-react';

export const STATUS = {
  ok: { label: 'OK', badge: 'badge-success', icon: CheckCircle2 },
  alert: { label: 'Alerta', badge: 'badge-warning', icon: AlertTriangle },
  failed: { label: 'Falhou', badge: 'badge-danger', icon: XCircle },
  running: { label: 'Executando', badge: 'badge-info', icon: Loader2 },
};

export const SEVERITY = {
  critical: { label: 'Crítico', plural: 'Críticos', badge: 'badge-danger', icon: AlertOctagon },
  warning: { label: 'Aviso', plural: 'Avisos', badge: 'badge-warning', icon: AlertTriangle },
  info: { label: 'Info', plural: 'Informativos', badge: 'badge-info', icon: Info },
};

export const SEVERITY_ORDER = ['critical', 'warning', 'info'];

export const TRIGGER = { manual: 'Manual', schedule: 'Agendada' };

export const CRON_PRESETS = [
  { label: 'A cada 5 min', value: '*/5 * * * *' },
  { label: 'A cada 15 min', value: '*/15 * * * *' },
  { label: 'A cada hora', value: '0 * * * *' },
  { label: 'Diário 07:00', value: '0 7 * * *' },
];

export function describeCron(expr) {
  const e = (expr || '').trim().replace(/\s+/g, ' ');
  const preset = CRON_PRESETS.find((p) => p.value === e);
  if (preset) return preset.label;
  let m = e.match(/^\*\/(\d+) \* \* \* \*$/);
  if (m) return `A cada ${m[1]} min`;
  m = e.match(/^(\d+) \*\/(\d+) \* \* \*$/);
  if (m) return `A cada ${m[2]} h (minuto ${m[1]})`;
  m = e.match(/^(\d+) \* \* \* \*$/);
  if (m) return `A cada hora, no minuto ${m[1]}`;
  m = e.match(/^(\d+) (\d+) \* \* \*$/);
  if (m) return `Diário ${m[2].padStart(2, '0')}:${m[1].padStart(2, '0')}`;
  return e;
}

export function fmtDateTime(iso) {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  return d.toLocaleString('pt-BR', { dateStyle: 'short', timeStyle: 'short' });
}

export function fmtRelative(iso, now = Date.now()) {
  if (!iso) return '';
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return '';
  const diff = t - now;
  const abs = Math.abs(diff);
  const min = Math.round(abs / 60000);
  let text;
  if (min < 1) text = 'menos de 1 min';
  else if (min < 60) text = `${min} min`;
  else if (min < 48 * 60) text = `${Math.round(min / 60)} h`;
  else text = `${Math.round(min / 1440)} dias`;
  return diff < 0 ? `há ${text}` : `em ${text}`;
}

export function fmtDuration(ms) {
  if (ms === undefined || ms === null) return '—';
  if (ms < 1000) return `${ms} ms`;
  const s = ms / 1000;
  if (s < 60) return `${s.toFixed(1)} s`;
  return `${Math.floor(s / 60)} min ${Math.round(s % 60)} s`;
}
