import { api } from '../../../shared/services/api';

export const proxmoxService = {
  getConnections: () => api.get('/proxmox/connections'),

  getConnection: (id) => api.get(`/proxmox/connections/${id}`),

  createConnection: (data) => api.post('/proxmox/connections', data),

  updateConnection: (id, data) => api.put(`/proxmox/connections/${id}`, data),

  deleteConnection: (id) => api.delete(`/proxmox/connections/${id}`),

  testConnection: (id) => api.post(`/proxmox/connections/${id}/test`),

  syncNodes: (id) => api.post(`/proxmox/connections/${id}/sync-nodes`),

  getNodes: (id) => api.get(`/proxmox/connections/${id}/nodes`),

  getCluster: (id) => api.get(`/proxmox/connections/${id}/cluster`),

  getClusterCatalog: (id) => api.get(`/proxmox/connections/${id}/cluster/catalog`),

  getClusterEndpoint: (id, name) =>
    api.get(`/proxmox/connections/${id}/cluster/endpoint?name=${encodeURIComponent(name)}`),

  getSyncExecutions: () => api.get('/proxmox/executions'),
};
