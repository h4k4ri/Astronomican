import React, { useEffect, useMemo, useState } from 'react';
import { Box, ChevronLeft, ChevronRight, Rocket, RefreshCw, KeyRound, AlertTriangle } from 'lucide-react';
import { Section, useToast } from '../../../shared/components/ui';
import { formatBytes } from '../../../shared/utils/format';
import { useAuth } from '../../auth/context/AuthContext';
import ClusterNodePicker, { useClusterNodes } from './ClusterNodePicker';
import { containersService } from '../services/containersService';
import { buildPlan, expandHostnames } from '../services/containerPlan';

const STEPS = [
  { id: 'target', label: 'Destino' },
  { id: 'resources', label: 'Recursos' },
  { id: 'network', label: 'Rede' },
  { id: 'access', label: 'Acesso e opções' },
  { id: 'review', label: 'Revisão' },
];

const INITIAL = {
  connectionId: '',
  nodeId: '',
  tplStorage: '',
  ostemplate: '',
  hostname: 'ct-{n}',
  count: 1,
  startIndex: 1,
  vmid: '',
  cores: 1,
  memory: 512,
  swap: 512,
  rootStorage: '',
  diskGB: 8,
  bridge: '',
  vlan: '',
  ipMode: 'dhcp',
  ip: '',
  gateway: '',
  nameserver: '',
  searchdomain: '',
  firewall: false,
  unprivileged: true,
  nesting: true,
  keyctl: false,
  fuse: false,
  password: '',
  password2: '',
  sshKeys: '',
  keyUserIds: [],
  pool: '',
  start: true,
  onboot: false,
  tags: '',
  description: '',
};

function Field({ label, help, wide, children }) {
  return (
    <label className={`ct-field ${wide ? 'ct-field--wide' : ''}`}>
      <span className="form-label">{label}</span>
      {children}
      {help && <span className="ct-help">{help}</span>}
    </label>
  );
}

function Check({ checked, onChange, label, help }) {
  return (
    <label className="ct-check">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span>
        {label}
        {help && <span className="ct-help">{help}</span>}
      </span>
    </label>
  );
}

function DeployWizard({ catalog, onJob, onJobUpdate, onDeployed }) {
  const toast = useToast();
  const { hasPermission } = useAuth();
  const [form, setForm] = useState(INITIAL);
  const [step, setStep] = useState(0);
  const set = (patch) => setForm((f) => ({ ...f, ...patch }));
  const { connections, nodes, error: pickError } = useClusterNodes(form.connectionId);
  const node = nodes.find((n) => n.id === form.nodeId);

  const [tplStorages, setTplStorages] = useState([]);
  const [templates, setTemplates] = useState([]);
  const [rootStorages, setRootStorages] = useState([]);
  const [bridges, setBridges] = useState([]);
  const [vnets, setVnets] = useState([]);
  const [pools, setPools] = useState([]);
  const [ciUsers, setCiUsers] = useState([]);
  const [vmidInfo, setVmidInfo] = useState({ first: 0, used: [], loading: false, error: '' });
  const [submitting, setSubmitting] = useState(false);

  // Cluster-level options.
  useEffect(() => {
    setVnets([]);
    setPools([]);
    if (!form.connectionId) return;
    containersService.vnets(form.connectionId).then(setVnets);
    containersService.pools(form.connectionId).then(setPools);
  }, [form.connectionId]);

  // Node-level options.
  useEffect(() => {
    setTplStorages([]);
    setRootStorages([]);
    setBridges([]);
    if (!form.nodeId) return;
    containersService.storages(form.nodeId, 'vztmpl').then((list) => {
      setTplStorages(list);
      set({ tplStorage: list[0]?.storage || '', ostemplate: '' });
    }).catch(() => {});
    containersService.storages(form.nodeId, 'rootdir').then((list) => {
      setRootStorages(list);
      set({ rootStorage: list.find((s) => s.storage === 'local-lvm')?.storage || list[0]?.storage || '' });
    }).catch(() => {});
    containersService.bridges(form.nodeId).then((list) => {
      const sorted = list.sort((a, b) => String(a.iface).localeCompare(String(b.iface)));
      setBridges(sorted);
      set({ bridge: sorted.find((b) => b.iface === 'vmbr0')?.iface || sorted[0]?.iface || '' });
    }).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [form.nodeId]);

  useEffect(() => {
    setTemplates([]);
    if (!form.nodeId || !form.tplStorage) return;
    containersService.templates(form.nodeId, form.tplStorage).then(setTemplates).catch(() => {});
  }, [form.nodeId, form.tplStorage]);

  useEffect(() => {
    if (hasPermission('cloudinit', 'read')) containersService.cloudinitUsers().then(setCiUsers);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const loadVMIDs = () => {
    if (!form.connectionId) return;
    setVmidInfo((v) => ({ ...v, loading: true, error: '' }));
    Promise.all([containersService.nextVMID(form.connectionId), containersService.usedVMIDs(form.connectionId)])
      .then(([first, used]) => setVmidInfo({ first, used, loading: false, error: '' }))
      .catch((err) => setVmidInfo({ first: 0, used: [], loading: false, error: err.message }));
  };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(loadVMIDs, [form.connectionId]);

  const usersWithKeys = ciUsers.filter((u) => Array.isArray(u.ssh_keys) && u.ssh_keys.length > 0);
  const allKeys = useMemo(() => {
    const picked = usersWithKeys.filter((u) => form.keyUserIds.includes(u.id)).flatMap((u) => u.ssh_keys);
    const typed = form.sshKeys.split('\n').map((k) => k.trim()).filter(Boolean);
    return [...new Set([...typed, ...picked])].join('\n');
  }, [form.sshKeys, form.keyUserIds, usersWithKeys]);

  const plan = useMemo(
    () => buildPlan({ ...form, sshKeys: allKeys }, { firstVMID: vmidInfo.first, usedVMIDs: vmidInfo.used }),
    [form, allKeys, vmidInfo],
  );
  const passwordMismatch = form.password && form.password !== form.password2;
  const errors = passwordMismatch ? [...plan.errors, 'As senhas não conferem.'] : plan.errors;
  const isVnet = vnets.some((v) => v.vnet === form.bridge);
  const preview = expandHostnames(form.hostname, Math.min(Number(form.count) || 1, 50), form.startIndex);

  const deploy = async () => {
    if (errors.length) return;
    setSubmitting(true);
    const batchId = `batch-${Date.now()}`;
    const batchLabel = plan.items.length > 1
      ? `${plan.items.length} containers (${plan.items[0].hostname} … ${plan.items[plan.items.length - 1].hostname})`
      : `Container ${plan.items[0].hostname}`;
    const base = { connectionId: form.connectionId, nodeId: form.nodeId, node: node?.node_name, batchId, batchLabel };
    const ids = plan.items.map((it) => onJob({ ...base, label: `CT ${it.vmid} · ${it.hostname}${it.ip && it.ip !== 'dhcp' ? ` · ${it.ip}` : ''}` }));
    onDeployed();
    let failures = 0;
    // One request at a time: each returns as soon as Proxmox accepts the
    // task, and the node serialises storage allocation anyway.
    for (let i = 0; i < plan.items.length; i += 1) {
      try {
        const res = await containersService.createContainer(form.nodeId, plan.items[i].params);
        onJobUpdate(ids[i], { upid: res?.upid, node: res?.node || base.node, state: res?.upid ? 'running' : 'ok' });
      } catch (err) {
        failures += 1;
        onJobUpdate(ids[i], { state: 'failed', error: err.message || 'Falha ao criar' });
      }
    }
    setSubmitting(false);
    if (failures) toast.error(`${failures} de ${plan.items.length} criações foram recusadas. Veja as tarefas.`);
    else toast.success(`${plan.items.length} criação(ões) enviada(s) ao Proxmox.`);
    loadVMIDs();
  };

  if (!catalog.loading && !catalog.can('lxc.create')) {
    return (
      <Section icon={Box} title="Novo container">
        <div className="ct-alert ct-alert--warn"><AlertTriangle size={14} /> Seu papel não permite criar containers (requer containers.write).</div>
      </Section>
    );
  }

  const current = STEPS[step].id;

  return (
    <Section icon={Box} title="Novo container" subtitle="Crie um ou vários containers LXC de uma vez.">
      <ol className="ct-steps">
        {STEPS.map((s, i) => (
          <li key={s.id}>
            <button type="button" className={`ct-step ${i === step ? 'ct-step--active' : ''} ${i < step ? 'ct-step--done' : ''}`} onClick={() => setStep(i)}>
              <span className="ct-step__num">{i + 1}</span> {s.label}
            </button>
          </li>
        ))}
      </ol>

      {pickError && <div className="ct-alert ct-alert--danger mb-3">{pickError}</div>}

      {current === 'target' && (
        <div className="ct-form-grid">
          <ClusterNodePicker connectionId={form.connectionId} nodeId={form.nodeId} connections={connections} nodes={nodes} onChange={set} />
          <Field label="Storage de templates">
            <select className="form-input" value={form.tplStorage} disabled={!tplStorages.length} onChange={(e) => set({ tplStorage: e.target.value, ostemplate: '' })}>
              {!tplStorages.length && <option value="">—</option>}
              {tplStorages.map((s) => <option key={s.storage} value={s.storage}>{s.storage}</option>)}
            </select>
          </Field>
          <Field label="Template" wide help={form.nodeId && !templates.length ? 'Nenhum template neste storage: baixe um na aba Templates.' : undefined}>
            <select className="form-input" value={form.ostemplate} disabled={!templates.length} onChange={(e) => set({ ostemplate: e.target.value })}>
              <option value="">Selecione…</option>
              {templates.map((t) => (
                <option key={t.volid} value={t.volid}>{String(t.volid).split('/').pop()} ({formatBytes(t.size)})</option>
              ))}
            </select>
          </Field>
        </div>
      )}

      {current === 'resources' && (
        <div className="ct-form-grid">
          <Field label="Quantidade" help="Até 50 por vez.">
            <input className="form-input" type="number" min={1} max={50} value={form.count} onChange={(e) => set({ count: e.target.value })} />
          </Field>
          <Field label="Hostname" help={Number(form.count) > 1 ? '{n} é o número; {nn} preenche com zeros (web-{nn} → web-01).' : 'Ex.: web-01 ou web-01.exemplo.lan'}>
            <input className="form-input" value={form.hostname} onChange={(e) => set({ hostname: e.target.value })} />
          </Field>
          {Number(form.count) > 1 && (
            <Field label="Começar em">
              <input className="form-input" type="number" min={0} value={form.startIndex} onChange={(e) => set({ startIndex: e.target.value })} />
            </Field>
          )}
          <Field
            label="VMID inicial"
            help={vmidInfo.error ? `Falha ao consultar: ${vmidInfo.error}` : vmidInfo.first ? `Vazio = próximo livre (${vmidInfo.first}); IDs em uso são pulados.` : 'Vazio = próximo livre do cluster.'}
          >
            <input className="form-input" type="number" min={100} value={form.vmid} placeholder={vmidInfo.first ? String(vmidInfo.first) : 'automático'} onChange={(e) => set({ vmid: e.target.value })} />
          </Field>
          <Field label="CPU (cores)">
            <input className="form-input" type="number" min={1} max={512} value={form.cores} onChange={(e) => set({ cores: e.target.value })} />
          </Field>
          <Field label="Memória (MB)">
            <input className="form-input" type="number" min={16} step={128} value={form.memory} onChange={(e) => set({ memory: e.target.value })} />
          </Field>
          <Field label="Swap (MB)">
            <input className="form-input" type="number" min={0} step={128} value={form.swap} onChange={(e) => set({ swap: e.target.value })} />
          </Field>
          <Field label="Storage do disco raiz">
            <select className="form-input" value={form.rootStorage} disabled={!rootStorages.length} onChange={(e) => set({ rootStorage: e.target.value })}>
              {!rootStorages.length && <option value="">{form.nodeId ? 'Nenhum storage aceita containers' : 'Escolha o nó'}</option>}
              {rootStorages.map((s) => (
                <option key={s.storage} value={s.storage}>{s.storage} ({s.type}{s.avail ? `, ${formatBytes(s.avail)} livres` : ''})</option>
              ))}
            </select>
          </Field>
          <Field label="Disco raiz (GB)">
            <input className="form-input" type="number" min={1} value={form.diskGB} onChange={(e) => set({ diskGB: e.target.value })} />
          </Field>
          {Number(form.count) > 1 && (
            <div className="ct-field ct-field--wide">
              <span className="form-label">Hostnames gerados</span>
              <div className="ct-chips">{preview.slice(0, 12).map((h) => <span key={h} className="badge badge-secondary">{h}</span>)}{preview.length > 12 && <span className="text-muted text-xs">+{preview.length - 12}</span>}</div>
            </div>
          )}
        </div>
      )}

      {current === 'network' && (
        <div className="ct-form-grid">
          <Field label="Bridge / VNet">
            <select className="form-input" value={form.bridge} onChange={(e) => set({ bridge: e.target.value, vlan: vnets.some((v) => v.vnet === e.target.value) ? '' : form.vlan })}>
              {!bridges.length && !vnets.length && <option value="">{form.nodeId ? 'Nenhuma bridge encontrada' : 'Escolha o nó'}</option>}
              {bridges.length > 0 && (
                <optgroup label="Bridges do nó">
                  {bridges.map((b) => <option key={b.iface} value={b.iface}>{b.iface}{b.comments ? ` — ${b.comments.trim()}` : ''}</option>)}
                </optgroup>
              )}
              {vnets.length > 0 && (
                <optgroup label="VNets (SDN)">
                  {vnets.map((v) => <option key={v.vnet} value={v.vnet}>{v.vnet}{v.alias ? ` — ${v.alias}` : ''} (zona {v.zone})</option>)}
                </optgroup>
              )}
            </select>
          </Field>
          {!isVnet && (
            <Field label="VLAN (tag)" help="Opcional, 1–4094.">
              <input className="form-input" type="number" min={1} max={4094} value={form.vlan} onChange={(e) => set({ vlan: e.target.value })} />
            </Field>
          )}
          <Field label="Endereço IPv4">
            <select className="form-input" value={form.ipMode} onChange={(e) => set({ ipMode: e.target.value })}>
              <option value="dhcp">DHCP</option>
              <option value="static">Estático</option>
              <option value="none">Não configurar</option>
            </select>
          </Field>
          {form.ipMode === 'static' && (
            <>
              <Field label={Number(form.count) > 1 ? 'IP inicial (CIDR)' : 'IP (CIDR)'} help={Number(form.count) > 1 ? 'Os demais recebem os IPs seguintes.' : undefined}>
                <input className="form-input" value={form.ip} placeholder="10.0.0.10/24" onChange={(e) => set({ ip: e.target.value })} />
              </Field>
              <Field label="Gateway">
                <input className="form-input" value={form.gateway} placeholder="10.0.0.1" onChange={(e) => set({ gateway: e.target.value })} />
              </Field>
            </>
          )}
          <Field label="DNS" help="Vazio = usa o do nó.">
            <input className="form-input" value={form.nameserver} placeholder="1.1.1.1 8.8.8.8" onChange={(e) => set({ nameserver: e.target.value })} />
          </Field>
          <Field label="Domínio de busca">
            <input className="form-input" value={form.searchdomain} onChange={(e) => set({ searchdomain: e.target.value })} />
          </Field>
          <div className="ct-field ct-field--wide">
            <Check checked={form.firewall} onChange={(v) => set({ firewall: v })} label="Ativar firewall do Proxmox na interface" />
          </div>
        </div>
      )}

      {current === 'access' && (
        <div className="ct-form-grid">
          <Field label="Senha de root">
            <input className="form-input" type="password" autoComplete="new-password" value={form.password} onChange={(e) => set({ password: e.target.value })} />
          </Field>
          <Field label="Confirmar senha">
            <input className="form-input" type="password" autoComplete="new-password" value={form.password2} onChange={(e) => set({ password2: e.target.value })} />
          </Field>
          <Field label="Chaves SSH públicas (uma por linha)" wide>
            <textarea className="form-input ct-textarea" rows={3} value={form.sshKeys} placeholder="ssh-ed25519 AAAA… usuario@host" onChange={(e) => set({ sshKeys: e.target.value })} />
          </Field>
          {usersWithKeys.length > 0 && (
            <div className="ct-field ct-field--wide">
              <span className="form-label"><KeyRound size={13} /> Reutilizar chaves dos usuários do cloud-init</span>
              <div className="ct-chips">
                {usersWithKeys.map((u) => (
                  <label key={u.id} className="ct-check ct-check--chip">
                    <input
                      type="checkbox"
                      checked={form.keyUserIds.includes(u.id)}
                      onChange={(e) => set({ keyUserIds: e.target.checked ? [...form.keyUserIds, u.id] : form.keyUserIds.filter((x) => x !== u.id) })}
                    />
                    <span>{u.name || u.username} <span className="text-muted text-xs">({u.ssh_keys.length} chave{u.ssh_keys.length > 1 ? 's' : ''})</span></span>
                  </label>
                ))}
              </div>
            </div>
          )}
          <div className="ct-field ct-field--wide ct-checks">
            <Check checked={form.unprivileged} onChange={(v) => set({ unprivileged: v })} label="Sem privilégios (unprivileged)" help="Recomendado: root do container não é root no host." />
            <Check checked={form.nesting} onChange={(v) => set({ nesting: v })} label="Nesting" help="Necessário para systemd recente e Docker." />
            <Check checked={form.keyctl} onChange={(v) => set({ keyctl: v })} label="keyctl" help="Docker em container sem privilégios." />
            <Check checked={form.fuse} onChange={(v) => set({ fuse: v })} label="FUSE" />
          </div>
          {!form.unprivileged && (
            <div className="ct-alert ct-alert--warn ct-field--wide"><AlertTriangle size={14} /> Container privilegiado: o root dele equivale ao root do host.</div>
          )}
          <Field label="Pool de recursos">
            <select className="form-input" value={form.pool} onChange={(e) => set({ pool: e.target.value })}>
              <option value="">Nenhum</option>
              {pools.map((p) => <option key={p.poolid} value={p.poolid}>{p.poolid}</option>)}
            </select>
          </Field>
          <Field label="Tags" help="Separadas por vírgula.">
            <input className="form-input" value={form.tags} placeholder="web, prod" onChange={(e) => set({ tags: e.target.value })} />
          </Field>
          <Field label="Descrição" wide>
            <input className="form-input" value={form.description} onChange={(e) => set({ description: e.target.value })} />
          </Field>
          <div className="ct-field ct-field--wide ct-checks">
            <Check checked={form.start} onChange={(v) => set({ start: v })} label="Ligar após criar" />
            <Check checked={form.onboot} onChange={(v) => set({ onboot: v })} label="Ligar com o nó (onboot)" />
          </div>
        </div>
      )}

      {current === 'review' && (
        <div>
          {errors.length > 0 ? (
            <div className="ct-alert ct-alert--danger">
              <AlertTriangle size={14} />
              <ul className="ct-errors">{errors.map((e) => <li key={e}>{e}</li>)}</ul>
            </div>
          ) : (
            <>
              <p className="text-sm">
                Serão criados <strong>{plan.items.length}</strong> container(es) em <strong>{node?.node_name}</strong> a partir de{' '}
                <code>{String(form.ostemplate).split('/').pop()}</code>: {form.cores} core(s), {form.memory} MB de RAM, {form.swap} MB de swap,
                disco de {form.diskGB} GB em <code>{form.rootStorage}</code>, rede em <code>{form.bridge}</code>
                {form.vlan ? ` (VLAN ${form.vlan})` : ''}{form.unprivileged ? ', sem privilégios' : ', privilegiado'}.
              </p>
              <div className="table-responsive">
                <table className="table">
                  <thead><tr><th>VMID</th><th>Hostname</th><th>IP</th></tr></thead>
                  <tbody>
                    {plan.items.map((it) => (
                      <tr key={it.vmid}><td><span className="badge badge-info">{it.vmid}</span></td><td><code>{it.hostname}</code></td><td>{it.ip || '—'}</td></tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
          <div className="ct-form-actions mt-3">
            <button type="button" className="btn btn-secondary btn-sm" onClick={loadVMIDs} disabled={vmidInfo.loading || !form.connectionId}>
              <RefreshCw size={14} /> Recalcular VMIDs
            </button>
          </div>
        </div>
      )}

      <div className="ct-wizard-footer">
        <button type="button" className="btn btn-secondary" disabled={step === 0} onClick={() => setStep((s) => s - 1)}>
          <ChevronLeft size={14} /> Voltar
        </button>
        {step < STEPS.length - 1 ? (
          <button type="button" className="btn btn-primary" onClick={() => setStep((s) => s + 1)}>
            Avançar <ChevronRight size={14} />
          </button>
        ) : (
          <button type="button" className="btn btn-primary" disabled={submitting || errors.length > 0} onClick={deploy}>
            <Rocket size={14} /> {submitting ? 'Enviando…' : plan.items.length > 1 ? `Criar ${plan.items.length} containers` : 'Criar container'}
          </button>
        )}
      </div>
    </Section>
  );
}

export default DeployWizard;
