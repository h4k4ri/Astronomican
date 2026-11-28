import { api } from './api';

// Client for the backend's audited Proxmox action engine and generic reads.
//
// A "target" says where an action runs:
//   { type: 'node', id: <Astronomican node id>, connectionId?: <connection id> }
//   { type: 'connection', id: <connection id> }

function query(path, params = {}) {
  const search = new URLSearchParams({ path });
  Object.entries(params).forEach(([k, v]) => {
    if (v !== undefined && v !== null && v !== '') search.set(k, String(v));
  });
  return search.toString();
}

let catalogPromise = null;

export const pveService = {
  catalog({ refresh = false } = {}) {
    if (!catalogPromise || refresh) {
      catalogPromise = api.get('/proxmox/actions').catch((err) => {
        catalogPromise = null;
        throw err;
      });
    }
    return catalogPromise;
  },

  run(target, key, { path = {}, params = {}, confirm = false } = {}) {
    const body = { path, params, confirm };
    if (target.type === 'node') {
      return api.post(`/nodes/${target.id}/actions/${encodeURIComponent(key)}`, body);
    }
    return api.post(`/proxmox/connections/${target.id}/actions/${encodeURIComponent(key)}`, body);
  },

  // Node-relative read: path like "/qemu/100/config".
  readNode(nodeId, path, params) {
    return api.get(`/nodes/${nodeId}/read?${query(path, params)}`);
  },

  // Absolute read: path like "/cluster/ha/resources".
  readConnection(connectionId, path, params) {
    return api.get(`/proxmox/connections/${connectionId}/read?${query(path, params)}`);
  },

  read(target, path, params) {
    if (target.type === 'node') return this.readNode(target.id, path, params);
    return this.readConnection(target.id, path, params);
  },

  taskStatus(target, node, upid) {
    const rel = `/tasks/${upid}/status`;
    if (target.type === 'connection' || target.connectionId) {
      return this.readConnection(target.connectionId || target.id, `/nodes/${node}${rel}`);
    }
    return this.readNode(target.id, rel);
  },

  taskLog(target, node, upid) {
    const rel = `/tasks/${upid}/log`;
    if (target.type === 'connection' || target.connectionId) {
      return this.readConnection(target.connectionId || target.id, `/nodes/${node}${rel}`, { limit: 200 });
    }
    return this.readNode(target.id, rel, { limit: 200 });
  },

  audit(params = {}) {
    const search = new URLSearchParams();
    Object.entries(params).forEach(([k, v]) => v !== undefined && v !== '' && search.set(k, String(v)));
    return api.get(`/audit?${search.toString()}`);
  },

  fetchFingerprint(apiUrl) {
    return api.post('/proxmox/fingerprint', { api_url: apiUrl });
  },
};

export const mcpService = {
  listTokens: () => api.get('/mcp/tokens'),
  createToken: (name, ttlDays) => api.post('/mcp/tokens', { name, ttl_days: ttlDays }),
  revokeToken: (id) => api.delete(`/mcp/tokens/${id}`),
  listConnections: () => api.get('/mcp/connections'),
  enableConnection: (id, tokenId, tokenSecret) =>
    api.put(`/mcp/connections/${id}`, { token_id: tokenId, token_secret: tokenSecret }),
  disableConnection: (id) => api.delete(`/mcp/connections/${id}`),
  audit: (limit = 100, offset = 0) => api.get(`/mcp/audit?limit=${limit}&offset=${offset}`),
};
