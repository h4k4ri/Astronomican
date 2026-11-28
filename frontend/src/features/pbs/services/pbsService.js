import { api } from '../../../shared/services/api';

// Client for the backend's Proxmox Backup Server module: connections, the
// audited PBS action engine and the generic read.
//
// It is also the `service` of a PBS action target, so the shared action
// components (ActionButton, ResourceTable, TaskProgress) talk to PBS:
//   { type: 'connection', id: <PBS connection id>, service: pbsService }

// PBS addresses its single node as "localhost" in every /nodes path.
export const PBS_NODE = 'localhost';

function query(path, params = {}) {
  const search = new URLSearchParams({ path });
  Object.entries(params || {}).forEach(([k, v]) => {
    if (v !== undefined && v !== null && v !== '') search.set(k, String(v));
  });
  return search.toString();
}

export const pbsService = {
  listConnections: () => api.get('/pbs/connections'),
  createConnection: (data) => api.post('/pbs/connections', data),
  updateConnection: (id, data) => api.put(`/pbs/connections/${id}`, data),
  deleteConnection: (id) => api.delete(`/pbs/connections/${id}`),
  testConnection: (id) => api.post(`/pbs/connections/${id}/test`, {}),
  fetchFingerprint: (apiUrl) => api.post('/pbs/fingerprint', { api_url: apiUrl }),

  catalog: () => api.get('/pbs/actions'),
  readCatalog: () => api.get('/pbs/reads'),

  run(target, key, { path = {}, params = {}, confirm = false } = {}) {
    return api.post(`/pbs/connections/${target.id}/actions/${encodeURIComponent(key)}`, { path, params, confirm });
  },

  read(target, path, params) {
    return api.get(`/pbs/connections/${target.id}/read?${query(path, params)}`);
  },

  taskStatus(target, node, upid) {
    return this.read(target, `/nodes/${node || PBS_NODE}/tasks/${upid}/status`);
  },

  taskLog(target, node, upid) {
    return this.read(target, `/nodes/${node || PBS_NODE}/tasks/${upid}/log`, { limit: 200 });
  },

  waitTask(target, upid, timeoutSeconds = 60) {
    return api.post(`/pbs/connections/${target.id}/tasks/wait`, { upid, timeout_seconds: timeoutSeconds });
  },
};

export function pbsTarget(connectionId) {
  return { type: 'connection', id: connectionId, service: pbsService };
}
