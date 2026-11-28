export function fmtDate(v) {
  return v ? new Date(v).toLocaleString() : '-';
}

export function fmtBytes(n) {
  if (!n && n !== 0) return '-';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let i = 0;
  let v = Number(n);
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i += 1;
  }
  return `${v.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

/** Days until a date (negative when past). */
export function daysUntil(v) {
  if (!v) return null;
  return Math.floor((new Date(v).getTime() - Date.now()) / 86400000);
}
