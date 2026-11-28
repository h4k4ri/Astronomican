import { api } from '../../../shared/services/api';

export const panelsService = {
  // The API answers { panels: [...], total }; widgets come embedded.
  list: async () => {
    const data = await api.get('/panels');
    const list = Array.isArray(data) ? data : data?.panels;
    return Array.isArray(list) ? list : [];
  },
  create: (name) => api.post('/panels', { name, config: {} }),
  update: (id, data) => api.put(`/panels/${id}`, data),
  remove: (id) => api.delete(`/panels/${id}`),
  createWidget: (panelId, widget) => api.post(`/panels/${panelId}/widgets`, widget),
  updateWidget: (widgetId, widget) => api.put(`/panels/widgets/${widgetId}`, widget),
  removeWidget: (widgetId) => api.delete(`/panels/widgets/${widgetId}`),
};
