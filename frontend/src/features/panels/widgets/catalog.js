// Widget types and the config fields each one uses. Shared by the editor and
// the renderer so a widget saved here always renders the same everywhere.

export const WIDGET_TYPES = {
  stat_card: {
    label: 'Indicador',
    description: 'Um número do cluster com legenda.',
    fields: ['connection_id', 'metric'],
    defaults: { connection_id: 'all', metric: 'vms_running' },
  },
  counter: {
    label: 'Contador',
    description: 'Um número em destaque.',
    fields: ['connection_id', 'metric'],
    defaults: { connection_id: 'all', metric: 'nodes_online' },
  },
  chart_bar: {
    label: 'Comparação por nó',
    description: 'Barras com CPU, memória ou disco de cada nó.',
    fields: ['connection_id', 'node_metric'],
    defaults: { connection_id: 'all', node_metric: 'cpu' },
  },
  chart_line: {
    label: 'Tendência de um nó',
    description: 'Série temporal de CPU, memória ou rede.',
    fields: ['node_id', 'series', 'timeframe'],
    defaults: { series: 'cpu', timeframe: 'hour' },
  },
  table: {
    label: 'Top convidados',
    description: 'VMs e containers que mais consomem.',
    fields: ['connection_id', 'sort', 'limit'],
    defaults: { connection_id: 'all', sort: 'cpu', limit: 5 },
  },
};

export const TIMEFRAMES = { hour: 'Última hora', day: 'Último dia', week: 'Última semana', month: 'Último mês' };

export function parseConfig(config) {
  if (!config) return {};
  if (typeof config === 'object') return config;
  try {
    return JSON.parse(config);
  } catch {
    return {};
  }
}

/** Legacy widgets (before live data) only had a static value. */
export const isLegacyWidget = (type, config) =>
  !Object.keys(WIDGET_TYPES[type]?.defaults || {}).some((k) => k in config) && 'value' in config;
