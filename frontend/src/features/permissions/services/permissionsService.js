import { api } from '../../../shared/services/api';

export const permissionsService = {
  getPermissions: () => api.get('/permissions'),
};