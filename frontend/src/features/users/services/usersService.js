import { api } from '../../../shared/services/api';

export const usersService = {
  getUsers: () => api.get('/users'),

  getUser: (id) => api.get(`/users/${id}`),

  createUser: (data) => api.post('/users', data),

  updateUser: (id, data) => api.put(`/users/${id}`, data),

  deleteUser: (id) => api.delete(`/users/${id}`),

  assignRoles: (id, roles) => api.post(`/users/${id}/roles`, { roles }),
};