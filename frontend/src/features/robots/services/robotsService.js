import { api, endpoints } from '../../../shared/services/api';

const asArray = (v) => (Array.isArray(v) ? v : []);

export const robotsService = {
  /** { robots: [...], categories: [...], total, timezone } */
  list: async () => {
    const data = await api.get(endpoints.robots.list);
    return {
      robots: asArray(data?.robots),
      categories: asArray(data?.categories),
      timezone: data?.timezone || '',
    };
  },

  get: (id) => api.get(endpoints.robots.byId(id)),

  /** Partial update: only the fields present are changed. Returns the robot. */
  updateConfig: (id, patch) => api.put(endpoints.robots.config(id), patch),

  /** Starts a run in the background. Returns the execution (status "running"). */
  execute: async (id) => {
    const data = await api.post(endpoints.robots.execute(id), {});
    return data?.execution;
  },

  executions: async (id, { limit = 20, offset = 0 } = {}) => {
    const data = await api.get(`${endpoints.robots.executions(id)}?limit=${limit}&offset=${offset}`);
    return { executions: asArray(data?.executions), total: data?.total || 0 };
  },

  /** Full execution with its report. */
  execution: (execId) => api.get(endpoints.robots.execution(execId)),

  /** Polls an execution until it leaves "running" (or the timeout passes). */
  waitFor: async (execId, { interval = 2000, timeout = 6 * 60 * 1000, signal } = {}) => {
    const started = Date.now();
    for (;;) {
      if (signal?.aborted) throw new Error('cancelado');
      const exec = await api.get(endpoints.robots.execution(execId));
      if (exec?.status !== 'running') return exec;
      if (Date.now() - started > timeout) return exec;
      await new Promise((r) => setTimeout(r, interval));
    }
  },

  connections: async () => asArray(await api.get('/proxmox/connections')),

  /** The API answers { integrations: [...], total }; only Slack ones can notify. */
  slackIntegrations: async () => {
    const data = await api.get('/integrations');
    const list = Array.isArray(data) ? data : asArray(data?.integrations);
    return list.filter((i) => i.type === 'slack');
  },
};
