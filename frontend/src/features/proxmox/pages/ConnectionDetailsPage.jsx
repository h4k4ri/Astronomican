import React, { useState, useEffect } from 'react';
import { useParams, useNavigate, Link } from 'react-router-dom';
import { Layers3, RefreshCw, Trash2, CheckCircle, Server, Zap, ShieldAlert, Pencil } from 'lucide-react';
import { proxmoxService } from '../services/proxmoxService';
import {
  getConnectionRouteKey,
  resolveConnectionByKey,
} from '../utils/connectionRoutes';
import { getNodeRouteKey } from '../utils/nodeRoutes';
import { useAuth } from '../../auth/context/AuthContext';
import { PageHeader, EmptyState, useConfirm, useToast } from '../../../shared/components/ui';
import { pveService } from '../../../shared/services/pveService';
import { clusterResources } from '../../panels/widgets/data';
import { formatBytes, formatUptime, percent } from '../../../shared/utils/format';
import { notifyLoadError } from '../../../shared/utils/loadError';

function ConnectionDetailsPage() {
  const { permissions } = useAuth();
  const canEdit = permissions.includes('connections.write');
  const canExecute = permissions.includes('connections.execute');
  const canDelete = permissions.includes('connections.delete');
  const confirm = useConfirm();
  const toast = useToast();
  const [busy, setBusy] = useState(''); // 'test' | 'sync' | ''
  const { connectionKey } = useParams();
  const navigate = useNavigate();
  const [connection, setConnection] = useState(null);
  const [connectionId, setConnectionId] = useState('');
  const [nodes, setNodes] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    loadData();
  }, [connectionKey]);

  // Live load/swap per node and guest counts, read once per page load.
  const [live, setLive] = useState({});
  const nodeNames = nodes.filter((n) => n.status === 'online').map((n) => n.node_name).join(',');
  useEffect(() => {
    if (!connectionId) return undefined;
    let cancelled = false;
    const names = nodeNames ? nodeNames.split(',') : [];
    Promise.all([
      clusterResources(connectionId).catch((err) => { notifyLoadError(toast, 'os recursos do cluster', err); return []; }),
      ...names.map((name) =>
        pveService.readConnection(connectionId, `/nodes/${name}/status`).then((st) => [name, st]).catch((err) => {
          notifyLoadError(toast, `o status do nó ${name}`, err);
          return [name, null];
        }),
      ),
    ]).then(([res, ...statuses]) => {
      if (cancelled) return;
      const next = {};
      (Array.isArray(res) ? res : []).forEach((r) => {
        if ((r.type !== 'qemu' && r.type !== 'lxc') || r.template) return;
        next[r.node] = next[r.node] || { running: 0, total: 0 };
        next[r.node].total += 1;
        if (r.status === 'running') next[r.node].running += 1;
      });
      statuses.forEach(([name, st]) => {
        if (!st) return;
        next[name] = { running: 0, total: 0, ...next[name], loadavg: st.loadavg, swap: st.swap };
      });
      setLive(next);
    });
    return () => {
      cancelled = true;
    };
  }, [connectionId, nodeNames]);

  const loadData = async ({ autoSync = true } = {}) => {
    try {
      setLoading(true);
      let syncErrorMessage = '';
      const connRes = await proxmoxService.getConnections();

      const resolvedConnection = resolveConnectionByKey(connRes, connectionKey);
      if (!resolvedConnection) {
        throw new Error('Conexão não encontrada');
      }

      const routeKey = getConnectionRouteKey(resolvedConnection);
      if (routeKey && routeKey !== connectionKey) {
        navigate(`/connections/${routeKey}`, { replace: true });
        return;
      }

      setConnectionId(resolvedConnection.id);

      if (autoSync) {
        try {
          await proxmoxService.syncNodes(resolvedConnection.id);
        } catch (syncErr) {
          syncErrorMessage = syncErr.message || 'Erro ao sincronizar nós';
        }
      }

      const [connectionData, nodesData] = await Promise.all([
        proxmoxService.getConnection(resolvedConnection.id),
        proxmoxService.getNodes(resolvedConnection.id),
      ]);

      setConnection(connectionData);
      setNodes(nodesData || []);
      setError(syncErrorMessage);
    } catch (err) {
      setError(err.message || 'Erro ao carregar dados');
    } finally {
      setLoading(false);
    }
  };

  const handleTest = async () => {
    if (!connectionId) return;
    setBusy('test');
    try {
      // The API answers 200 with success=false when the test fails.
      const result = await proxmoxService.testConnection(connectionId);
      if (result && result.success === false) {
        toast.error(`Teste falhou: ${result.error || result.message}`);
      } else {
        toast.success('Conexão com o Proxmox OK');
      }
      await loadData({ autoSync: false });
    } catch (err) {
      toast.error(`Teste falhou: ${err.message}`);
    } finally {
      setBusy('');
    }
  };

  const handleSync = async () => {
    if (!connectionId) return;
    setBusy('sync');
    try {
      await proxmoxService.syncNodes(connectionId);
      await loadData({ autoSync: false });
      toast.success('Nós sincronizados');
    } catch (err) {
      toast.error(`Falha ao sincronizar: ${err.message}`);
    } finally {
      setBusy('');
    }
  };

  const handleDelete = async () => {
    if (!connectionId) return;
    const ok = await confirm({
      title: 'Excluir conexão',
      message: `A conexão “${connection.name}” e seus nós serão removidos do Astronomican. Nada é alterado no Proxmox.`,
      confirmLabel: 'Excluir',
      danger: true,
      typeToConfirm: connection.name,
    });
    if (!ok) return;
    try {
      await proxmoxService.deleteConnection(connectionId);
      toast.success('Conexão excluída');
      navigate('/connections');
    } catch (err) {
      toast.error(`Falha ao excluir: ${err.message}`);
    }
  };

  const formatDate = (dateString) => {
    if (!dateString) return '-';
    return new Date(dateString).toLocaleString('pt-BR');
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

  if (!connection) {
    return (
      <div className="page">
        <div className="error-message">Conexão não encontrada</div>
        <Link to="/connections" className="btn btn-secondary mt-3">
          Voltar
        </Link>
      </div>
    );
  }

  return (
    <div className="page">
      <PageHeader
        icon={Server}
        title={connection.name}
        subtitle={connection.api_url}
        back={{ to: '/connections', label: 'Clusters' }}
        actions={
          <div className="ui-toolbar">
            <Link to={`/connections/${connectionKey}/cluster`} className="btn btn-primary">
              <Layers3 size={16} /> Cluster
            </Link>
            <Link to={`/operations/${connectionKey}`} className="btn btn-secondary">
              <Zap size={16} /> Operações
            </Link>
            {canExecute && (
              <>
                <span className="ui-toolbar__sep" aria-hidden="true" />
                <button type="button" className="btn btn-secondary" onClick={handleTest} disabled={Boolean(busy)}>
                  <CheckCircle size={16} className={busy === 'test' ? 'spinning' : ''} /> Testar
                </button>
                <button type="button" className="btn btn-secondary" onClick={handleSync} disabled={Boolean(busy)}>
                  <RefreshCw size={16} className={busy === 'sync' ? 'spinning' : ''} /> Sincronizar nós
                </button>
              </>
            )}
            {(canEdit || canDelete) && <span className="ui-toolbar__sep" aria-hidden="true" />}
            {canEdit && (
              <Link to={`/connections/${connectionKey}/edit`} className="btn btn-secondary btn-icon" title="Editar conexão" aria-label="Editar conexão">
                <Pencil size={16} />
              </Link>
            )}
            {canDelete && (
              <button type="button" className="btn btn-danger btn-icon" onClick={handleDelete} title="Excluir conexão" aria-label="Excluir conexão">
                <Trash2 size={16} />
              </button>
            )}
          </div>
        }
      >
        {!connection.fingerprint && (
          <p className="ui-callout ui-callout--warning">
            <ShieldAlert size={15} />
            <span>
              Sem fingerprint TLS: conexões a este Proxmox são recusadas até que o certificado seja fixado ou emitido por uma CA confiável.{' '}
              {canEdit && <Link to={`/connections/${connectionKey}/edit`}>Fixar agora</Link>}
            </span>
          </p>
        )}
      </PageHeader>

      {error && <div className="error-message">{error}</div>}

      <div className="grid grid-3 mb-4">
        <div className="stats-card">
          <div className="stats-label">URL da API</div>
          <div className="stats-value text-sm">{connection.api_url}</div>
        </div>
        <div className="stats-card">
          <div className="stats-label">Status</div>
          <div className="stats-value">
            {connection.last_error ? (
              <span className="badge badge-danger">Erro</span>
            ) : connection.last_checked_at ? (
              <span className="badge badge-success">Ativo</span>
            ) : (
              <span className="badge badge-warning">Pendente</span>
            )}
          </div>
        </div>
        <div className="stats-card">
          <div className="stats-label">Última Verificação</div>
          <div className="stats-value text-sm">
            {formatDate(connection.last_checked_at)}
          </div>
        </div>
      </div>

      {connection.last_error && (
        <div className="error-message mb-4">
          Último erro: {connection.last_error}
        </div>
      )}

      <div className="card">
        <div className="card-header">
          <h3 className="card-title">Nós do cluster</h3>
          <span className="badge badge-info">{nodes.length} {nodes.length === 1 ? 'nó' : 'nós'}</span>
        </div>

        {nodes.length === 0 ? (
          <EmptyState
            icon={Server}
            title="Nenhum nó encontrado"
            description="Sincronize para trazer os nós deste cluster."
            action={canExecute && (
              <button type="button" onClick={handleSync} className="btn btn-primary" disabled={Boolean(busy)}>
                <RefreshCw size={16} className={busy === 'sync' ? 'spinning' : ''} /> Sincronizar nós
              </button>
            )}
          />
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Node</th>
                <th>Status</th>
                <th>CPU</th>
                <th>Memória</th>
                <th>Disco</th>
                <th>Load</th>
                <th>Swap</th>
                <th>Convidados</th>
                <th>Uptime</th>
                <th>Versão</th>
              </tr>
            </thead>
            <tbody>
              {nodes.map((node) => (
                <tr key={node.id}>
                  <td className="font-medium">
                    <Link to={`/nodes/${getNodeRouteKey(node)}`}>{node.node_name}</Link>
                  </td>
                  <td>
                    <span className={`badge ${node.status === 'online' ? 'badge-success' : 'badge-danger'}`}>
                      {node.status || 'unknown'}
                    </span>
                  </td>
                  <td>
                    {node.cpu_usage === null || node.cpu_usage === undefined
                      ? '-'
                      : `${(node.cpu_usage * 100).toFixed(1)}%`}
                  </td>
                  <td>
                    {node.memory_used !== null && node.memory_used !== undefined && node.memory_total !== null && node.memory_total !== undefined
                      ? `${formatBytes(node.memory_used)} / ${formatBytes(node.memory_total)}`
                      : '-'}
                  </td>
                  <td>
                    {node.disk_used !== null && node.disk_used !== undefined && node.disk_total !== null && node.disk_total !== undefined
                      ? `${formatBytes(node.disk_used)} / ${formatBytes(node.disk_total)}`
                      : '-'}
                  </td>
                  <td className="text-sm" title="1 · 5 · 15 min">
                    {Array.isArray(live[node.node_name]?.loadavg)
                      ? live[node.node_name].loadavg.map((v) => Number(v).toFixed(2)).join(' ')
                      : '-'}
                  </td>
                  <td className="text-sm">
                    {live[node.node_name]?.swap?.total
                      ? `${percent(live[node.node_name].swap.used, live[node.node_name].swap.total).toFixed(0)}% de ${formatBytes(live[node.node_name].swap.total)}`
                      : '-'}
                  </td>
                  <td className="text-sm">
                    {live[node.node_name] ? `${live[node.node_name].running} / ${live[node.node_name].total}` : '-'}
                  </td>
                  <td>{formatUptime(node.uptime_seconds)}</td>
                  <td className="text-sm text-muted">{node.pve_version || '-'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}

export default ConnectionDetailsPage;
