import React, { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { AlertCircle, ArrowLeft, ExternalLink, Monitor, RefreshCw, Server, Terminal } from 'lucide-react';
import { nodesService } from '../services/nodesService';
import { getNodeRouteKey, resolveNodeByKey } from '../../proxmox/utils/nodeRoutes';
import { resolveWebSocketUrl } from '../../../shared/services/api';
import './NodeTerminalPage.css';

function NodeTerminalPage() {
  const { nodeKey } = useParams();
  const navigate = useNavigate();
  const [node, setNode] = useState(null);
  const [terminalSession, setTerminalSession] = useState(null);
  const [loading, setLoading] = useState(true);
  const [sessionLoading, setSessionLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    loadTerminal();
  }, [nodeKey]);

  const loadTerminal = async () => {
    try {
      setLoading(true);
      setSessionLoading(true);
      setError('');
      setTerminalSession(null);

      const nodes = await nodesService.getAllNodes();
      const resolvedNode = resolveNodeByKey(nodes, nodeKey);
      if (!resolvedNode) {
        throw new Error('Nó não encontrado');
      }

      const routeKey = getNodeRouteKey(resolvedNode);
      if (routeKey && routeKey !== nodeKey) {
        navigate(`/nodes/${routeKey}/terminal`, { replace: true });
        return;
      }

      setNode(resolvedNode);
      const session = await nodesService.createNodeShellSession(resolvedNode.id);
      setTerminalSession(session || null);
    } catch (err) {
      setError(err.message || 'Falha ao abrir terminal');
    } finally {
      setLoading(false);
      setSessionLoading(false);
    }
  };

  // The ticket goes in the URL fragment, which is never sent to the server.
  const buildViewerUrl = (session) =>
    session?.websocket_path
      ? `/ssh-viewer.html?ws=${encodeURIComponent(resolveWebSocketUrl(session.websocket_path))}#ticket=${encodeURIComponent(session.ticket || '')}`
      : '';

  const viewerUrl = buildViewerUrl(terminalSession);

  // Tickets are single-use, so a new tab needs its own session.
  const openInNewTab = async () => {
    if (!node?.id) return;
    const viewerTab = window.open('about:blank', '_blank');
    if (viewerTab) {
      viewerTab.opener = null;
    }

    try {
      const nextViewerUrl = buildViewerUrl(await nodesService.createNodeShellSession(node.id));
      if (!nextViewerUrl) {
        throw new Error('Sessão de terminal indisponível');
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
      setError(err.message || 'Falha ao abrir terminal em nova aba');
    }
  };

  return (
    <div className="page node-terminal-page">
      <section className="node-terminal-hero">
        <div className="node-terminal-copy">
          <div className="node-terminal-eyebrow">
            <Terminal size={14} />
            Terminal
          </div>
          <h1 className="page-title node-terminal-title">{node?.node_name || 'Terminal do nó'}</h1>
          <p className="page-description node-terminal-description">
            Sessão SSH direta no nó, usando as credenciais salvas.
          </p>

          <div className="node-terminal-breadcrumb">
            <Link to="/nodes">Nodes</Link>
            <span>/</span>
            <Link to={`/nodes/${nodeKey}`}>{node?.node_name || nodeKey}</Link>
            <span>/</span>
            <span>Terminal</span>
          </div>
        </div>

        <div className="node-terminal-actions">
          <Link to={`/nodes/${nodeKey}`} className="btn btn-secondary">
            <ArrowLeft size={16} />
            Voltar
          </Link>
          <button className="btn btn-primary" onClick={loadTerminal} disabled={loading || sessionLoading}>
            <RefreshCw size={16} className={loading || sessionLoading ? 'spinning' : ''} />
            Recarregar sessão
          </button>
        </div>
      </section>

      {error && (
        <div className="alert alert-error">
          <AlertCircle size={18} />
          <span>{error}</span>
          {error.toLowerCase().includes('ssh access') && (
            <Link to={`/nodes/${nodeKey}/ssh`} className="btn btn-secondary btn-sm">
              Configurar SSH
            </Link>
          )}
        </div>
      )}

      <section className="node-terminal-panel card">
        <div className="node-terminal-panel-header">
          <div>
            <h2 className="section-title">Terminal remoto</h2>
            <p className="node-terminal-panel-description">
              {node?.status === 'online'
                ? 'A sessão está pronta para uso.'
                : 'O nó está offline, mas o terminal pode depender de uma sessão SSH válida.'}
            </p>
          </div>
          <div className="node-terminal-panel-meta">
            <span className="badge badge-info">
              <Server size={14} />
              {node?.status || 'unknown'}
            </span>
            <span className="badge badge-secondary">
              <Monitor size={14} />
              SSH
            </span>
          </div>
        </div>

        <div className="node-terminal-frame-wrapper">
          {loading || sessionLoading ? (
            <div className="loading node-terminal-loading">
              <div className="spinner"></div>
            </div>
          ) : viewerUrl ? (
            <iframe
              className="node-terminal-frame"
              title="SSH terminal"
              src={viewerUrl}
            />
          ) : (
            <div className="empty-state node-terminal-empty">
              <AlertCircle size={48} className="empty-state-icon" />
              <h3 className="empty-state-title">Terminal indisponível</h3>
              <p className="nodes-empty-text">Não foi possível gerar a sessão SSH.</p>
            </div>
          )}
        </div>

        {viewerUrl && (
          <div className="node-terminal-footer">
            <span className="node-terminal-hint">Se preferir, abra o terminal em uma nova aba.</span>
            <button className="btn btn-secondary btn-sm" onClick={openInNewTab}>
              <ExternalLink size={16} />
              Abrir em nova aba
            </button>
          </div>
        )}
      </section>
    </div>
  );
}

export default NodeTerminalPage;
