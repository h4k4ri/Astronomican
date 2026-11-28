import React, { useEffect, useRef, useState } from 'react';
import { AlertTriangle, Plus, Trash2 } from 'lucide-react';
import TaskProgress, { serviceFor } from './TaskProgress';
import Modal from '../ui/Modal';
import './actions.css';

const PATH_LABELS = {
  vmid: 'VMID', snapname: 'Snapshot', storage: 'Storage', volume: 'Volume', iface: 'Interface', pos: 'Posição',
  group: 'Grupo', name: 'Nome', cidr: 'CIDR', sid: 'Recurso HA', zone: 'Zona', vnet: 'VNet', subnet: 'Sub-rede',
  id: 'ID', osdid: 'OSD', monid: 'ID', flag: 'Flag', service: 'Serviço', node: 'Nó',
  realm: 'Realm', groupid: 'Grupo', roleid: 'Papel', userid: 'Usuário (nome@realm)', tokenid: 'Nome do token', tfaid: 'ID do TFA',
  poolid: 'Pool', cputype: 'Modelo de CPU', controller: 'Controlador', dns: 'DNS', ipam: 'IPAM', fabric: 'Fabric',
  fabricnode: 'Nó do fabric', seq: 'Sequência', routemap: 'Route-map', order: 'Ordem', code: 'Código do alerta', upid: 'Tarefa (UPID)',
};

// Friendly labels for common Proxmox parameters; the technical name is shown
// next to it so it can be looked up in the api-viewer.
const PARAM_LABELS = {
  newid: 'Novo VMID', vmid: 'VMID', name: 'Nome', hostname: 'Hostname', description: 'Descrição', target: 'Nó de destino',
  'target-node': 'Nó de destino', full: 'Clone completo', storage: 'Storage', targetstorage: 'Storage de destino',
  'target-storage': 'Storage de destino', format: 'Formato', pool: 'Pool', snapname: 'Snapshot', online: 'Migração online',
  'with-local-disks': 'Incluir discos locais', restart: 'Reiniciar no destino', timeout: 'Timeout (s)', forceStop: 'Forçar desligamento',
  'force-stop': 'Forçar desligamento', disk: 'Disco', size: 'Tamanho (ex.: +10G)', delete: 'Apagar origem', purge: 'Remover de jobs (purge)',
  'destroy-unreferenced-disks': 'Apagar discos não referenciados', force: 'Forçar', start: 'Ligar depois', key: 'Tecla', idlist: 'Discos (ex.: unused0)',
  command: 'Comando (um argumento por linha)', 'input-data': 'Entrada (stdin)', pid: 'PID', username: 'Usuário', password: 'Senha',
  crypted: 'Senha já criptografada', archive: 'Arquivo de backup', ostemplate: 'Template / arquivo', unique: 'Gerar MAC/IDs novos',
  mode: 'Modo', compress: 'Compressão', remove: 'Remover backups antigos', all: 'Todos os convidados', 'notes-template': 'Notas',
  protected: 'Protegido', exclude: 'Excluir VMIDs', url: 'URL', filename: 'Nome do arquivo', content: 'Tipo de conteúdo',
  checksum: 'Checksum', 'checksum-algorithm': 'Algoritmo do checksum', 'verify-certificates': 'Verificar certificado TLS',
  compression: 'Compressão do arquivo', notes: 'Notas', delay: 'Atraso (s)', cidr: 'CIDR', comment: 'Comentário', rename: 'Renomear para',
  nomatch: 'Negar (nomatch)', group: 'Grupo', nodes: 'Nós', sid: 'Recurso (vm:ID ou ct:ID)', node: 'Nó', rule: 'Regra', type: 'Tipo',
  zone: 'Zona', vnet: 'VNet', subnet: 'Sub-rede', dev: 'Dispositivo', cleanup: 'Limpar disco', deep: 'Scrub profundo',
  service: 'Serviço', value: 'Ativar', id: 'ID', contact: 'E-mail de contato', directory: 'Diretório ACME', tos_url: 'URL dos termos',
  'eab-kid': 'EAB Key ID', 'eab-hmac-key': 'EAB HMAC', vms: 'VMIDs (separados por vírgula)', maxworkers: 'Paralelismo',
  search: 'Domínio de busca', dns1: 'DNS 1', dns2: 'DNS 2', dns3: 'DNS 3', timezone: 'Fuso horário', iface: 'Interface',
  keep: 'Manter dados replicados',
};

function toInputValue(v) {
  if (v === undefined || v === null) return '';
  if (Array.isArray(v)) return v.join('\n');
  return String(v);
}

function boolSelectValue(v) {
  if (v === undefined || v === null || v === '') return '';
  return v === true || v === 1 || v === '1' || v === 'true' ? '1' : '0';
}

/**
 * Generic form + runner for one backend action.
 *
 * props:
 *  action        catalog entry ({ key, label, params, path_params, destructive, open_params })
 *  target        { type: 'node'|'connection', id, connectionId? }
 *  path          path params already known (hidden from the form)
 *  initialParams prefilled values
 *  confirmText   for destructive actions, a word the user must type (e.g. the VM name)
 *  title, description
 *  autoRun       run immediately (non-destructive actions with nothing to ask)
 *  onClose()     dialog dismissed
 *  onDone(res)   action finished (task stopped, or synchronous success)
 */
function ActionDialog({ action, target, path = {}, initialParams = {}, confirmText, title, description, autoRun = false, onClose, onDone }) {
  const declared = action.params || [];
  const declaredNames = new Set(declared.map((p) => p.name));
  const missingPath = (action.path_params || []).filter((p) => !(p in path) && !(p === 'node' && target.type === 'node'));

  const [values, setValues] = useState(() => {
    const v = {};
    declared.forEach((p) => {
      v[p.name] = p.type === 'bool' ? boolSelectValue(initialParams[p.name]) : toInputValue(initialParams[p.name]);
    });
    return v;
  });
  const [pathValues, setPathValues] = useState(() => Object.fromEntries(missingPath.map((p) => [p, ''])));
  const [openRows, setOpenRows] = useState(() =>
    Object.entries(initialParams)
      .filter(([k]) => !declaredNames.has(k))
      .map(([key, value]) => ({ key, value: toInputValue(value) })),
  );
  const [confirmed, setConfirmed] = useState(false);
  const [typed, setTyped] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState(null);

  const inFlightRef = useRef(false);
  const confirmOk = !action.destructive || (confirmText ? typed === String(confirmText) : confirmed);

  const buildParams = () => {
    const out = {};
    declared.forEach((p) => {
      const raw = values[p.name];
      if (raw === '' || raw === undefined) return;
      if (p.type === 'int' || p.type === 'number') out[p.name] = Number(raw);
      else if (p.type === 'bool') out[p.name] = raw === '1';
      else if (p.type === 'list') out[p.name] = String(raw).split('\n').map((s) => s.trim()).filter(Boolean);
      else out[p.name] = raw;
    });
    openRows.forEach(({ key, value }) => {
      const k = key.trim();
      if (!k || value === '') return;
      if (/^-?\d+$/.test(value)) out[k] = Number(value);
      else if (value === 'true' || value === 'false') out[k] = value === 'true';
      else out[k] = value;
    });
    return out;
  };

  const submit = async (event) => {
    event?.preventDefault();
    if (!confirmOk || inFlightRef.current) return;
    inFlightRef.current = true;
    setSubmitting(true);
    setError('');
    try {
      const fullPath = { ...path };
      Object.entries(pathValues).forEach(([k, v]) => {
        fullPath[k] = /^\d+$/.test(v) ? Number(v) : v;
      });
      const res = await serviceFor(target).run(target, action.key, {
        path: fullPath,
        params: buildParams(),
        confirm: Boolean(action.destructive),
      });
      setResult(res);
      if (!res?.upid) onDone?.(res);
    } catch (err) {
      setError(err.message || 'Falha ao executar a ação');
    } finally {
      inFlightRef.current = false;
      setSubmitting(false);
    }
  };

  const canAutoRun = autoRun && !action.destructive && missingPath.length === 0 && !declared.some((p) => p.required);
  // A ref, not state: StrictMode mounts effects twice in development, and an
  // action must never be sent to Proxmox twice.
  const autoRanRef = useRef(false);
  useEffect(() => {
    if (canAutoRun && !autoRanRef.current) {
      autoRanRef.current = true;
      submit();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <Modal
      kicker={action.group}
      title={title || action.label}
      description={description}
      onClose={onClose}
      className={`px-dialog ${action.destructive ? 'ui-modal--danger' : ''}`}
    >
        {canAutoRun && submitting && !result ? (
          <div className="px-dialog__content">
            <p className="text-muted">Enviando para o Proxmox…</p>
          </div>
        ) : result?.upid ? (
          <div className="px-dialog__content">
            <TaskProgress target={target} node={result.node} upid={result.upid} onFinished={() => onDone?.(result)} />
            <div className="px-dialog__footer">
              <button type="button" className="btn btn-secondary" onClick={onClose}>Fechar</button>
            </div>
          </div>
        ) : result ? (
          <div className="px-dialog__content">
            <div className="success-message">Ação concluída.</div>
            {result.data !== undefined && result.data !== null && (
              <pre className="px-task__log">{JSON.stringify(result.data, null, 2)}</pre>
            )}
            <div className="px-dialog__footer">
              <button type="button" className="btn btn-secondary" onClick={onClose}>Fechar</button>
            </div>
          </div>
        ) : (
          <form className="px-dialog__content" onSubmit={submit}>
            {missingPath.map((p) => (
              <div className="form-group" key={`path-${p}`}>
                <label className="form-label">{PATH_LABELS[p] || p} *</label>
                <input
                  className="form-input"
                  value={pathValues[p]}
                  required
                  onChange={(e) => setPathValues((v) => ({ ...v, [p]: e.target.value }))}
                />
              </div>
            ))}

            {declared.map((p) => (
              <div className="form-group" key={p.name}>
                <label className="form-label">
                  {PARAM_LABELS[p.name] || p.name}
                  {p.required && ' *'}
                  {PARAM_LABELS[p.name] && <span className="px-param-tech">{p.name}</span>}
                </label>
                {p.type === 'bool' ? (
                  <select className="form-input" value={values[p.name]} onChange={(e) => setValues((v) => ({ ...v, [p.name]: e.target.value }))}>
                    <option value="">(padrão)</option>
                    <option value="1">Sim</option>
                    <option value="0">Não</option>
                  </select>
                ) : p.type === 'enum' ? (
                  <select className="form-input" value={values[p.name]} required={p.required} onChange={(e) => setValues((v) => ({ ...v, [p.name]: e.target.value }))}>
                    <option value="">{p.required ? 'Selecione…' : '(padrão)'}</option>
                    {p.enum.map((o) => (
                      <option key={o} value={o}>{o}</option>
                    ))}
                  </select>
                ) : p.type === 'list' ? (
                  <textarea
                    className="form-input"
                    rows={3}
                    placeholder="um item por linha"
                    value={values[p.name]}
                    required={p.required}
                    onChange={(e) => setValues((v) => ({ ...v, [p.name]: e.target.value }))}
                  />
                ) : (
                  <input
                    className="form-input"
                    type={p.secret ? 'password' : p.type === 'int' || p.type === 'number' ? 'number' : 'text'}
                    autoComplete={p.secret ? 'new-password' : 'off'}
                    value={values[p.name]}
                    required={p.required}
                    onChange={(e) => setValues((v) => ({ ...v, [p.name]: e.target.value }))}
                  />
                )}
                {p.help && <small className="px-param-help">{p.help}</small>}
              </div>
            ))}

            {action.open_params && (
              <div className="px-open-params">
                <div className="px-open-params__head">
                  <span className="form-label">Parâmetros adicionais (API do Proxmox)</span>
                  <button type="button" className="btn btn-secondary btn-sm" onClick={() => setOpenRows((r) => [...r, { key: '', value: '' }])}>
                    <Plus size={14} /> Adicionar
                  </button>
                </div>
                {openRows.length === 0 && (
                  <p className="text-muted text-sm">
                    Nenhum. Consulte os campos aceitos em <code>{action.path}</code> no api-viewer do Proxmox.
                  </p>
                )}
                {openRows.map((row, i) => (
                  <div className="px-open-params__row" key={i}>
                    <input
                      className="form-input"
                      placeholder="chave (ex.: cores)"
                      value={row.key}
                      onChange={(e) => setOpenRows((rows) => rows.map((r, j) => (j === i ? { ...r, key: e.target.value } : r)))}
                    />
                    <input
                      className="form-input"
                      placeholder="valor"
                      value={row.value}
                      onChange={(e) => setOpenRows((rows) => rows.map((r, j) => (j === i ? { ...r, value: e.target.value } : r)))}
                    />
                    <button type="button" className="px-icon-btn" aria-label="Remover" onClick={() => setOpenRows((rows) => rows.filter((_, j) => j !== i))}>
                      <Trash2 size={14} />
                    </button>
                  </div>
                ))}
              </div>
            )}

            {action.destructive && (
              <div className="px-danger">
                <AlertTriangle size={18} />
                <div>
                  <strong>Ação destrutiva.</strong> Pode interromper serviços ou apagar dados.
                  {confirmText ? (
                    <div className="mt-2">
                      Digite <code>{confirmText}</code> para confirmar:
                      <input className="form-input mt-1" value={typed} onChange={(e) => setTyped(e.target.value)} />
                    </div>
                  ) : (
                    <label className="px-danger__check">
                      <input type="checkbox" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} />
                      Entendo as consequências
                    </label>
                  )}
                </div>
              </div>
            )}

            {error && <div className="error-message">{error}</div>}

            <div className="px-dialog__footer">
              <button type="button" className="btn btn-secondary" onClick={onClose} disabled={submitting}>Cancelar</button>
              <button type="submit" className={`btn ${action.destructive ? 'btn-danger' : 'btn-primary'}`} disabled={submitting || !confirmOk}>
                {submitting ? 'Executando…' : action.label}
              </button>
            </div>
          </form>
        )}
    </Modal>
  );
}

export default ActionDialog;
