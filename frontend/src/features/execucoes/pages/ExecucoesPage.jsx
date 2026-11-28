import React, { useState, useEffect } from 'react';
import { Play, CheckCircle, XCircle, Clock, Server } from 'lucide-react';
import { proxmoxService } from '../../proxmox/services/proxmoxService';
import './ExecucoesPage.css';

function ExecucoesPage() {
  const [executions, setExecutions] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    loadExecutions();
  }, []);

  const loadExecutions = async () => {
    try {
      setLoading(true);
      setError('');
      const response = await proxmoxService.getSyncExecutions();
      setExecutions(response?.executions || []);
    } catch (err) {
      setError(err.message || 'Falha ao carregar execuções');
    } finally {
      setLoading(false);
    }
  };

  const formatDate = (dateString) => {
    if (!dateString) return '-';
    return new Date(dateString).toLocaleString('pt-BR');
  };

  const formatDuration = (startedAt, finishedAt) => {
    if (!startedAt || !finishedAt) return '-';
    const start = new Date(startedAt);
    const end = new Date(finishedAt);
    const diff = Math.round((end - start) / 1000);
    if (diff < 60) return `${diff}s`;
    if (diff < 3600) return `${Math.floor(diff / 60)}m ${diff % 60}s`;
    return `${Math.floor(diff / 3600)}h ${Math.floor((diff % 3600) / 60)}m`;
  };

  const getStatusIcon = (status) => {
    switch (status) {
      case 'success':
        return <CheckCircle size={18} className="status-icon success" />;
      case 'failed':
        return <XCircle size={18} className="status-icon failed" />;
      case 'running':
        return <Clock size={18} className="status-icon running" />;
      default:
        return <Clock size={18} className="status-icon pending" />;
    }
  };

  const getStatusLabel = (status) => {
    switch (status) {
      case 'success':
        return 'Sucesso';
      case 'failed':
        return 'Falhou';
      case 'running':
        return 'Em execução';
      default:
        return 'Pendente';
    }
  };

  return (
    <div className="page">
      <div className="page-header">
        <h1 className="page-title">Execuções de Sincronização</h1>
      </div>

      {error && <div className="error-message">{error}</div>}

      {loading ? (
        <div className="loading">
          <div className="spinner"></div>
        </div>
      ) : executions.length === 0 ? (
        <div className="card">
          <div className="empty-state">
            <div className="empty-state-icon">▶</div>
            <h3 className="empty-state-title">Nenhuma execução registrada</h3>
            <p>As execuções de sincronização aparecerão aqui.</p>
          </div>
        </div>
      ) : (
        <div className="executions-list">
          {executions.map((exec) => (
            <div key={exec.id} className="execution-card">
              <div className="execution-icon">
                <Server size={24} />
              </div>
              <div className="execution-content">
                <div className="execution-header">
                  <span className="execution-connection">{exec.connection_name || 'Conexão'}</span>
                  <div className="execution-status">
                    {getStatusIcon(exec.status)}
                    <span className={`execution-status-text ${exec.status}`}>
                      {getStatusLabel(exec.status)}
                    </span>
                  </div>
                </div>
                <div className="execution-meta">
                  <span className="execution-date">
                    <Clock size={14} />
                    {formatDate(exec.started_at)}
                  </span>
                  {exec.nodes_synced > 0 && (
                    <span className="execution-nodes">
                      <Server size={14} />
                      {exec.nodes_synced} nós sincronizados
                    </span>
                  )}
                  {exec.finished_at && (
                    <span className="execution-duration">
                      Duração: {formatDuration(exec.started_at, exec.finished_at)}
                    </span>
                  )}
                </div>
                {exec.error_message && (
                  <div className="execution-error">
                    {exec.error_message}
                  </div>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export default ExecucoesPage;
