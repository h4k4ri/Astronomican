export const API_URL = import.meta.env.VITE_API_URL || '/api/v1';

export function resolveApiUrl(path) {
  return new URL(path, getApiBaseUrl()).toString();
}

export function resolveWebSocketUrl(path) {
  const apiBaseUrl = getApiBaseUrl();
  const websocketBaseUrl = new URL(apiBaseUrl.toString());
  websocketBaseUrl.protocol = apiBaseUrl.protocol === 'https:' ? 'wss:' : 'ws:';
  return new URL(path, websocketBaseUrl).toString();
}

function getApiBaseUrl() {
  if (/^https?:\/\//i.test(API_URL)) {
    return new URL(API_URL);
  }

  return new URL(API_URL, window.location.origin);
}

// CSRF: double-submit cookie. The backend sets a readable `csrf_token` cookie
// and every unsafe request must echo it in the X-CSRF-Token header.
const CSRF_COOKIE = 'csrf_token';
const CSRF_HEADER = 'X-CSRF-Token';
const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS']);

let csrfFetchPromise = null;

function readCsrfCookie() {
  const match = document.cookie
    .split(';')
    .map(part => part.trim())
    .find(part => part.startsWith(`${CSRF_COOKIE}=`));
  return match ? decodeURIComponent(match.slice(CSRF_COOKIE.length + 1)) : '';
}

async function fetchCsrfToken() {
  if (!csrfFetchPromise) {
    csrfFetchPromise = fetch(`${API_URL}/auth/csrf`, { method: 'GET', credentials: 'include' })
      .then(async response => {
        const payload = await parseResponse(response);
        if (!response.ok) {
          throw new Error(extractErrorMessage(payload, 'Failed to obtain CSRF token'));
        }
        return payload?.data?.csrf_token || readCsrfCookie();
      })
      .finally(() => {
        csrfFetchPromise = null;
      });
  }
  return csrfFetchPromise;
}

async function getCsrfToken({ forceRefresh = false } = {}) {
  if (!forceRefresh) {
    const fromCookie = readCsrfCookie();
    if (fromCookie) {
      return fromCookie;
    }
  }
  return fetchCsrfToken();
}

function isUnsafeMethod(method) {
  return !SAFE_METHODS.has(String(method || 'GET').toUpperCase());
}

function isCsrfFailure(response, payload) {
  return response.status === 403 && /csrf/i.test(extractErrorMessage(payload, ''));
}

let isRefreshing = false;
let refreshSubscribers = [];

function subscribeTokenRefresh(callback) {
  refreshSubscribers.push(callback);
}

function onTokenRefreshed() {
  refreshSubscribers.forEach(callback => callback());
  refreshSubscribers = [];
}

async function parseResponse(response) {
  const contentType = response.headers.get('content-type') || '';

  if (response.status === 204) {
    return null;
  }

  if (contentType.includes('application/json')) {
    return response.json();
  }

  const text = await response.text();
  return text ? { message: text } : null;
}

function extractErrorMessage(payload, fallback = 'Request failed') {
  if (!payload) {
    return fallback;
  }

  const error = payload.error;

  if (typeof error === 'string' && error.trim()) {
    return error;
  }

  if (error && typeof error === 'object') {
    return error.details || error.message || error.code || payload.message || fallback;
  }

  return payload.message || fallback;
}

async function refreshAccessToken() {
  if (isRefreshing) {
    return new Promise(resolve => {
      subscribeTokenRefresh(resolve);
    });
  }

  isRefreshing = true;

  try {
    const response = await fetch(`${API_URL}/auth/refresh`, {
      method: 'POST',
      credentials: 'include',
      headers: { [CSRF_HEADER]: await getCsrfToken() },
    });

    if (!response.ok) {
      throw new Error('Refresh failed');
    }

    await parseResponse(response);
    onTokenRefreshed();
  } catch (error) {
    throw error;
  } finally {
    isRefreshing = false;
  }
}

async function request(endpoint, options = {}) {
  const url = `${API_URL}${endpoint}`;
  const hasBody = options.body !== undefined && options.body !== null;
  const headers = {
    ...options.headers,
  };

  if (hasBody && !headers['Content-Type']) {
    headers['Content-Type'] = 'application/json';
  }

  const config = {
    ...options,
    headers,
    credentials: 'include',
  };

  delete config.withCredentials;
  delete config._retry;
  delete config._csrfRetry;

  const unsafe = isUnsafeMethod(config.method);
  if (unsafe) {
    headers[CSRF_HEADER] = await getCsrfToken();
  }

  let response = await fetch(url, config);
  let payload = await parseResponse(response);

  // Token missing/rotated (e.g. after login on another tab): fetch a fresh one
  // and retry once.
  if (unsafe && isCsrfFailure(response, payload) && !options._csrfRetry) {
    options._csrfRetry = true;
    headers[CSRF_HEADER] = await getCsrfToken({ forceRefresh: true });
    response = await fetch(url, config);
    payload = await parseResponse(response);
  }

  const isAuthEndpoint = endpoint.startsWith('/auth/');

  if (response.status === 401 && !options._retry && !isAuthEndpoint) {
    options._retry = true;

    try {
      await refreshAccessToken();
      response = await fetch(url, config);
      payload = await parseResponse(response);
    } catch (refreshError) {
      window.location.href = '/login';
      throw refreshError;
    }
  }

  if (!response.ok) {
    // The HTTP status goes with the error so callers can tell "not allowed"
    // from "failed" without guessing from the message text.
    const error = new Error(extractErrorMessage(payload, response.statusText || 'Request failed'));
    error.status = response.status;
    throw error;
  }

  if (payload && typeof payload === 'object' && 'success' in payload) {
    if (payload.success === false) {
      throw new Error(extractErrorMessage(payload));
    }

    if ('data' in payload) {
      return payload.data;
    }
  }

  return payload;
}

export const endpoints = {
  auth: {
    login: '/auth/login',
    refresh: '/auth/refresh',
    logout: '/auth/logout',
    logoutAll: '/auth/logout-all',
    me: '/auth/me',
    sessions: '/auth/sessions',
    session: (id) => `/auth/sessions/${id}`,
    sessionsOthers: '/auth/sessions/others',
  },
  proxmox: {
    connections: '/proxmox/connections',
    connection: (id) => `/proxmox/connections/${id}`,
    testConnection: (id) => `/proxmox/connections/${id}/test`,
    syncNodes: (id) => `/proxmox/connections/${id}/sync-nodes`,
    nodes: (id) => `/proxmox/connections/${id}/nodes`,
    cluster: (id) => `/proxmox/connections/${id}/cluster`,
    executions: '/proxmox/executions',
  },
  nodes: {
    list: '/nodes',
    metrics: '/nodes/metrics',
    byId: (id) => `/nodes/${id}`,
    details: (id) => `/nodes/${id}/details`,
    services: (id) => `/nodes/${id}/services`,
    tasks: (id) => `/nodes/${id}/tasks`,
    taskStatus: (id, upid) => `/nodes/${id}/tasks/${upid}`,
    dns: (id) => `/nodes/${id}/dns`,
    time: (id) => `/nodes/${id}/time`,
    storage: (id) => `/nodes/${id}/storage`,
    storageContent: (id, storage) => `/nodes/${id}/storage/${storage}/content`,
    disks: (id) => `/nodes/${id}/disks`,
    rrddata: (id) => `/nodes/${id}/rrddata`,
    network: (id) => `/nodes/${id}/network`,
    aptRepositories: (id) => `/nodes/${id}/apt/repositories`,
    aptVersions: (id) => `/nodes/${id}/apt/versions`,
    aptChangelog: (id, packageName) => `/nodes/${id}/apt/changelog?name=${encodeURIComponent(packageName)}`,
    hardwarePci: (id) => `/nodes/${id}/hardware/pci`,
    hardwareUsb: (id) => `/nodes/${id}/hardware/usb`,
    scanNfs: (id) => `/nodes/${id}/scan/nfs`,
    scanLvm: (id) => `/nodes/${id}/scan/lvm`,
    scanIscsi: (id) => `/nodes/${id}/scan/iscsi`,
    scanZfs: (id) => `/nodes/${id}/scan/zfs`,
    journal: (id) => `/nodes/${id}/journal`,
    netstat: (id) => `/nodes/${id}/netstat`,
    firewallRules: (id) => `/nodes/${id}/firewall/rules`,
    firewallOptions: (id) => `/nodes/${id}/firewall/options`,
    firewallLog: (id) => `/nodes/${id}/firewall/log`,
    syslog: (id) => `/nodes/${id}/syslog`,
    qemu: (id) => `/nodes/${id}/qemu`,
    qemuConfig: (id, vmid) => `/nodes/${id}/qemu/${vmid}/config`,
    qemuVncSession: (id, vmid) => `/nodes/${id}/qemu/${vmid}/vnc-session`,
    lxc: (id) => `/nodes/${id}/lxc`,
    vncshell: (id) => `/nodes/${id}/vncshell`,
    ssh: (id) => `/nodes/${id}/ssh`,
  },
  users: '/users',
  user: (id) => `/users/${id}`,
  userRoles: (id) => `/users/${id}/roles`,
  userRole: (id, roleName) => `/users/${id}/roles/${roleName}`,
  roles: '/roles',
  role: (id) => `/roles/${id}`,
  rolePermissions: (id) => `/roles/${id}/permissions`,
  rolePermission: (id, permName) => `/roles/${id}/permissions/${permName}`,
  permissions: '/permissions',
  robots: {
    list: '/robots',
    byId: (id) => `/robots/${encodeURIComponent(id)}`,
    config: (id) => `/robots/${encodeURIComponent(id)}/config`,
    execute: (id) => `/robots/${encodeURIComponent(id)}/execute`,
    executions: (id) => `/robots/${encodeURIComponent(id)}/executions`,
    execution: (execId) => `/robots/executions/${encodeURIComponent(execId)}`,
  },
  cloudinit: {
    images: '/cloudinit/images',
    image: (id) => `/cloudinit/images/${id}`,
    templates: '/cloudinit/templates',
    template: (id) => `/cloudinit/templates/${id}`,
    users: '/cloudinit/users',
    user: (id) => `/cloudinit/users/${id}`,
    networkOptions: '/cloudinit/network-options',
    pools: (connectionId) => `/cloudinit/pools?connection_id=${encodeURIComponent(connectionId)}`,
    deployments: '/cloudinit/deployments',
    deployment: (id) => `/cloudinit/deployments/${id}`,
    deploymentStart: (id) => `/cloudinit/deployments/${id}/start`,
    deploymentStop: (id) => `/cloudinit/deployments/${id}/stop`,
  },
  jobs: {
    list: '/jobs',
    byId: (id) => `/jobs/${id}`,
    events: (id) => `/jobs/${id}/events`,
  },
};

export const api = {
  get: (endpoint, options = {}) => request(endpoint, { method: 'GET', ...options }),
  post: (endpoint, data, options = {}) =>
    request(endpoint, { method: 'POST', body: JSON.stringify(data), ...options }),
  put: (endpoint, data, options = {}) =>
    request(endpoint, { method: 'PUT', body: JSON.stringify(data), ...options }),
  delete: (endpoint, options = {}) => request(endpoint, { method: 'DELETE', ...options }),

  getById: (endpointFn, id, options = {}) => request(endpointFn(id), { method: 'GET', ...options }),
  putById: (endpointFn, id, data, options = {}) =>
    request(endpointFn(id), { method: 'PUT', body: JSON.stringify(data), ...options }),
  deleteById: (endpointFn, id, options = {}) => request(endpointFn(id), { method: 'DELETE', ...options }),

  getByIds: (endpointFn, id1, id2, options = {}) =>
    request(endpointFn(id1, id2), { method: 'GET', ...options }),
};
