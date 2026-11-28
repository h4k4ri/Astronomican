import React, { useState, useEffect, useCallback } from 'react';
import { Monitor, Smartphone, Tablet, Bot, RefreshCw, ShieldOff, X, AlertTriangle, Lock } from 'lucide-react';
import { sessionsService } from '../services/sessionsService';
import { useConfirm, useToast } from '../../../shared/components/ui';
import './SessionsPage.css';

function deviceIcon(device) {
  const d = (device || '').toLowerCase();
  if (d === 'mobile') return <Smartphone size={20} />;
  if (d === 'tablet') return <Tablet size={20} />;
  if (d === 'bot') return <Bot size={20} />;
  return <Monitor size={20} />;
}

function formatDate(dateString) {
  if (!dateString) return '-';
  return new Date(dateString).toLocaleString('pt-BR');
}

function SessionsPage() {
  const confirm = useConfirm();
  const toast = useToast();
  const [sessions, setSessions] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [actionInProgress, setActionInProgress] = useState(null);

  const loadSessions = useCallback(async () => {
    try {
      setLoading(true);
      setError('');
      const data = await sessionsService.list();
      const list = Array.isArray(data?.sessions) ? data.sessions : (Array.isArray(data) ? data : []);
      setSessions(list);
    } catch (err) {
      setError(err.message || 'Falha ao carregar sessões');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadSessions();
  }, [loadSessions]);

  const handleRevoke = async (session) => {
    if (session.is_current) return;
    if (!(await confirm({ title: 'Encerrar sessão', message: `Encerrar a sessão iniciada em ${formatDate(session.created_at)}? O dispositivo precisará entrar de novo.`, confirmLabel: 'Encerrar', danger: true }))) return;
    try {
      setActionInProgress(session.id);
      await sessionsService.revoke(session.id);
      toast.success('Sessão encerrada');
      await loadSessions();
    } catch (err) {
      setError(err.message || 'Falha ao encerrar sessão');
    } finally {
      setActionInProgress(null);
    }
  };

  const handleRevokeOthers = async () => {
    const othersCount = sessions.filter(s => !s.is_current).length;
    if (othersCount === 0) return;
    if (!(await confirm({ title: 'Encerrar outras sessões', message: `Encerrar ${othersCount} sessão(ões) ativa(s)? Você permanecerá conectado neste navegador.`, confirmLabel: 'Encerrar', danger: true }))) return;
    try {
      setActionInProgress('others');
      await sessionsService.revokeOthers();
      toast.success('Outras sessões encerradas');
      await loadSessions();
    } catch (err) {
      setError(err.message || 'Falha ao encerrar outras sessões');
    } finally {
      setActionInProgress(null);
    }
  };

  const othersCount = sessions.filter(s => !s.is_current).length;

  return (
    <div className="page">
      <div className="page-header">
        <div>
          <h1 className="page-title">Sessões</h1>
          <p className="page-subtitle">Gerencie os dispositivos conectados à sua conta.</p>
        </div>
        <div className="sessions-actions">
          <button className="btn btn-secondary" onClick={loadSessions} disabled={loading}>
            <RefreshCw size={16} /> Atualizar
          </button>
          <button
            className="btn btn-danger"
            onClick={handleRevokeOthers}
            disabled={loading || actionInProgress === 'others' || othersCount === 0}
          >
            <ShieldOff size={16} /> Encerrar outras ({othersCount})
          </button>
        </div>
      </div>

      {error && (
        <div className="error-message">
          <AlertTriangle size={16} /> {error}
        </div>
      )}

      {loading ? (
        <div className="loading">
          <div className="spinner"></div>
        </div>
      ) : sessions.length === 0 ? (
        <div className="card">
          <div className="empty-state">
            <div className="empty-state-icon"><Lock size={28} /></div>
            <h3 className="empty-state-title">Nenhuma sessão ativa</h3>
            <p>Faça login para criar uma sessão.</p>
          </div>
        </div>
      ) : (
        <div className="sessions-list">
          {sessions.map((s) => (
            <div key={s.id} className={`session-card ${s.is_current ? 'current' : ''}`}>
              <div className="session-icon">
                {deviceIcon(s.device)}
              </div>
              <div className="session-content">
                <div className="session-header">
                  <h3 className="session-title">
                    {s.device || 'Desconhecido'} · {s.os || 'Desconhecido'}
                  </h3>
                  {s.is_current && (
                    <span className="session-badge-current">Sessão atual</span>
                  )}
                </div>
                <div className="session-meta">
                  <div className="session-meta-row">
                    <span className="session-meta-label">Navegador:</span>
                    <span>{s.browser || 'Desconhecido'}</span>
                  </div>
                  <div className="session-meta-row">
                    <span className="session-meta-label">IP:</span>
                    <span>{s.ip_address || '-'}</span>
                  </div>
                  <div className="session-meta-row">
                    <span className="session-meta-label">Iniciada:</span>
                    <span>{formatDate(s.created_at)}</span>
                  </div>
                  <div className="session-meta-row">
                    <span className="session-meta-label">Último uso:</span>
                    <span>{formatDate(s.last_used_at)}</span>
                  </div>
                  <div className="session-meta-row">
                    <span className="session-meta-label">Expira:</span>
                    <span>{formatDate(s.expires_at)}</span>
                  </div>
                </div>
              </div>
              <div className="session-actions">
                <button
                  type="button"
                  className="btn btn-danger btn-sm btn-icon"
                  aria-label="Encerrar sessão"
                  onClick={() => handleRevoke(s)}
                  disabled={s.is_current || actionInProgress === s.id}
                  title={s.is_current ? 'Não é possível encerrar a sessão atual' : 'Encerrar sessão'}
                >
                  <X size={16} />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export default SessionsPage;
