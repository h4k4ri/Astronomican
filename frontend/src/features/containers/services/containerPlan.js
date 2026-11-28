// Pure helpers for the container deploy wizard: hostname patterns, IP
// ranges, VMID allocation and the lxc.create parameters. No I/O here, so the
// logic can be checked in isolation.

const HOSTNAME_RE = /^(?=.{1,63}$)[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$/;
const FQDN_RE = /^(?=.{1,253}$)[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?)*$/;

export function isValidHostname(name) {
  return FQDN_RE.test(name || '') && String(name).split('.').every((p) => HOSTNAME_RE.test(p));
}

/**
 * Expands a hostname pattern. "{n}" is the sequence number; "{nn}", "{nnn}"
 * pad it with zeros to that width. Without a placeholder and count > 1, the
 * number is appended as "-{n}".
 */
export function expandHostnames(pattern, count, start = 1) {
  const base = String(pattern || '').trim();
  const n = Math.max(1, Number(count) || 1);
  const first = Number.isFinite(Number(start)) ? Number(start) : 1;
  const hasPlaceholder = /\{n+\}/.test(base);
  const template = hasPlaceholder || n === 1 ? base : `${base}-{n}`;
  return Array.from({ length: n }, (_, i) =>
    template.replace(/\{(n+)\}/g, (_m, ns) => String(first + i).padStart(ns.length, '0')),
  );
}

export function parseIPv4(ip) {
  const parts = String(ip || '').trim().split('.');
  if (parts.length !== 4) return null;
  let value = 0;
  for (const p of parts) {
    if (!/^\d{1,3}$/.test(p)) return null;
    const n = Number(p);
    if (n > 255) return null;
    value = value * 256 + n;
  }
  return value;
}

export function formatIPv4(value) {
  return [24, 16, 8, 0].map((s) => Math.floor(value / 2 ** s) % 256).join('.');
}

/** "10.0.0.10/24" -> { ip: number, prefix: 24 } or null. */
export function parseCIDR(cidr) {
  const m = String(cidr || '').trim().match(/^([\d.]+)\/(\d{1,2})$/);
  if (!m) return null;
  const ip = parseIPv4(m[1]);
  const prefix = Number(m[2]);
  if (ip === null || prefix < 1 || prefix > 32) return null;
  return { ip, prefix };
}

/**
 * count consecutive addresses starting at the CIDR's address, keeping the
 * prefix. Fails when the range leaves the subnet or hits its broadcast.
 */
export function expandIPRange(startCIDR, count) {
  const parsed = parseCIDR(startCIDR);
  if (!parsed) throw new Error('IP inicial inválido: use o formato 10.0.0.10/24');
  const n = Math.max(1, Number(count) || 1);
  const size = 2 ** (32 - parsed.prefix);
  const network = parsed.ip - (parsed.ip % size);
  const last = parsed.ip + n - 1;
  if (parsed.prefix < 31 && (parsed.ip === network || last >= network + size - 1)) {
    throw new Error(`A faixa de ${n} IPs a partir de ${formatIPv4(parsed.ip)} sai da sub-rede /${parsed.prefix}`);
  }
  if (last >= network + size) {
    throw new Error(`A faixa de ${n} IPs sai da sub-rede /${parsed.prefix}`);
  }
  return Array.from({ length: n }, (_, i) => `${formatIPv4(parsed.ip + i)}/${parsed.prefix}`);
}

/**
 * Picks count free VMIDs starting at `first` (from /cluster/nextid), skipping
 * any VMID already used in the cluster.
 */
export function allocateVMIDs(first, used, count) {
  const taken = new Set((used || []).map(Number));
  const out = [];
  let id = Math.max(100, Number(first) || 100);
  while (out.length < count) {
    if (!taken.has(id)) out.push(id);
    id += 1;
    if (id > 999999999) throw new Error('Sem VMIDs livres');
  }
  return out;
}

export function normalizeTags(tags) {
  return String(tags || '')
    .split(/[;,\s]+/)
    .map((t) => t.trim().toLowerCase())
    .filter(Boolean)
    .join(';');
}

export function buildNet0({ bridge, vlan, ipMode, ip, gateway, firewall }) {
  const parts = ['name=eth0', `bridge=${bridge}`];
  if (vlan !== undefined && vlan !== null && String(vlan).trim() !== '') parts.push(`tag=${Number(vlan)}`);
  if (firewall) parts.push('firewall=1');
  if (ipMode === 'static') {
    parts.push(`ip=${ip}`);
    if (gateway) parts.push(`gw=${gateway}`);
  } else if (ipMode === 'none') {
    // leave the interface unconfigured
  } else {
    parts.push('ip=dhcp');
  }
  return parts.join(',');
}

export function buildFeatures({ nesting, keyctl, fuse }) {
  const f = [];
  if (nesting) f.push('nesting=1');
  if (keyctl) f.push('keyctl=1');
  if (fuse) f.push('fuse=1');
  return f.join(',');
}

/** Validates the form and returns one plan item per container. */
export function buildPlan(form, { firstVMID, usedVMIDs = [] } = {}) {
  const errors = [];
  const count = Math.max(1, Math.min(50, Number(form.count) || 1));
  if (!form.connectionId) errors.push('Escolha o cluster.');
  if (!form.nodeId) errors.push('Escolha o nó.');
  if (!form.ostemplate) errors.push('Escolha o template.');
  if (!form.rootStorage) errors.push('Escolha o storage do disco raiz.');
  if (!form.bridge) errors.push('Escolha a bridge ou VNet.');
  const diskGB = Number(form.diskGB);
  if (!(diskGB >= 1)) errors.push('Disco raiz deve ter pelo menos 1 GB.');
  if (!(Number(form.cores) >= 1)) errors.push('CPU deve ser pelo menos 1.');
  if (!(Number(form.memory) >= 16)) errors.push('Memória deve ser pelo menos 16 MB.');
  if (Number(form.swap) < 0) errors.push('Swap não pode ser negativo.');
  if (form.vlan !== '' && form.vlan !== undefined && !(Number(form.vlan) >= 1 && Number(form.vlan) <= 4094)) {
    errors.push('VLAN deve estar entre 1 e 4094.');
  }
  const keys = String(form.sshKeys || '').trim();
  if (!form.password && !keys) errors.push('Informe uma senha de root e/ou chaves SSH.');
  if (form.password && form.password.length < 5) errors.push('A senha deve ter pelo menos 5 caracteres.');

  const hostnames = expandHostnames(form.hostname, count, form.startIndex);
  hostnames.forEach((h) => {
    if (!isValidHostname(h)) errors.push(`Hostname inválido: "${h || '(vazio)'}"`);
  });
  if (new Set(hostnames).size !== hostnames.length) errors.push('O padrão gera hostnames repetidos: use {n}.');

  let ips = [];
  if (form.ipMode === 'static') {
    try {
      ips = expandIPRange(form.ip, count);
    } catch (err) {
      errors.push(err.message);
    }
    if (form.gateway && parseIPv4(form.gateway) === null) errors.push('Gateway inválido.');
  }

  let vmids = [];
  if (form.vmid) {
    const v = Number(form.vmid);
    if (!(v >= 100)) errors.push('VMID inicial deve ser 100 ou maior.');
    else {
      vmids = allocateVMIDs(v, usedVMIDs, count);
      if (count === 1 && usedVMIDs.map(Number).includes(v)) errors.push(`O VMID ${v} já está em uso.`);
    }
  } else if (firstVMID) {
    vmids = allocateVMIDs(firstVMID, usedVMIDs, count);
  } else {
    errors.push('Não foi possível obter o próximo VMID livre.');
  }

  if (errors.length) return { errors, items: [] };

  const features = buildFeatures(form);
  const tags = normalizeTags(form.tags);
  const items = hostnames.map((hostname, i) => {
    const params = {
      vmid: vmids[i],
      hostname,
      ostemplate: form.ostemplate,
      cores: Number(form.cores),
      memory: Number(form.memory),
      swap: Number(form.swap) || 0,
      rootfs: `${form.rootStorage}:${diskGB}`,
      net0: buildNet0({ ...form, ip: ips[i] }),
      unprivileged: Boolean(form.unprivileged),
      start: Boolean(form.start),
      onboot: Boolean(form.onboot),
    };
    if (form.nameserver) params.nameserver = form.nameserver.trim();
    if (form.searchdomain) params.searchdomain = form.searchdomain.trim();
    if (features) params.features = features;
    if (form.password) params.password = form.password;
    if (keys) params['ssh-public-keys'] = keys;
    if (form.pool) params.pool = form.pool;
    if (tags) params.tags = tags;
    if (form.description) params.description = form.description;
    return { vmid: vmids[i], hostname, ip: ips[i] || (form.ipMode === 'static' ? '' : form.ipMode), params };
  });
  return { errors: [], items };
}
