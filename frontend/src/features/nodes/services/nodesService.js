import { api, endpoints } from '../../../shared/services/api';

export const nodesService = {
  getAllNodes: () => api.get(endpoints.nodes.list),

  getNodeMetrics: () => api.get(endpoints.nodes.metrics),

  getNodeDetails: (id) => api.getById(endpoints.nodes.details, id),

  getNodeTasks: (id) => api.getById(endpoints.nodes.tasks, id),

  getNodeStorage: (id) => api.getById(endpoints.nodes.storage, id),

  getNodeStorageContent: (id, storage) =>
    api.getByIds(endpoints.nodes.storageContent, id, storage),

  getNodeDisks: (id) => api.getById(endpoints.nodes.disks, id),

  getNodeRRDData: (id, timeframe = 'hour', cf = 'AVERAGE') =>
    api.get(`${endpoints.nodes.rrddata(id)}?timeframe=${timeframe}&cf=${cf}`),

  getNodeAptRepositories: (id) => api.getById(endpoints.nodes.aptRepositories, id),

  getNodeAptVersions: (id) => api.getById(endpoints.nodes.aptVersions, id),

  getNodeAptChangelog: (id, packageName) =>
    api.get(endpoints.nodes.aptChangelog(id, packageName)),

  getNodeHardwarePCI: (id) => api.getById(endpoints.nodes.hardwarePci, id),

  getNodeHardwareUSB: (id) => api.getById(endpoints.nodes.hardwareUsb, id),

  getNodeScanNFS: (id) => api.getById(endpoints.nodes.scanNfs, id),

  getNodeScanLVM: (id) => api.getById(endpoints.nodes.scanLvm, id),

  getNodeScanISCSI: (id) => api.getById(endpoints.nodes.scanIscsi, id),

  getNodeScanZFS: (id) => api.getById(endpoints.nodes.scanZfs, id),

  getNodeJournal: (id, lines = 50) =>
    api.get(`${endpoints.nodes.journal(id)}?lines=${lines}`),

  getNodeNetstat: (id) => api.getById(endpoints.nodes.netstat, id),

  getNodeSyslog: (id, lines = 50) =>
    api.get(`${endpoints.nodes.syslog(id)}?lines=${lines}`),

  getNodeQemu: (id) => api.getById(endpoints.nodes.qemu, id),

  getNodeQemuConfig: (id, vmid) => api.get(endpoints.nodes.qemuConfig(id, vmid)),

  createNodeQemuVncSession: (id, vmid) => api.post(endpoints.nodes.qemuVncSession(id, vmid)),

  createNodeShellSession: (id) => api.post(endpoints.nodes.vncshell(id), {}),

  getNodeLXC: (id) => api.getById(endpoints.nodes.lxc, id),

  getNodeSSHAccess: (id) => api.getById(endpoints.nodes.ssh, id),

  updateNodeSSHAccess: (id, sshData) => api.putById(endpoints.nodes.ssh, id, sshData),

  deleteNodeSSHAccess: (id) => api.deleteById(endpoints.nodes.ssh, id),
  forgetNodeSSHHostKey: (id) => api.delete(`/nodes/${id}/ssh/host-key`),
};
