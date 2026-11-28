import { api, endpoints } from '../../../shared/services/api';

export const cloudinitService = {
  getImages: () => api.get(endpoints.cloudinit.images),
  getImage: (id) => api.getById(endpoints.cloudinit.image, id),
  createImage: (data) => api.post(endpoints.cloudinit.images, data),
  deleteImage: (id) => api.deleteById(endpoints.cloudinit.image, id),

  getTemplates: () => api.get(endpoints.cloudinit.templates),
  getTemplate: (id) => api.getById(endpoints.cloudinit.template, id),
  createTemplate: (data) => api.post(endpoints.cloudinit.templates, data),
  deleteTemplate: (id) => api.deleteById(endpoints.cloudinit.template, id),

  getUsers: () => api.get(endpoints.cloudinit.users),
  getUser: (id) => api.getById(endpoints.cloudinit.user, id),
  createUser: (data) => api.post(endpoints.cloudinit.users, data),
  deleteUser: (id) => api.deleteById(endpoints.cloudinit.user, id),

  getNetworkOptions: (nodeId) => api.get(`${endpoints.cloudinit.networkOptions}?node_id=${encodeURIComponent(nodeId)}`),

  getResourcePools: (connectionId) => api.get(endpoints.cloudinit.pools(connectionId)),

  // How jobs for a node run: { kind: 'agent' | 'ssh', agent_id }.
  getExecutor: (connectionId, nodeName) => api.get(`/cloudinit/executor?connection_id=${encodeURIComponent(connectionId)}&node_name=${encodeURIComponent(nodeName)}`),

  getDeployments: () => api.get(endpoints.cloudinit.deployments),
  getDeployment: (id) => api.getById(endpoints.cloudinit.deployment, id),
  createDeployment: (data) => api.post(endpoints.cloudinit.deployments, data),
  deleteDeployment: (id) => api.deleteById(endpoints.cloudinit.deployment, id),
  startDeployment: (id) => api.post(endpoints.cloudinit.deploymentStart(id)),
  stopDeployment: (id) => api.post(endpoints.cloudinit.deploymentStop(id)),

  getJobs: (limit = 50) => api.get(`${endpoints.jobs.list}?limit=${limit}`),
  getJob: (id) => api.getById(endpoints.jobs.byId, id),
  getJobEvents: (id) => api.get(endpoints.jobs.events(id)),
};
