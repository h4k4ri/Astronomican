// Formatters live in shared/utils/format.js; re-exported here for the tabs.
export { formatBytes, formatUptime } from '../../../../shared/utils/format';

export function formatTaskStarttime(starttime) {
  if (starttime === null || starttime === undefined || starttime === '') {
    return { relative: '-', absolute: '' };
  }

  const numeric = typeof starttime === 'number' ? starttime : Number(starttime);
  if (Number.isNaN(numeric)) {
    return { relative: String(starttime), absolute: '' };
  }

  const date = new Date(numeric * 1000);
  if (Number.isNaN(date.getTime())) {
    return { relative: String(starttime), absolute: '' };
  }

  const diffMs = Date.now() - date.getTime();
  const diffSec = Math.round(diffMs / 1000);
  const absFormatter = new Intl.DateTimeFormat('pt-BR', {
    dateStyle: 'short',
    timeStyle: 'medium',
  });
  const absolute = absFormatter.format(date);

  const relFormatter = new Intl.RelativeTimeFormat('pt-BR', { numeric: 'auto' });
  let relative;
  if (diffSec < 60) {
    relative = relFormatter.format(-diffSec, 'second');
  } else if (diffSec < 3600) {
    relative = relFormatter.format(-Math.round(diffSec / 60), 'minute');
  } else if (diffSec < 86400) {
    relative = relFormatter.format(-Math.round(diffSec / 3600), 'hour');
  } else if (diffSec < 86400 * 30) {
    relative = relFormatter.format(-Math.round(diffSec / 86400), 'day');
  } else if (diffSec < 86400 * 365) {
    relative = relFormatter.format(-Math.round(diffSec / (86400 * 30)), 'month');
  } else {
    relative = relFormatter.format(-Math.round(diffSec / (86400 * 365)), 'year');
  }

  return { relative, absolute };
}
