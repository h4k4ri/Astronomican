import { api } from '../../../shared/services/api';

// Client for the backend agents module (/api/v1/agents): node agents, their
// one-time enrollment tokens, the jobs dispatched to them and their image cache.
export const agentsService = {
  list: () => api.get('/agents'),
  get: (id) => api.get(`/agents/${id}`),
  ca: () => api.get('/agents/ca'),
  jobs: (agentId = '', limit = 50) => {
    const q = new URLSearchParams({ limit: String(limit) });
    if (agentId) q.set('agent_id', agentId);
    return api.get(`/agents/jobs?${q.toString()}`);
  },
  listTokens: () => api.get('/agents/enrollment-tokens'),
  createToken: (nodeId, ttlMinutes) => api.post('/agents/enrollment-tokens', { node_id: nodeId, ttl_minutes: ttlMinutes }),
  deleteToken: (id) => api.delete(`/agents/enrollment-tokens/${id}`),
  revoke: (id) => api.post(`/agents/${id}/revoke`, {}),
  // Returns { token, delivery, grace_until, token_file, update_command } once.
  rotateToken: (id, { graceMinutes, deliver = true } = {}) => api.post(`/agents/${id}/token/rotate`, {
    deliver,
    ...(graceMinutes ? { grace_minutes: Number(graceMinutes) } : {}),
  }),
  remove: (id) => api.delete(`/agents/${id}`),
  listImages: (id) => api.get(`/agents/${id}/images`),
  downloadImage: (id, data) => api.post(`/agents/${id}/images`, data),
  deleteImage: (id, name) => api.delete(`/agents/${id}/images/${encodeURIComponent(name)}`),
  // Nodes to bind a token to (needs nodes.read).
  listNodes: () => api.get('/nodes'),
};

// Single-quote a value for a POSIX shell command shown to the admin.
function sq(v) {
  return `'${String(v).replace(/'/g, `'"'"'`)}'`;
}

/**
 * The command an admin runs as root on the node: download the agent and the
 * install script from this Astronomican, check them against the SHA-256 the API
 * reported, then install + enroll (CA pinned by fingerprint).
 */
export function buildInstallCommand({ origin, dist = {}, server, token, fingerprint }) {
  const base = `${origin}/api/v1/agent-dist`;
  const bin = 'astronomican-agent-linux-amd64';
  const lines = [
    'cd "$(mktemp -d)"',
    // -k: the Astronomican web certificate may be self-signed; integrity comes from the SHA-256 below.
    `curl -fsSLk -o ${bin} ${base}/${bin}`,
    `curl -fsSLk -o install.sh ${base}/install.sh`,
  ];
  // Downloads use -k, so never emit a command that runs them without the hash check.
  if (!dist[bin] || !dist['install.sh']) return '';
  lines.push(`printf '%s  %s\\n' ${dist[bin]} ${bin} ${dist['install.sh']} install.sh | sha256sum -c -`);
  lines.push(`sh install.sh --binary ./${bin} --server ${sq(server)} --token ${sq(token)} --ca-fingerprint ${sq(fingerprint)}`);
  return lines.join(' && \\\n');
}
