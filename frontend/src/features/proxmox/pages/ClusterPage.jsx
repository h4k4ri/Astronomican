import React, { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { ArrowLeft, Clock3, Layers3, RefreshCw, Shield, FileText, Inbox } from 'lucide-react';
import { proxmoxService } from '../services/proxmoxService';
import { getConnectionRouteKey, resolveConnectionByKey } from '../utils/connectionRoutes';
import { getNodeRouteKey } from '../utils/nodeRoutes';
import './NodeDetailsPage.css';
import './ClusterPage.css';
import { useToast } from '../../../shared/components/ui';
import { notifyLoadError } from '../../../shared/utils/loadError';

const CORE_PATHS = [
  '/cluster',
  '/cluster/status',
  '/cluster/resources',
  '/cluster/tasks',
  '/cluster/options',
  '/cluster/log',
  '/cluster/nextid',
];

const CLUSTER_SECTIONS = [
  {
    id: 'core',
    label: 'Core',
    description: 'Status do cluster, recursos, tarefas e opções principais.',
    match: (endpoint) => CORE_PATHS.includes(endpoint.path),
  },
  {
    id: 'backup',
    label: 'Backup',
    description: 'Jobs e informações de backup do datacenter.',
    match: (endpoint) => endpoint.path.startsWith('/cluster/backup'),
  },
  {
    id: 'ha',
    label: 'HA',
    description: 'Alta disponibilidade, recursos e grupos.',
    match: (endpoint) => endpoint.path.startsWith('/cluster/ha'),
  },
  {
    id: 'firewall',
    label: 'Firewall',
    description: 'Regras, aliases, IP sets e opções globais.',
    match: (endpoint) => endpoint.path.startsWith('/cluster/firewall'),
  },
  {
    id: 'metrics',
    label: 'Métricas',
    description: 'Servidores externos e exportação de métricas.',
    match: (endpoint) => endpoint.path.startsWith('/cluster/metrics'),
  },
  {
    id: 'mapping',
    label: 'Mappings',
    description: 'Mapeamentos PCI, USB e diretórios.',
    match: (endpoint) => endpoint.path.startsWith('/cluster/mapping'),
  },
  {
    id: 'config',
    label: 'Config',
    description: 'Configuração do cluster, corosync e join.',
    match: (endpoint) => endpoint.path.startsWith('/cluster/config'),
  },
  {
    id: 'sdn',
    label: 'SDN',
    description: 'Zonas, VNets e subnets da SDN.',
    match: (endpoint) => endpoint.path.startsWith('/cluster/sdn'),
  },
  {
    id: 'ceph',
    label: 'Ceph',
    description: 'Status e visão geral do Ceph no cluster.',
    match: (endpoint) => endpoint.path.startsWith('/cluster/ceph'),
  },
  {
    id: 'jobs',
    label: 'Jobs',
    description: 'Jobs do cluster e notificações.',
    match: (endpoint) =>
      endpoint.path.startsWith('/cluster/jobs') || endpoint.path.startsWith('/cluster/notifications'),
  },
  {
    id: 'bulk',
    label: 'Ações',
    description: 'Índice de bulk actions disponíveis para guests.',
    match: (endpoint) => endpoint.path.startsWith('/cluster/bulk-action'),
  },
];

const SECTION_TITLES = {
  core: 'Core',
  backup: 'Backup',
  ha: 'HA',
  firewall: 'Firewall',
  metrics: 'Métricas',
  mapping: 'Mappings',
  config: 'Config',
  sdn: 'SDN',
  ceph: 'Ceph',
  jobs: 'Jobs',
  bulk: 'Ações',
};

const ENDPOINT_LABELS = {
  '/cluster': 'Índice',
  '/cluster/status': 'Status',
  '/cluster/resources': 'Resources',
  '/cluster/tasks': 'Tasks',
  '/cluster/options': 'Options',
  '/cluster/log': 'Log',
  '/cluster/nextid': 'Next ID',
  '/cluster/backup': 'Jobs',
  '/cluster/backup-info': 'Info',
  '/cluster/ha': 'Índice',
  '/cluster/ha/resources': 'Resources',
  '/cluster/ha/groups': 'Groups',
  '/cluster/ha/status/current': 'Current',
  '/cluster/firewall': 'Índice',
  '/cluster/firewall/options': 'Options',
  '/cluster/firewall/groups': 'Groups',
  '/cluster/firewall/aliases': 'Aliases',
  '/cluster/firewall/ipset': 'IP Sets',
  '/cluster/firewall/rules': 'Rules',
  '/cluster/metrics': 'Índice',
  '/cluster/metrics/server': 'Servers',
  '/cluster/metrics/export': 'Export',
  '/cluster/mapping': 'Índice',
  '/cluster/mapping/pci': 'PCI',
  '/cluster/mapping/usb': 'USB',
  '/cluster/mapping/dir': 'Dir',
  '/cluster/config': 'Índice',
  '/cluster/config/nodes': 'Nodes',
  '/cluster/config/totem': 'Totem',
  '/cluster/config/join': 'Join',
  '/cluster/config/apiversion': 'APIVersion',
  '/cluster/sdn': 'Índice',
  '/cluster/sdn/zones': 'Zones',
  '/cluster/sdn/vnets': 'VNets',
  '/cluster/sdn/subnets': 'Subnets',
  '/cluster/ceph': 'Índice',
  '/cluster/ceph/status': 'Status',
  '/cluster/jobs': 'Índice',
  '/cluster/notifications': 'Index',
  '/cluster/bulk-action': 'Índice',
  '/cluster/bulk-action/guest': 'Guests',
};

const ENDPOINT_HELP = {
  '/cluster': 'Lista das rotas principais do cluster.',
  '/cluster/status': 'Estado geral, quorum e nós do cluster.',
  '/cluster/resources': 'Recursos agregados do cluster por tipo.',
  '/cluster/tasks': 'Tasks recentes do cluster.',
  '/cluster/options': 'Opções globais do datacenter.',
  '/cluster/log': 'Últimos eventos e logs do cluster.',
  '/cluster/nextid': 'Próximo VMID disponível.',
  '/cluster/backup': 'Jobs de backup configurados no datacenter.',
  '/cluster/backup-info': 'Informações agregadas de backup.',
  '/cluster/ha/resources': 'Recursos configurados no HA.',
  '/cluster/ha/groups': 'Grupos de alta disponibilidade.',
  '/cluster/ha/status/current': 'Status atual do HA.',
  '/cluster/firewall/options': 'Opções globais do firewall.',
  '/cluster/firewall/groups': 'Security groups.',
  '/cluster/firewall/aliases': 'Aliases globais de firewall.',
  '/cluster/firewall/ipset': 'IP sets globais.',
  '/cluster/firewall/rules': 'Regras globais do firewall.',
  '/cluster/metrics/server': 'Servidores externos de métricas configurados.',
  '/cluster/metrics/export': 'Exportação das métricas atuais do cluster.',
  '/cluster/mapping/pci': 'Mapeamentos PCI.',
  '/cluster/mapping/usb': 'Mapeamentos USB.',
  '/cluster/mapping/dir': 'Mapeamentos de diretórios.',
  '/cluster/config/nodes': 'Nodes configurados no cluster.',
  '/cluster/config/totem': 'Configuração corosync/totem.',
  '/cluster/config/join': 'Informações para join no cluster.',
  '/cluster/config/apiversion': 'Versão da API de cluster config.',
  '/cluster/sdn/zones': 'Zonas SDN.',
  '/cluster/sdn/vnets': 'VNets SDN.',
  '/cluster/sdn/subnets': 'Subnets SDN.',
  '/cluster/ceph/status': 'Status Ceph cluster-wide.',
  '/cluster/jobs': 'Jobs do cluster.',
  '/cluster/notifications': 'Notificações do cluster.',
  '/cluster/bulk-action/guest': 'Ações disponíveis para guests.',
};

function getSectionById(sectionId) {
  return CLUSTER_SECTIONS.find((section) => section.id === sectionId) || null;
}

function getEndpointLabel(endpoint) {
  return ENDPOINT_LABELS[endpoint.path] || endpoint.name?.replace(/_/g, ' ') || endpoint.path;
}

function getEndpointHelp(endpoint) {
  return ENDPOINT_HELP[endpoint.path] || 'Dados retornados pela API.';
}

function isNodeLinkableRow(endpointPath, header) {
  if (endpointPath !== '/cluster/config/nodes') return false;
  return ['name', 'node', 'node_name'].includes(header);
}

function isScalar(value) {
  return value === null || ['string', 'number', 'boolean'].includes(typeof value);
}

function prettifyKey(key) {
  return key
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase());
}

function formatScalar(value) {
  if (value === null || value === undefined) return '-';
  if (typeof value === 'boolean') return value ? 'Sim' : 'Não';
  if (typeof value === 'number') return String(value);
  return String(value);
}

function formatBytes(bytes) {
  if (bytes === null || bytes === undefined) return '-';
  if (typeof bytes !== 'number') return formatScalar(bytes);
  if (bytes === 0) return '0 B';
  const gb = bytes / (1024 * 1024 * 1024);
  return `${gb.toFixed(1)} GB`;
}

function formatUptime(seconds) {
  if (seconds === null || seconds === undefined) return '-';
  if (typeof seconds !== 'number') return formatScalar(seconds);
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  return `${days}d ${hours}h`;
}

function formatCellValue(value) {
  if (value === null || value === undefined) return '-';
  if (typeof value === 'boolean') return value ? 'Sim' : 'Não';
  if (typeof value === 'number') return formatScalar(value);
  if (typeof value === 'string') return value;
  if (Array.isArray(value)) return `${value.length} item(ns)`;
  return 'Objeto';
}

function getTableHeaders(rows) {
  const headers = [];
  rows.forEach((row) => {
    Object.keys(row).forEach((key) => {
      if (!headers.includes(key)) headers.push(key);
    });
  });
  return headers.slice(0, 8);
}

function renderTableFromRows(rows, emptyMessage, options = {}) {
  if (!rows || rows.length === 0) {
    return (
      <div className="empty-state">
        <div className="empty-state-icon"><FileText size={28} /></div>
        <h3 className="empty-state-title">{emptyMessage}</h3>
      </div>
    );
  }

  const headers = getTableHeaders(rows);

  return (
    <div className="table-responsive">
      <table className="table">
        <thead>
          <tr>
            {headers.map((header) => (
              <th key={header}>{prettifyKey(header)}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, idx) => (
            <tr key={idx}>
              {headers.map((header) => (
                <td key={header}>
                  {isNodeLinkableRow(options.endpointPath, header) && typeof row[header] === 'string' ? (
                    <Link to={`/nodes/${getNodeRouteKey({ node_name: row[header] })}`} className="cluster-node-link">
                      {formatCellValue(row[header])}
                    </Link>
                  ) : (
                    formatCellValue(row[header])
                  )}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function renderArrayPayload(items, title = 'Itens', options = {}) {
  if (items.length === 0) {
    return (
      <div className="empty-state">
        <div className="empty-state-icon"><FileText size={28} /></div>
        <h3 className="empty-state-title">Nenhum item encontrado</h3>
      </div>
    );
  }

  if (items.every((item) => item && typeof item === 'object' && !Array.isArray(item))) {
    return (
      <div className="table-container">
        <div className="table-header">
          <h3 className="table-title">{title}</h3>
          <span className="badge badge-info">{items.length} itens</span>
        </div>
        {renderTableFromRows(items, 'Nenhum registro encontrado', options)}
      </div>
    );
  }

  const rows = items.map((value, index) => ({ index: index + 1, value: formatScalar(value) }));

  return (
    <div className="table-container">
      <div className="table-header">
        <h3 className="table-title">{title}</h3>
        <span className="badge badge-info">{items.length} itens</span>
      </div>
      {renderTableFromRows(rows, 'Nenhum registro encontrado', options)}
    </div>
  );
}

function renderObjectPayload(objectValue, title = 'Dados', options = {}) {
  const scalarEntries = Object.entries(objectValue).filter(([, value]) => isScalar(value));
  const nestedEntries = Object.entries(objectValue).filter(([, value]) => !isScalar(value));

  return (
    <div className="cluster-object-block">
      {scalarEntries.length > 0 && (
        <div className="table-container">
          <div className="table-header">
            <h3 className="table-title">{title}</h3>
            <span className="badge badge-info">{scalarEntries.length} campos</span>
          </div>
          <div className="table-responsive">
            <table className="table">
              <tbody>
                {scalarEntries.map(([key, value]) => (
                  <tr key={key}>
                    <td className="cluster-key-cell">{prettifyKey(key)}</td>
                    <td>
                      {isNodeLinkableRow(options.endpointPath, key) && typeof value === 'string' ? (
                        <Link to={`/nodes/${getNodeRouteKey({ node_name: value })}`} className="cluster-node-link">
                          {formatScalar(value)}
                        </Link>
                      ) : (
                        formatScalar(value)
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {nestedEntries.map(([key, value]) => (
        <div className="table-container" key={key}>
          <div className="table-header">
            <h3 className="table-title">{prettifyKey(key)}</h3>
            {Array.isArray(value) ? (
              <span className="badge badge-info">{value.length} itens</span>
            ) : (
              <span className="badge badge-info">objeto</span>
            )}
          </div>
          <div className="tab-content cluster-nested-content">
            {renderPayload(value, prettifyKey(key), options)}
          </div>
        </div>
      ))}
    </div>
  );
}

function renderPayload(payload, title = 'Dados', options = {}) {
  if (payload === null || payload === undefined) {
    return (
      <div className="empty-state">
        <div className="empty-state-icon"><Inbox size={28} /></div>
        <h3 className="empty-state-title">Sem dados</h3>
      </div>
    );
  }

  if (Array.isArray(payload)) {
    return renderArrayPayload(payload, title, options);
  }

  if (typeof payload === 'object') {
    return renderObjectPayload(payload, title, options);
  }

  return (
    <div className="table-container">
      <div className="table-header">
        <h3 className="table-title">{title}</h3>
      </div>
      <div className="cluster-scalar-value">
        <strong>{formatScalar(payload)}</strong>
      </div>
    </div>
  );
}

function ClusterPage() {
  const toast = useToast();
  const { connectionKey, section } = useParams();
  const navigate = useNavigate();
  const [cluster, setCluster] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  const [endpointLoading, setEndpointLoading] = useState(false);
  const [activeEndpointName, setActiveEndpointName] = useState(null);
  const [endpointResults, setEndpointResults] = useState({});
  const [clusterNodes, setClusterNodes] = useState([]);

  useEffect(() => {
    loadCluster();
  }, [connectionKey]);

  useEffect(() => {
    setActiveEndpointName(null);
  }, [section]);

  const loadCluster = async () => {
    try {
      setLoading(true);
      setError('');
      const connections = await proxmoxService.getConnections();
      const resolvedConnection = resolveConnectionByKey(connections, connectionKey);

      if (!resolvedConnection) {
        throw new Error('Conexão não encontrada');
      }

      const routeKey = getConnectionRouteKey(resolvedConnection);
      if (routeKey && routeKey !== connectionKey) {
        navigate(`/connections/${routeKey}/cluster${section ? `/${section}` : ''}`, { replace: true });
        return;
      }

      const [catalogData, nodesData] = await Promise.all([
        proxmoxService.getClusterCatalog(resolvedConnection.id),
        proxmoxService.getNodes(resolvedConnection.id).catch((err) => { notifyLoadError(toast, 'os nós do cluster', err); return []; }),
      ]);

      setCluster(catalogData);
      setClusterNodes(Array.isArray(nodesData) ? nodesData : []);
    } catch (err) {
      setError(err.message || 'Falha ao carregar cluster');
    } finally {
      setLoading(false);
    }
  };

  const loadEndpoint = async (endpoint, options = {}) => {
    if (!cluster?.connection?.id || !endpoint?.name) return;

    setActiveEndpointName(endpoint.name);

    if (!options.force && endpointResults[endpoint.name]) {
      return;
    }

    try {
      setEndpointLoading(true);
      setError('');
      const data = await proxmoxService.getClusterEndpoint(cluster.connection.id, endpoint.name);
      setEndpointResults((current) => ({
        ...current,
        [endpoint.name]: data.endpoint,
      }));
    } catch (err) {
      setEndpointResults((current) => ({
        ...current,
        [endpoint.name]: {
          name: endpoint.name,
          path: endpoint.path,
          params: endpoint.params,
          error: err.message || 'Falha ao carregar endpoint',
        },
      }));
    } finally {
      setEndpointLoading(false);
    }
  };

  const handleRefresh = async () => {
    try {
      setRefreshing(true);
      const selectedEndpoint = endpoints.find((endpoint) => endpoint.name === activeEndpointName);
      if (selectedEndpoint) {
        await loadEndpoint(selectedEndpoint, { force: true });
      } else {
        await loadCluster();
      }
    } finally {
      setRefreshing(false);
    }
  };

  const endpoints = cluster?.endpoints || [];
  const generatedAt = cluster?.generated_at ? new Date(cluster.generated_at).toLocaleString('pt-BR') : '-';

  const sections = useMemo(() => {
    return CLUSTER_SECTIONS.map((group) => {
      const groupEndpoints = endpoints.filter((endpoint) => group.match(endpoint));

      return {
        ...group,
        endpoints: groupEndpoints,
        total: groupEndpoints.length,
      };
    });
  }, [endpoints]);

  const activeSection = section ? getSectionById(section) : null;
  const activeGroup = activeSection ? sections.find((item) => item.id === activeSection.id) || null : null;
  const activeGroupEndpoints = activeGroup?.endpoints || [];
  const activeEndpointMeta = activeGroupEndpoints.find((endpoint) => endpoint.name === activeEndpointName) || null;
  const activeEndpoint = activeEndpointName ? endpointResults[activeEndpointName] || activeEndpointMeta : null;
  const summaryStats = useMemo(
    () => [
      { label: 'Endpoints', value: endpoints.length, hint: 'disponíveis' },
      { label: 'Seções', value: sections.length, hint: 'grupos' },
      { label: 'Carregados', value: Object.keys(endpointResults).length, hint: 'sob demanda' },
    ],
    [endpoints.length, endpointResults, sections.length],
  );

  if (loading) {
    return (
      <div className="page">
        <div className="loading">
          <div className="spinner"></div>
        </div>
      </div>
    );
  }

  if (!cluster) {
    return (
      <div className="page">
        <div className="error-message">{error || 'Cluster não encontrado'}</div>
        <Link to="/connections" className="btn btn-secondary mt-3">
          <ArrowLeft size={16} />
          Voltar
        </Link>
      </div>
    );
  }

  return (
    <div className="page cluster-page">
      <section className="cluster-hero">
        <div className="cluster-hero-copy">
          <div className="cluster-eyebrow">
            <Layers3 size={14} />
            Cluster
          </div>
          <h1 className="page-title cluster-title">{cluster.connection?.name || 'Cluster'}</h1>
          <p className="page-description cluster-description">{cluster.connection?.api_url}</p>

          <div className="cluster-breadcrumb">
            <Link to={`/connections/${connectionKey}`}>Conexão</Link>
            <span>/</span>
            <span>Cluster</span>
            {activeSection && (
              <>
                <span>/</span>
                <span>{activeSection.label}</span>
              </>
            )}
          </div>

          <div className="cluster-node-chip-list cluster-node-chip-list-hero">
            {clusterNodes.length > 0 ? (
              clusterNodes.map((node) => (
                <Link
                  key={node.id}
                  to={`/nodes/${getNodeRouteKey(node)}`}
                  className="cluster-node-chip"
                >
                  {node.node_name}
                </Link>
              ))
            ) : (
              <span className="cluster-node-chip muted">Nenhum nó sincronizado</span>
            )}
          </div>
        </div>

        <div className="cluster-hero-actions">
          <div className="cluster-hero-note">
            <Clock3 size={16} />
            Atualizado em {generatedAt}
          </div>
          <div className="cluster-actions">
            <Link to={`/connections/${connectionKey}`} className="btn btn-secondary">
              <ArrowLeft size={16} />
              Voltar
            </Link>
            <button onClick={handleRefresh} className="btn btn-primary" disabled={refreshing}>
              <RefreshCw size={16} className={refreshing ? 'spinning' : ''} />
              Atualizar
            </button>
          </div>
        </div>
      </section>

      {error && (
        <div className="alert alert-error">
          <Shield size={18} />
          <span>{error}</span>
          <button onClick={() => setError('')} className="alert-close">
            ×
          </button>
        </div>
      )}

      <section className="cluster-stats">
        {summaryStats.map((stat) => (
          <article key={stat.label} className="cluster-stat-card">
            <span className="cluster-stat-label">{stat.label}</span>
            <strong className="cluster-stat-value">{stat.value}</strong>
            <span className="cluster-stat-hint">{stat.hint}</span>
          </article>
        ))}
      </section>

      {!activeSection ? (
        <section className="cluster-section-grid">
          {sections.map((group) => (
            <Link
              key={group.id}
              to={`/connections/${connectionKey}/cluster/${group.id}`}
              className="cluster-section-card"
            >
              <div>
                <h2>{group.label}</h2>
                <p>{group.description}</p>
              </div>
              <span className="cluster-section-count">{group.total} endpoints</span>
            </Link>
          ))}
        </section>
      ) : activeGroup ? (
        <section className="cluster-section-page">
          <div className="cluster-section-header">
            <div>
              <Link to={`/connections/${connectionKey}/cluster`} className="cluster-back-link">
                <ArrowLeft size={14} />
                Visão geral
              </Link>
              <h2 className="cluster-section-title">{SECTION_TITLES[activeGroup.id] || activeGroup.label}</h2>
              <p className="cluster-section-description">{activeGroup.description}</p>
            </div>
            <div className="cluster-section-meta">
              <span className="cluster-section-chip">
                <Layers3 size={14} />
                {activeGroup.total} endpoints
              </span>
              <span className="cluster-section-chip">
                <Clock3 size={14} />
                sob demanda
              </span>
            </div>
          </div>

          {activeGroupEndpoints.length > 0 ? (
            <div className="cluster-endpoint-layout">
              <aside className="cluster-endpoint-list">
                {activeGroupEndpoints.map((endpoint) => (
                  <button
                    key={endpoint.name}
                    className={`cluster-endpoint-button ${activeEndpointName === endpoint.name ? 'active' : ''}`}
                    onClick={() => loadEndpoint(endpoint)}
                  >
                    <span>{getEndpointLabel(endpoint)}</span>
                    <small>{endpoint.path}</small>
                  </button>
                ))}
              </aside>

              <div className="cluster-endpoint-panel">
                {!activeEndpoint ? (
                  <div className="empty-state cluster-endpoint-placeholder">
                    <Layers3 size={42} className="empty-state-icon" />
                    <h3 className="empty-state-title">Selecione um endpoint</h3>
                    <p className="empty-state-text">Os dados do Proxmox serão carregados somente depois do clique.</p>
                  </div>
                ) : (
                  <>
                    <div className="cluster-endpoint-header">
                      <div>
                        <h3 className="cluster-endpoint-title">{getEndpointLabel(activeEndpoint)}</h3>
                        <p className="cluster-endpoint-description">{getEndpointHelp(activeEndpoint)}</p>
                      </div>
                      <div className="cluster-endpoint-status">
                        {endpointLoading && activeEndpointName === activeEndpoint.name ? (
                          <span className="badge badge-info">Carregando</span>
                        ) : (
                          <span className={`badge ${activeEndpoint.error ? 'badge-warning' : activeEndpoint.data === undefined ? 'badge-info' : 'badge-success'}`}>
                            {activeEndpoint.error ? 'Erro' : activeEndpoint.data === undefined ? 'Aguardando' : 'OK'}
                          </span>
                        )}
                        <span className="cluster-endpoint-path">{activeEndpoint.path}</span>
                      </div>
                    </div>

                    {endpointLoading && activeEndpointName === activeEndpoint.name ? (
                      <div className="loading cluster-endpoint-loading">
                        <div className="spinner"></div>
                      </div>
                    ) : activeEndpoint.error ? (
                      <div className="empty-state">
                        <Shield size={48} className="empty-state-icon" />
                        <h3 className="empty-state-title">Falha ao carregar endpoint</h3>
                        <p className="empty-state-text">{activeEndpoint.error}</p>
                      </div>
                    ) : activeEndpoint.data !== undefined ? (
                      renderPayload(activeEndpoint.data, getEndpointLabel(activeEndpoint), { endpointPath: activeEndpoint.path })
                    ) : null}
                  </>
                )}
              </div>
            </div>
          ) : (
            <div className="empty-state">
              <div className="empty-state-icon"><Inbox size={28} /></div>
              <h3 className="empty-state-title">Nenhum endpoint disponível</h3>
              <p className="empty-state-text">Essa seção não retornou dados no seu Proxmox.</p>
            </div>
          )}
        </section>
      ) : (
        <div className="empty-state">
          <div className="empty-state-icon"><Inbox size={28} /></div>
          <h3 className="empty-state-title">Seção não encontrada</h3>
          <p className="empty-state-text">A opção selecionada não existe no cluster atual.</p>
        </div>
      )}
    </div>
  );
}

export default ClusterPage;
