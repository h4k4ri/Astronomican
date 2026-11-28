import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Server, Cpu, HardDrive, Activity, Clock, ArrowRight, CheckCircle, XCircle, Terminal, Gauge, Layers, Boxes } from 'lucide-react';
import AstronomicanIcon from '../../../shared/components/AstronomicanIcon';
import { nodesService } from '../services/nodesService';
import { clusterResources } from '../../panels/widgets/data';
import { formatBytes, formatUptime, percent } from '../../../shared/utils/format';
import { useAuth } from '../../auth/context/AuthContext';
import { getNodeRouteKey } from '../../proxmox/utils/nodeRoutes';
import './NodesPage.css';
import { useToast } from '../../../shared/components/ui';
import { notifyLoadError } from '../../../shared/utils/loadError';

function NodesPage() {
  const toast = useToast();
  const { permissions } = useAuth();
  const canShell = permissions.includes('nodes.execute');
  const [nodes, setNodes] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    loadNodes();

    const interval = setInterval(() => {
      loadNodes(true);
    }, 5000);

    return () => clearInterval(interval);
  }, []);

  const loadNodes = async (silent = false) => {
    try {
      if (!silent) {
        setLoading(true);
      }
      setError('');

      const data = await nodesService.getNodeMetrics();
      const baseNodes = Array.isArray(data) ? data : [];
      setNodes(baseNodes);
    } catch (err) {
      setError(err.message || 'Falha ao carregar nós');
    } finally {
      if (!silent) {
        setLoading(false);
      }
    }
  };

  // Running / total guests per node, from the cached /cluster/resources of
  // each connection (shared with the panels, refreshed at most every 20 s).
  const [guests, setGuests] = useState({});
  const connectionKey = [...new Set(nodes.map((n) => n.proxmox_connection_id).filter(Boolean))].sort().join(',');
  useEffect(() => {
    if (!connectionKey) return undefined;
    let cancelled = false;
    Promise.all(
      connectionKey.split(',').map((connId) =>
        clusterResources(connId)
          .then((res) => ({ connId, res: Array.isArray(res) ? res : [] }))
          .catch((err) => {
            notifyLoadError(toast, 'os convidados dos nós', err);
            return { connId, res: [] };
          }),
      ),
    ).then((lists) => {
      if (cancelled) return;
      const next = {};
      lists.forEach(({ connId, res }) => {
        res.forEach((r) => {
          if ((r.type !== 'qemu' && r.type !== 'lxc') || r.template) return;
          const k = `${connId}:${r.node}`;
          next[k] = next[k] || { running: 0, total: 0 };
          next[k].total += 1;
          if (r.status === 'running') next[k].running += 1;
        });
      });
      setGuests(next);
    });
    return () => {
      cancelled = true;
    };
  }, [connectionKey, nodes]);

  const stats = React.useMemo(() => {
    const totalNodes = nodes.length;
    const onlineNodes = nodes.filter((n) => n.status === 'online').length;
    const offlineNodes = totalNodes - onlineNodes;
    const avgCpu = nodes.length > 0
      ? nodes.reduce((acc, n) => acc + (n.cpu_usage || 0), 0) / nodes.length * 100
      : 0;

    return [
      { label: 'Total Nodes', value: totalNodes, hint: 'cadastrados' },
      { label: 'Online', value: onlineNodes, hint: 'respondendo' },
      { label: 'Offline', value: offlineNodes, hint: 'sem resposta' },
      { label: 'CPU Médio', value: `${avgCpu.toFixed(0)}%`, hint: 'uso médio' },
    ];
  }, [nodes]);

  if (loading) {
    return (
      <div className="page">
        <div className="loading">
          <div className="spinner"></div>
        </div>
      </div>
    );
  }

  return (
    <div className="page nodes-page">
      <section className="nodes-hero">
        <div className="nodes-hero-copy">
          <div className="nodes-eyebrow">
            <AstronomicanIcon size={16} />
            Nodes
          </div>
          <h1 className="page-title nodes-title">Gerencie seus nós Proxmox</h1>
          <p className="page-description nodes-description">
            Visualize o status, os recursos e a saúde de todos os nós conectados.
          </p>
        </div>
        <div className="nodes-hero-actions">
          <button className="btn btn-primary" onClick={loadNodes}>
            <Activity size={18} /> Sincronizar
          </button>
        </div>
      </section>

      <section className="nodes-stats">
        {stats.map((stat) => (
          <article key={stat.label} className="node-stat-card">
            <span className="node-stat-label">{stat.label}</span>
            <strong className="node-stat-value">{stat.value}</strong>
            <span className="node-stat-hint">{stat.hint}</span>
          </article>
        ))}
      </section>

      {error && (
        <div className="alert alert-error">
          <XCircle size={18} />
          <span>{error}</span>
          <button onClick={() => setError('')} className="alert-close">×</button>
        </div>
      )}

      <section className="nodes-list">
        <div className="nodes-list-header">
          <div>
            <h2 className="section-title">Nós conectados</h2>
            <p className="nodes-list-description">
              CPU, memória, disco, load, swap e convidados aparecem em cada card e são atualizados automaticamente.
            </p>
          </div>
        </div>

        {nodes.length === 0 ? (
          <div className="card nodes-empty-state">
            <div className="nodes-empty-icon">
              <Server size={28} />
            </div>
            <div className="empty-state-title">Nenhum nó encontrado</div>
            <p className="nodes-empty-text">
              Cadastre uma conexão Proxmox e sincronize os nós.
            </p>
          </div>
        ) : (
          <div className="nodes-grid">
            {nodes.map((node) => (
              <article key={node.id} className="node-card-modern">
                <div className="node-card-header">
                  <div className="node-card-icon">
                    <Server size={24} />
                  </div>
                  <div className="node-card-info">
                    <div className="node-card-kicker">Node</div>
                    <h3 className="node-name">{node.node_name}</h3>
                    <span className="node-type">{node.pve_version || '-'}</span>
                  </div>
                  <span className={`node-status-pill ${node.status === 'online' ? 'active' : 'inactive'}`}>
                    {node.status === 'online' ? (
                      <>
                        <CheckCircle size={12} /> Online
                      </>
                    ) : (
                      <>
                        <XCircle size={12} /> Offline
                      </>
                    )}
                  </span>
                </div>

                <div className="node-metrics-title">
                  Métricas principais
                  {node.metrics_stale && (
                    <span className="badge badge-warning" style={{ marginLeft: 8 }}
                      title="O Proxmox não respondeu; estes são os últimos valores salvos, não os atuais.">
                      desatualizadas
                    </span>
                  )}
                </div>
                <div className="node-metrics-grid">
                  <div className="node-metric-item">
                    <Cpu size={14} />
                    <span className="node-metric-label">CPU</span>
                    <span className="node-metric-value">
                      {node.cpu_usage === null || node.cpu_usage === undefined
                        ? '-'
                        : `${(node.cpu_usage * 100).toFixed(0)}%`}
                    </span>
                  </div>
                  <div className="node-metric-item">
                    <HardDrive size={14} />
                    <span className="node-metric-label">Disco</span>
                    <span className="node-metric-value">
                      {formatBytes(node.disk_used)} / {formatBytes(node.disk_total)}
                    </span>
                  </div>
                  <div className="node-metric-item">
                    <Activity size={14} />
                    <span className="node-metric-label">Memória</span>
                    <span className="node-metric-value">
                      {formatBytes(node.memory_used)} / {formatBytes(node.memory_total)}
                    </span>
                  </div>
                  <div className="node-metric-item">
                    <Clock size={14} />
                    <span className="node-metric-label">Uptime</span>
                    <span className="node-metric-value">{formatUptime(node.uptime_seconds)}</span>
                  </div>
                  <div className="node-metric-item" title="Load average de 1, 5 e 15 minutos">
                    <Gauge size={14} />
                    <span className="node-metric-label">Load</span>
                    <span className="node-metric-value">
                      {Array.isArray(node.loadavg) && node.loadavg.length
                        ? node.loadavg.map((v) => Number(v).toFixed(2)).join(' ')
                        : '-'}
                    </span>
                  </div>
                  <div className="node-metric-item">
                    <Layers size={14} />
                    <span className="node-metric-label">Swap</span>
                    <span className="node-metric-value">
                      {node.swap_total ? `${percent(node.swap_used, node.swap_total).toFixed(0)}% de ${formatBytes(node.swap_total)}` : '-'}
                    </span>
                  </div>
                  <div className="node-metric-item">
                    <Boxes size={14} />
                    <span className="node-metric-label">Convidados</span>
                    <span className="node-metric-value">
                      {guests[`${node.proxmox_connection_id}:${node.node_name}`]
                        ? `${guests[`${node.proxmox_connection_id}:${node.node_name}`].running} / ${guests[`${node.proxmox_connection_id}:${node.node_name}`].total} ligados`
                        : '-'}
                    </span>
                  </div>
                </div>

                <div className="node-actions">
                  <span className="node-connection-id">ID: {node.proxmox_connection_id?.slice(0, 8)}...</span>
                  <div className="node-actions-buttons">
                    {canShell && (
                      <Link to={`/nodes/${getNodeRouteKey(node)}/terminal`} className="btn btn-secondary btn-sm">
                        <Terminal size={16} />
                        Terminal
                      </Link>
                    )}
                    <Link to={`/nodes/${getNodeRouteKey(node)}`} className="btn btn-secondary btn-sm">
                      Detalhes
                      <ArrowRight size={16} className="node-arrow" />
                    </Link>
                  </div>
                </div>
              </article>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}

export default NodesPage;
