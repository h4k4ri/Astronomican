import React, { useState, useEffect } from 'react';
import { Monitor, Network, HardDrive, Cpu, AlertCircle, MonitorPlay, RefreshCw, ExternalLink, Zap, Camera, Shield, Activity } from 'lucide-react';
import { nodesService } from '../../nodes/services/nodesService';
import { resolveWebSocketUrl } from '../../../shared/services/api';
import { useActionCatalog } from '../../../shared/hooks/useActionCatalog';
import { GuestActionBar, GuestSnapshots, GuestFirewall, GuestSnapshotWithRam } from './guest/GuestOperations';
import { GuestSummary, useGuestLive } from './guest/GuestSummary';
import GuestMetrics from './guest/GuestMetrics';
import TabStrip from './guest/TabStrip';
import './VMDetailsModal.css';
import { KeyValue, Modal } from '../../../shared/components/ui';

const DISK_KEY = /^(scsi|virtio|sata|ide|efidisk|tpmstate|unused)\d+$/;
const NET_KEY = /^net\d+$/;

const sortKeys = (a, b) => a.localeCompare(b, undefined, { numeric: true });

// Builds the shape the Rede/Disco tabs use from the raw PVE config.
function fromRawConfig(raw) {
  if (!raw) return null;
  const keys = Object.keys(raw).sort(sortKeys);
  return {
    ...raw,
    nets: keys.filter((k) => NET_KEY.test(k)).map((k) => ({ name: k, config: raw[k] })),
    disks: keys.filter((k) => DISK_KEY.test(k)).map((k) => ({ name: k, config: raw[k] })),
  };
}

function VMDetailsModal({ nodeId, connectionId, vmid, name, status, onClose, onChanged }) {
  const catalog = useActionCatalog();
  const target = { type: 'node', id: nodeId, connectionId };
  const live = useGuestLive({ kind: 'qemu', nodeId, connectionId, vmid });
  const [typedConfig, setTypedConfig] = useState(null);
  const [typedTried, setTypedTried] = useState(false);
  const [activeTab, setActiveTab] = useState('geral');
  const [consoleSession, setConsoleSession] = useState(null);
  const [consoleLoading, setConsoleLoading] = useState(false);
  const [consoleError, setConsoleError] = useState('');

  // The raw /config read is the source; the typed endpoint is a fallback
  // when the raw read fails (e.g. a proxy-specific error).
  useEffect(() => {
    if (!live.configError || typedTried) return;
    setTypedTried(true);
    nodesService.getNodeQemuConfig(nodeId, vmid).then(setTypedConfig).catch(() => {});
  }, [live.configError, typedTried, nodeId, vmid]);

  const config = fromRawConfig(live.config) || typedConfig;
  const loading = !live.config && !live.configError && !live.status;
  const error = !config && live.configError ? 'Falha ao carregar configuração da VM' : '';
  const currentStatus = live.status?.status || status;
  const loadConfig = live.reload;

  useEffect(() => {
    if (activeTab === 'console' && !consoleSession && !consoleLoading && !consoleError) {
      loadConsoleSession();
    }
  }, [activeTab, consoleSession, consoleLoading, consoleError]);

  const loadConsoleSession = async () => {
    try {
      setConsoleLoading(true);
      setConsoleError('');
      setConsoleSession(null);
      const data = await nodesService.createNodeQemuVncSession(nodeId, vmid);
      setConsoleSession(data);
    } catch (err) {
      setConsoleError(err.message || 'Falha ao abrir o console VNC');
    } finally {
      setConsoleLoading(false);
    }
  };

  const buildViewerUrl = (session) => {
    if (!session?.websocket_path) return '';

    const viewerHashParams = new URLSearchParams();
    if (session.ticket) viewerHashParams.set('ticket', session.ticket);
    if (session.username) viewerHashParams.set('username', session.username);
    if (session.password) viewerHashParams.set('password', session.password);

    return `/vnc-viewer.html?ws=${encodeURIComponent(resolveWebSocketUrl(session.websocket_path))}${
      viewerHashParams.size ? `#${viewerHashParams.toString()}` : ''
    }`;
  };

  const viewerUrl = buildViewerUrl(consoleSession);

  const openConsoleInNewTab = async () => {
    const viewerTab = window.open('about:blank', '_blank');
    if (viewerTab) {
      viewerTab.opener = null;
    }

    try {
      const session = await nodesService.createNodeQemuVncSession(nodeId, vmid);
      const nextViewerUrl = buildViewerUrl(session);
      if (!nextViewerUrl) {
        throw new Error('Sessão VNC indisponível');
      }

      if (viewerTab) {
        viewerTab.location.href = nextViewerUrl;
      } else {
        window.open(nextViewerUrl, '_blank');
      }
    } catch (err) {
      if (viewerTab) {
        viewerTab.close();
      }
      setConsoleError(err.message || 'Falha ao abrir o console VNC em nova aba');
    }
  };

  const formatMemory = (value) => {
    if (value === null || value === undefined || value === '') return '-';

    const memoryMb = Number(value);
    if (Number.isNaN(memoryMb)) return String(value);

    if (memoryMb >= 1024) {
      return `${(memoryMb / 1024).toFixed(memoryMb % 1024 === 0 ? 0 : 1)} GB`;
    }

    return `${memoryMb} MB`;
  };

  const formatConfigValue = (value) => {
    if (value === null || value === undefined || value === '') return '-';
    if (typeof value === 'string') return value;
    if (typeof value === 'number' || typeof value === 'boolean') return String(value);

    try {
      return JSON.stringify(value, null, 2);
    } catch {
      return String(value);
    }
  };

  return (
    <Modal size="xl" icon={Monitor} kicker={`Máquina virtual · ${vmid}`} title={name || `VM ${vmid}`} onClose={onClose} className="vm-details-modal">
          {loading ? (
            <div className="loading"><div className="spinner"></div></div>
          ) : (
            // Tabs stay available even when the config cannot be read: the
            // operations (stop, delete, …) matter most exactly then.
            <>
              <TabStrip
                value={activeTab}
                onChange={setActiveTab}
                items={[
                  { id: 'geral', label: 'Geral', icon: Cpu },
                  { id: 'metricas', label: 'Métricas', icon: Activity },
                  { id: 'rede', label: 'Rede', icon: Network },
                  { id: 'disco', label: 'Disco', icon: HardDrive },
                  { id: 'console', label: 'Console', icon: MonitorPlay },
                  { id: 'operacoes', label: 'Operações', icon: Zap },
                  { id: 'snapshots', label: 'Snapshots', icon: Camera },
                  { id: 'firewall', label: 'Firewall', icon: Shield },
                ]}
              />

              {activeTab === 'metricas' && (
                <div className="config-section">
                  <GuestMetrics kind="qemu" nodeId={nodeId} vmid={vmid} />
                </div>
              )}

              {activeTab === 'operacoes' && (
                <div className="config-section">
                  <GuestActionBar
                    kind="qemu"
                    catalog={catalog}
                    target={target}
                    vmid={vmid}
                    name={name}
                    status={currentStatus}
                    onChanged={() => { loadConfig(); onChanged?.(); }}
                    onDeleted={onClose}
                  />
                </div>
              )}

              {activeTab === 'snapshots' && (
                <div className="config-section">
                  <div className="px-action-bar">
                    <GuestSnapshotWithRam catalog={catalog} target={target} vmid={vmid} onDone={() => setActiveTab('snapshots')} />
                  </div>
                  <GuestSnapshots kind="qemu" catalog={catalog} target={target} vmid={vmid} />
                </div>
              )}

              {activeTab === 'firewall' && (
                <div className="config-section">
                  <GuestFirewall kind="qemu" catalog={catalog} target={target} vmid={vmid} />
                </div>
              )}

              {error && ['geral', 'rede', 'disco'].includes(activeTab) && (
                <div className="empty-state">
                  <AlertCircle size={48} className="empty-state-icon" />
                  <p className="empty-state-text">{error}</p>
                </div>
              )}

              {activeTab === 'geral' && (
                <div className="config-section">
                  <GuestSummary kind="qemu" live={live} vmid={vmid} />
                  {config && (
                    <div className="guest-panel">
                      <h4 className="guest-panel__title"><Cpu size={14} /> Hardware</h4>
                      <KeyValue
                        items={[
                          ['Máquina', config.machine || 'padrão (i440fx)'],
                          ['BIOS', config.bios || 'seabios'],
                          ['Tipo de SO', config.ostype],
                          ['Tipo de CPU', config.cpu || 'padrão (kvm64/x86-64-v2-AES)'],
                          ['Sockets × cores', `${config.sockets || 1} × ${config.cores || 1}`],
                          ['vCPUs', config.vcpus],
                          ['Memória', formatMemory(config.memory)],
                          ['Balloon (mínimo)', config.balloon !== undefined ? formatMemory(config.balloon) : null],
                          ['NUMA', config.numa !== undefined ? (Number(config.numa) === 1 ? 'sim' : 'não') : null],
                          ['Guest agent', config.agent],
                          ['Display', config.vga],
                        ]}
                      />
                    </div>
                  )}
                </div>
              )}

              {activeTab === 'rede' && config && (
                <div className="config-section">
                  {config.nets && config.nets.length > 0 ? (
                    <div className="table-responsive">
                      <table className="table">
                        <thead>
                          <tr>
                            <th>Interface</th>
                            <th>Config</th>
                          </tr>
                        </thead>
                        <tbody>
                          {config.nets.map((net, idx) => (
                            <tr key={idx}>
                              <td><code>{net.name}</code></td>
                              <td><code className="text-sm config-value">{formatConfigValue(net.config)}</code></td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  ) : (
                    <div className="empty-state">
                      <Network size={48} className="empty-state-icon" />
                      <p className="empty-state-text">Nenhuma interface de rede configurada</p>
                    </div>
                  )}
                </div>
              )}

              {activeTab === 'disco' && config && (
                <div className="config-section">
                  {config.disks && config.disks.length > 0 ? (
                    <div className="table-responsive">
                      <table className="table">
                        <thead>
                          <tr>
                            <th>Dispositivo</th>
                            <th>Config</th>
                          </tr>
                        </thead>
                        <tbody>
                          {config.disks.map((disk, idx) => (
                            <tr key={idx}>
                              <td><code>{disk.name}</code></td>
                              <td><code className="text-sm config-value">{formatConfigValue(disk.config)}</code></td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  ) : (
                    <div className="empty-state">
                      <HardDrive size={48} className="empty-state-icon" />
                      <p className="empty-state-text">Nenhum disco configurado</p>
                    </div>
                  )}
                </div>
              )}

              {activeTab === 'console' && (
                <div className="config-section vnc-console-section">
                  <div className="vnc-console-header">
                    <div>
                      <h4 className="vnc-console-title">Console VNC</h4>
                      <p className="vnc-console-description">
                        Sessão temporária e acessível direto no navegador.
                      </p>
                    </div>
                    <div className="vnc-console-actions">
                      <button className="btn btn-secondary btn-sm" onClick={loadConsoleSession} disabled={consoleLoading}>
                        <RefreshCw size={14} className={consoleLoading ? 'spinning' : ''} />
                        Atualizar sessão
                      </button>
                      <button className="btn btn-secondary btn-sm" onClick={openConsoleInNewTab} disabled={!viewerUrl}>
                        <ExternalLink size={14} />
                        Abrir em nova aba
                      </button>
                    </div>
                  </div>

                  {consoleLoading ? (
                    <div className="loading"><div className="spinner"></div></div>
                  ) : consoleError ? (
                    <div className="empty-state">
                      <AlertCircle size={48} className="empty-state-icon" />
                      <p className="empty-state-text">{consoleError}</p>
                    </div>
                  ) : viewerUrl ? (
                    <div className="vnc-console-frame-wrapper">
                      <iframe
                        title={`VNC console for VM ${vmid}`}
                        src={viewerUrl}
                        className="vnc-console-frame"
                        allow="clipboard-read; clipboard-write"
                      />
                    </div>
                  ) : (
                    <div className="empty-state">
                      <MonitorPlay size={48} className="empty-state-icon" />
                      <p className="empty-state-text">Nenhuma sessão VNC disponível</p>
                    </div>
                  )}
                </div>
              )}
            </>
          )}
    </Modal>
  );
}

export default VMDetailsModal;
