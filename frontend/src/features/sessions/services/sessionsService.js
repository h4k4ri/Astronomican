import { api, endpoints } from '../../../shared/services/api';

export const sessionsService = {
  list: () => api.get(endpoints.auth.sessions),
  revoke: (id) => api.delete(endpoints.auth.session(id)),
  revokeOthers: () => api.delete(endpoints.auth.sessionsOthers),
};
