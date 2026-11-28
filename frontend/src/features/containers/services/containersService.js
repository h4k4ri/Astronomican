import { pveService } from '../../../shared/services/pveService';
import { proxmoxService } from '../../proxmox/services/proxmoxService';
import { cloudinitService } from '../../cloudinit/services/cloudinitService';

// Every call goes through the backend's audited action engine (writes) or
// its generic read proxy (reads), so RBAC and audit apply as everywhere else.

const asList = (v) => (Array.isArray(v) ? v : []);

export const containersService = {
  listConnections: async () => asList(await proxmoxService.getConnections()).filter((c) => c.is_active !== false),

  listNodes: async (connectionId) => asList(await proxmoxService.getNodes(connectionId)),

  // Containers of one cluster, from /cluster/resources.
  listContainers: async (connectionId) =>
    asList(await pveService.readConnection(connectionId, '/cluster/resources', { type: 'vm' })).filter((r) => r.type === 'lxc'),

  usedVMIDs: async (connectionId) =>
    asList(await pveService.readConnection(connectionId, '/cluster/resources', { type: 'vm' })).map((r) => Number(r.vmid)),

  nextVMID: async (connectionId) => Number(await pveService.readConnection(connectionId, '/cluster/nextid')),

  storages: async (nodeId, content) =>
    asList(await pveService.readNode(nodeId, '/storage', { content, enabled: 1 })).filter((s) => s.active !== 0),

  templates: async (nodeId, storage) =>
    asList(await pveService.readNode(nodeId, `/storage/${storage}/content`, { content: 'vztmpl' })),

  appliances: async (nodeId) => asList(await pveService.readNode(nodeId, '/aplinfo')),

  bridges: async (nodeId) => asList(await pveService.readNode(nodeId, '/network', { type: 'any_bridge' })),

  // SDN is optional: a cluster without it (or a user without sdn.read) just
  // has no VNets to offer.
  vnets: async (connectionId) => {
    try {
      return asList(await pveService.readConnection(connectionId, '/cluster/sdn/vnets'));
    } catch {
      return [];
    }
  },

  pools: async (connectionId) => {
    try {
      return asList(await pveService.readConnection(connectionId, '/pools'));
    } catch {
      return [];
    }
  },

  // Saved cloud-init users carry reusable SSH public keys.
  cloudinitUsers: async () => {
    try {
      return asList(await cloudinitService.getUsers());
    } catch {
      return [];
    }
  },

  createContainer: (nodeId, params) => pveService.run({ type: 'node', id: nodeId }, 'lxc.create', { params }),

  downloadAppliance: (nodeId, storage, template) =>
    pveService.run({ type: 'node', id: nodeId }, 'storage.template.download', { params: { storage, template } }),

  downloadURL: (nodeId, storage, params) =>
    pveService.run({ type: 'node', id: nodeId }, 'storage.download_url', { path: { storage }, params: { ...params, content: 'vztmpl' } }),
};
