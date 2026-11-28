import React, { useState } from 'react';
import { Box, Zap, Camera, Shield, AlertCircle, Info, Activity } from 'lucide-react';
import { useActionCatalog } from '../../../shared/hooks/useActionCatalog';
import { GuestActionBar, GuestSnapshots, GuestFirewall } from './guest/GuestOperations';
import { GuestSummary, useGuestLive } from './guest/GuestSummary';
import GuestMetrics from './guest/GuestMetrics';
import TabStrip from './guest/TabStrip';
import './VMDetailsModal.css';
import { Modal, Loading } from '../../../shared/components/ui';

function ContainerDetailsModal({ nodeId, connectionId, vmid, name, status, onClose, onChanged }) {
  const catalog = useActionCatalog();
  const target = { type: 'node', id: nodeId, connectionId };
  const live = useGuestLive({ kind: 'lxc', nodeId, connectionId, vmid });
  const { config, configError: error } = live;
  const loadConfig = live.reload;
  const [activeTab, setActiveTab] = useState('geral');

  const tabs = [
    { id: 'geral', label: 'Geral', icon: Info },
    { id: 'metricas', label: 'Métricas', icon: Activity },
    { id: 'config', label: 'Configuração', icon: Box },
    { id: 'operacoes', label: 'Operações', icon: Zap },
    { id: 'snapshots', label: 'Snapshots', icon: Camera },
    { id: 'firewall', label: 'Firewall', icon: Shield },
  ];

  return (
    <Modal size="xl" icon={Box} kicker={`Container · ${vmid}`} title={name || `CT ${vmid}`} onClose={onClose} className="vm-details-modal">
          <TabStrip items={tabs} value={activeTab} onChange={setActiveTab} />

          {activeTab === 'geral' && (
            <div className="config-section">
              {!live.status && !config && !error ? <Loading /> : <GuestSummary kind="lxc" live={live} vmid={vmid} />}
              {error && <div className="error-message"><AlertCircle size={16} /> {error}</div>}
            </div>
          )}

          {activeTab === 'metricas' && (
            <div className="config-section">
              <GuestMetrics kind="lxc" nodeId={nodeId} vmid={vmid} />
            </div>
          )}

          {activeTab === 'config' && (
            <div className="config-section">
              {error && (
                <div className="error-message"><AlertCircle size={16} /> {error}</div>
              )}
              {!error && !config && <div className="loading"><div className="spinner"></div></div>}
              {config && (
                <dl className="px-kv">
                  {Object.entries(config)
                    .filter(([k]) => k !== 'digest')
                    .sort(([a], [b]) => a.localeCompare(b))
                    .map(([k, v]) => (
                      <React.Fragment key={k}>
                        <dt>{k}</dt>
                        <dd><code>{String(v)}</code></dd>
                      </React.Fragment>
                    ))}
                </dl>
              )}
            </div>
          )}

          {activeTab === 'operacoes' && (
            <div className="config-section">
              <GuestActionBar
                kind="lxc"
                catalog={catalog}
                target={target}
                vmid={vmid}
                name={name}
                status={live.status?.status || status}
                onChanged={() => { loadConfig(); onChanged?.(); }}
                onDeleted={onClose}
              />
            </div>
          )}

          {activeTab === 'snapshots' && (
            <div className="config-section">
              <GuestSnapshots kind="lxc" catalog={catalog} target={target} vmid={vmid} />
            </div>
          )}

          {activeTab === 'firewall' && (
            <div className="config-section">
              <GuestFirewall kind="lxc" catalog={catalog} target={target} vmid={vmid} />
            </div>
          )}
    </Modal>
  );
}

export default ContainerDetailsModal;
