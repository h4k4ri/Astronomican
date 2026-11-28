import { api } from '../../../shared/services/api';

export const authService = {
  login: (email, password) => {
    return api.post('/auth/login', { email, password }, { withCredentials: true });
  },

  logout: () => {
    return api.post('/auth/logout', {}, { withCredentials: true });
  },

  logoutAll: () => {
    return api.post('/auth/logout-all', {}, { withCredentials: true });
  },

  refresh: () => {
    return api.post('/auth/refresh', {}, { withCredentials: true });
  },

  me: () => {
    return api.get('/auth/me');
  },
};