import { api } from '../../../shared/services/api';

export const rolesService = {
  getRoles: () => api.get('/roles'),

  getRole: (id) => api.get(`/roles/${id}`),

  createRole: (data) => api.post('/roles', data),

  updateRole: (id, data) => api.put(`/roles/${id}`, data),

  deleteRole: (id) => api.delete(`/roles/${id}`),

  assignPermissions: (id, permissions) => api.post(`/roles/${id}/permissions`, { permissions }),
};