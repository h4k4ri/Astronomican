import React, { useState, useEffect } from 'react';
import { Link } from 'react-router-dom';
import { Server, Trash2, RefreshCw, Plus, CheckCircle, XCircle, Clock, AlertCircle, Globe, Layers3, Info } from 'lucide-react';
import AstronomicanIcon from '../../../shared/components/AstronomicanIcon';
import { proxmoxService } from '../services/proxmoxService';
import { getConnectionRouteKey } from '../utils/connectionRoutes';
import { nodesService } from '../../nodes/services/nodesService';
import { useConfirm, useToast } from '../../../shared/components/ui';
import { useAuth } from '../../auth/context/AuthContext';
import './ConnectionsPage.css';
import { notifyLoadError } from '../../../shared/utils/loadError';

function ConnectionsPage() {
  const [connections, setConnections] = useState([]);
  const [loading, setLoading] = useState(true);
  const [testing, setTesting] = useState(null);
  const [error, setError] = useState('');
  const [nodeCounts, setNodeCounts] = useState({});
  const confirm = useConfirm();
  const toast = useToast();
  const { permissions } = useAuth();
  const canExecute = permissions.includes('connections.execute');
  const canDelete = permissions.includes('connections.delete');

  useEffect(() => {
    loadConnections();
  }, []);

  const loadConnections = async () => {
    try {
      setLoading(true);
      setError('');
      const [connectionsData, nodesData] = await Promise.all([
        proxmoxService.getConnections(),
        nodesService.getAllNodes().catch((err) => { notifyLoadError(toast, 'a contagem de nós', err); return []; }),
      ]);

      setConnections(Array.isArray(connectionsData) ? connectionsData : []);

      const counts = {};
      (Array.isArray(nodesData) ? nodesData : []).forEach((node) => {
        if (!node?.proxmox_connection_id) return;
        counts[node.proxmox_connection_id] = (counts[node.proxmox_connection_id] || 0) + 1;
      });
      setNodeCounts(counts);
    } catch (err) {
      setError(err.message || 'Falha ao carregar conexões');
    } finally {
      setLoading(false);
    }
  };

  const handleTest = async (id, e) => {
    e.stopPropagation();
    try {
      setTesting(id);
      // The API answers 200 with success=false when the test fails.
      const result = await proxmoxService.testConnection(id);
      if (result && result.success === false) toast.error(`Teste falhou: ${result.error || result.message}`);
      else toast.success('Conexão com o Proxmox OK');
      await loadConnections();
    } catch (err) {
      toast.error(`Teste falhou: ${err.message}`);
    } finally {
      setTesting(null);
    }
  };

  const handleDelete = async (conn, e) => {
    e.stopPropagation();
    const ok = await confirm({
      title: 'Excluir conexão',
      message: `A conexão “${conn.name}” e seus nós serão removidos do Astronomican. Nada é alterado no Proxmox.`,
      confirmLabel: 'Excluir',
      danger: true,
      typeToConfirm: conn.name,
    });
    if (!ok) return;
    try {
      await proxmoxService.deleteConnection(conn.id);
      toast.success('Conexão excluída');
      await loadConnections();
    } catch (err) {
      toast.error(`Falha ao excluir: ${err.message}`);
    }
  };

  const formatDate = (dateString) => {
    if (!dateString) return '-';
    return new Date(dateString).toLocaleString('pt-BR');
  };

  const getStatusIcon = (status) => {
    switch (status) {
      case 'success':
        return <CheckCircle size={18} className="status-icon success" />;
      case 'failed':
        return <XCircle size={18} className="status-icon failed" />;
      default:
        return <Clock size={18} className="status-icon pending" />;
    }
  };

  const getStatusLabel = (status) => {
    switch (status) {
      case 'success':
        return 'Ativo';
      case 'failed':
        return 'Erro';
      default:
        return 'Pendente';
    }
  };

  const getConnectionStatus = (conn) => {
    if (conn.last_error) return 'failed';
    if (conn.last_checked_at) return 'success';
    return 'pending';
  };

  const stats = React.useMemo(() => {
    const total = connections.length;
    const active = connections.filter((c) => c.last_checked_at && !c.last_error).length;
    const errorCount = connections.filter((c) => c.last_error).length;
    const lastSync = connections.find((c) => c.last_checked_at)?.last_checked_at;

    return [
      { label: 'Clusters', value: total, hint: 'cadastrados' },
      { label: 'Ativos', value: active, hint: 'respondendo' },
      { label: 'Erros', value: errorCount, hint: 'com problemas' },
      { label: 'Última Verificação', value: lastSync ? formatDate(lastSync) : '-', hint: '' },
    ];
  }, [connections]);

  const getConnectionIcon = (type) => {
    switch (type) {
      case 'proxmox':
        return <Server size={24} />;
      default:
        return <Globe size={24} />;
    }
  };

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
    <div className="page connections-page">
      <section className="connections-hero">
        <div className="connections-hero-copy">
          <div className="connections-eyebrow">
            <AstronomicanIcon size={16} />
            Clusters
          </div>
          <h1 className="page-title connections-title">Gerencie seus clusters Proxmox</h1>
          <p className="page-description connections-description">
            Conecte, teste e sincronize nós dos seus clusters Proxmox para monitoramento centralizado.
          </p>
        </div>
        <div className="connections-hero-actions">
          <div className="connections-hero-note">
            <RefreshCw size={16} />
            Sincronize, teste e abra cada cluster nos cards abaixo.
          </div>
          <Link to="/connections/new" className="btn btn-primary">
            <Plus size={18} /> Nova conexão
          </Link>
        </div>
      </section>

      <section className="connections-stats">
        {stats.map((stat) => (
          <article key={stat.label} className="connection-stat-card">
            <span className="connection-stat-label">{stat.label}</span>
            <strong className="connection-stat-value">{stat.value}</strong>
            {stat.hint && <span className="connection-stat-hint">{stat.hint}</span>}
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

      <section className="connections-list">
        <div className="connections-list-header">
          <div>
            <h2 className="section-title">Clusters conectados</h2>
            <p className="connections-list-description">
              Gerencie suas conexões com os clusters Proxmox.
            </p>
          </div>
        </div>

        {connections.length === 0 ? (
          <div className="card connections-empty-state">
            <div className="connections-empty-icon">
              <Server size={28} />
            </div>
            <div className="empty-state-title">Nenhum cluster cadastrado</div>
            <p className="connections-empty-text">
              Cadastre sua primeira conexão com um cluster Proxmox.
            </p>
          </div>
        ) : (
          <div className="connections-grid">
            {connections.map((conn) => {
              const status = getConnectionStatus(conn);
              const infoPath = `/connections/${getConnectionRouteKey(conn)}`;
              const clusterPath = `/connections/${getConnectionRouteKey(conn)}/cluster`;
              return (
                <article key={conn.id} className="connection-card-modern">
                  <div className="connection-card-header">
                    <div className="connection-card-identity">
                      <div className="connection-card-icon">
                        {getConnectionIcon(conn.type)}
                      </div>
                      <div className="connection-card-info">
                        <div className="connection-card-label-row">
                          <span className="connection-card-kicker">Cluster</span>
                          <span className={`connection-status-pill ${status}`}>
                            {getStatusIcon(status)}
                            {getStatusLabel(status)}
                          </span>
                        </div>
                        <Link to={clusterPath} className="connection-name-tag">
                          {conn.name}
                        </Link>
                        <a
                          href={conn.api_url}
                          target="_blank"
                          rel="noreferrer"
                          className="connection-url"
                        >
                          {conn.api_url}
                        </a>
                      </div>
                    </div>
                  </div>

                  <div className="connection-meta-row">
                    <div className="connection-tags-row">
                      <span className="connection-mini-tag">
                        <span>Nós</span>
                        <strong>{nodeCounts[conn.id] || 0}</strong>
                      </span>
                      <span className={`connection-mini-tag ${status === 'success' ? 'success' : status === 'failed' ? 'failed' : 'pending'}`}>
                        {status === 'success' ? 'Online' : status === 'failed' ? 'Offline' : 'Pendente'}
                      </span>
                      <span className="connection-mini-tag">
                        {conn.last_checked_at ? formatDate(conn.last_checked_at) : 'Sem verificação'}
                      </span>
                    </div>
                  </div>

                  <div className="connection-actions">
                    <Link to={clusterPath} className="btn btn-primary btn-sm">
                      <Layers3 size={14} /> Cluster
                    </Link>
                    <Link to={infoPath} className="btn btn-secondary btn-sm">
                      <Info size={14} /> Detalhes
                    </Link>
                    <span className="connection-actions__spacer" />
                    {canExecute && (
                      <button
                        type="button"
                        className="btn btn-secondary btn-sm btn-icon"
                        onClick={(e) => handleTest(conn.id, e)}
                        disabled={testing === conn.id}
                        title="Testar conexão"
                        aria-label={`Testar conexão ${conn.name}`}
                      >
                        <RefreshCw size={14} className={testing === conn.id ? 'spinning' : ''} />
                      </button>
                    )}
                    {canDelete && (
                      <button
                        type="button"
                        className="btn btn-danger btn-sm btn-icon"
                        onClick={(e) => handleDelete(conn, e)}
                        title="Excluir conexão"
                        aria-label={`Excluir conexão ${conn.name}`}
                      >
                        <Trash2 size={14} />
                      </button>
                    )}
                  </div>

                  {conn.last_error && (
                    <div className="connection-error-panel">
                      <div className="connection-error-header">
                        <AlertCircle size={14} /> Erro
                      </div>
                      <div className="connection-error-message">
                        {conn.last_error}
                      </div>
                    </div>
                  )}
                </article>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
}

export default ConnectionsPage;
