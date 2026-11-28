import React, { Suspense, lazy, useState, useEffect, useRef } from 'react';
import { useNavigate, useParams, Link } from 'react-router-dom';
import { nodesService } from '../../nodes/services/nodesService';
import { proxmoxService } from '../services/proxmoxService';
import { getConnectionRouteKey, resolveConnectionByKey } from '../utils/connectionRoutes';
import { getNodeRouteKey, resolveNodeByKey } from '../utils/nodeRoutes';
import VMDetailsModal from '../components/VMDetailsModal';
import ContainerDetailsModal from '../components/ContainerDetailsModal';
import { resolveWebSocketUrl } from '../../../shared/services/api';
import { formatBytes, formatUptime, percent } from '../../../shared/utils/format';
import { clusterResources } from '../../panels/widgets/data';
import {
  ArrowLeft, Server, Settings, List, HardDrive, Globe, Clock, Network, Terminal,
  RefreshCw, Shield, Cpu, Usb, Scan, Monitor, MonitorPlay, Activity, AlertCircle, Zap
} from 'lucide-react';
import './NodeDetailsPage.css';
import './ClusterPage.css';
import { useConfirm, useToast } from '../../../shared/components/ui';
import { loadErrorMessage, notifyLoadError } from '../../../shared/utils/loadError';

const InfoTab = lazy(() => import('../components/tabs/InfoTab'));
const ServicesTab = lazy(() => import('../components/tabs/ServicesTab'));
const TasksTab = lazy(() => import('../components/tabs/TasksTab'));
const StorageTab = lazy(() => import('../components/tabs/StorageTab'));
const DiscoTab = lazy(() => import('../components/tabs/DiscoTab'));
const NodeSettingTab = lazy(() => import('../components/tabs/NodeSettingTab'));
const NetworkTab = lazy(() => import('../components/tabs/NetworkTab'));
const ShellTab = lazy(() => import('../components/tabs/ShellTab'));
const UpdatesTab = lazy(() => import('../components/tabs/UpdatesTab'));
const FirewallTab = lazy(() => import('../components/tabs/FirewallTab'));
const HardwareTab = lazy(() => import('../components/tabs/HardwareTab'));
const ScanTab = lazy(() => import('../components/tabs/ScanTab'));
const VMsTab = lazy(() => import('../components/tabs/VMsTab'));
const MetricsTab = lazy(() => import('../components/tabs/MetricsTab'));
const NodeOperationsTab = lazy(() => import('../components/tabs/NodeOperationsTab'));

const NODE_SECTIONS = [
  { id: 'info', label: 'Informações', description: 'Status, CPU, memória, disco, uptime e versão do nó.', icon: Server },
  { id: 'services', label: 'Serviços', description: 'Serviços systemd do host: iniciar, parar, reiniciar.', icon: Settings },
  { id: 'tasks', label: 'Tarefas', description: 'Histórico recente de tarefas executadas no nó.', icon: List },
  { id: 'storage', label: 'Armazenamento', description: 'Storages, uso e conteúdo dos volumes.', icon: HardDrive },
  { id: 'disco', label: 'Discos', description: 'Dispositivos físicos, saúde, serial e uso.', icon: HardDrive },
  { id: 'dns', label: 'DNS', description: 'Servidores DNS e domínio de busca do host.', icon: Globe },
  { id: 'time', label: 'Data e hora', description: 'Fuso horário, hora local e UTC.', icon: Clock },
  { id: 'network', label: 'Rede', description: 'Interfaces e bridges; criar, editar e aplicar.', icon: Network },
  { id: 'shell', label: 'Logs', description: 'Syslog recente do nó.', icon: Terminal },
  { id: 'updates', label: 'Atualizações', description: 'Pacotes disponíveis e repositórios APT.', icon: RefreshCw },
  { id: 'firewall', label: 'Firewall', description: 'Regras, opções e log do firewall do nó.', icon: Shield },
  { id: 'hardware', label: 'Hardware', description: 'Dispositivos PCI e USB detectados.', icon: Cpu },
  { id: 'scan', label: 'Descoberta', description: 'Descoberta de NFS, LVM, iSCSI e ZFS.', icon: Scan },
  { id: 'vms', label: 'VMs e containers', description: 'Máquinas virtuais e containers deste nó.', icon: Monitor },
  { id: 'metrics', label: 'Métricas', description: 'RRD, journal e netstat sob demanda.', icon: Activity },
  { id: 'operations', label: 'Operações', description: 'Ações no nó, backup, Ceph, replicação e certificados.', icon: Zap },
];

function getNodeSectionById(sectionId) {
  return NODE_SECTIONS.find((item) => item.id === sectionId) || null;
}

function NodeDetailsPage() {
  const confirm = useConfirm();
  const toast = useToast();
  const { nodeKey, section } = useParams();
  const navigate = useNavigate();
  const [node, setNode] = useState(null);
  const [details, setDetails] = useState(null);
  const [connectionRouteKey, setConnectionRouteKey] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [activeTab, setActiveTab] = useState('info');
  const [metricsTimeframe, setMetricsTimeframe] = useState('hour');
  const [tasks, setTasks] = useState([]);
  const [disks, setDisks] = useState(null);
  const [repositories, setRepositories] = useState([]);
  const [versions, setVersions] = useState([]);
  const [syslog, setSyslog] = useState([]);
  const [sshAccess, setSshAccess] = useState(null);
  const [sshForm, setSshForm] = useState({
    host: '',
    port: 22,
    username: '',
    auth_type: 'password',
    password: '',
    private_key: '',
    passphrase: '',
  });
  const [sshSaving, setSshSaving] = useState(false);
  const [sshMessage, setSshMessage] = useState('');
  const [pciDevices, setPciDevices] = useState([]);
  const [usbDevices, setUsbDevices] = useState([]);
  const [scanNfs, setScanNfs] = useState([]);
  const [scanLvm, setScanLvm] = useState([]);
  const [scanIscsi, setScanIscsi] = useState([]);
  const [scanZfs, setScanZfs] = useState([]);
  const [rrddata, setRrddata] = useState([]);
  const [journal, setJournal] = useState([]);
  const [netstat, setNetstat] = useState([]);
  const [qemuVMs, setQemuVMs] = useState([]);
  const [lxcContainers, setLxcContainers] = useState([]);
  const [tabLoading, setTabLoading] = useState(false);
  const [tabError, setTabError] = useState('');
  const [selectedVM, setSelectedVM] = useState(null);
  const [selectedCT, setSelectedCT] = useState(null);
  const [guestCounts, setGuestCounts] = useState(null);
  const id = node?.id || '';
  const nodeConnectionId = node?.proxmox_connection_id;
  const nodeName = node?.node_name;

  // Running / total guests on this node, from the cached /cluster/resources.
  useEffect(() => {
    if (!nodeConnectionId || !nodeName) return undefined;
    let cancelled = false;
    clusterResources(nodeConnectionId)
      .then((res) => {
        if (cancelled || !Array.isArray(res)) return;
        const guests = res.filter((r) => (r.type === 'qemu' || r.type === 'lxc') && r.node === nodeName && !r.template);
        setGuestCounts({ running: guests.filter((g) => g.status === 'running').length, total: guests.length });
      })
      .catch((err) => notifyLoadError(toast, 'a contagem de convidados do nó', err));
    return () => {
      cancelled = true;
    };
  }, [nodeConnectionId, nodeName]);
  const loadedNodeKeyRef = useRef(null);
  const loadedSectionRef = useRef(null);

  useEffect(() => {
    if (loadedNodeKeyRef.current === nodeKey) return;
    loadedNodeKeyRef.current = nodeKey;
    loadNode();
  }, [nodeKey]);

  useEffect(() => {
    if (!id || section) return;

    let cancelled = false;

    const pollMetrics = async () => {
      try {
        const data = await nodesService.getNodeMetrics();
        const fresh = Array.isArray(data) ? data.find((n) => n.id === id) : null;
        if (!cancelled && fresh) {
          setNode((current) => (current ? { ...current, ...fresh } : fresh));
        }
      } catch (err) {
        // The poll retries; meanwhile the numbers on screen are no longer live.
        if (!cancelled) setNode((current) => (current ? { ...current, metrics_stale: true } : current));
      }
    };

    pollMetrics();
    const interval = setInterval(pollMetrics, 5000);

    return () => {
      cancelled = true;
      clearInterval(interval);
    };
  }, [id, section]);

  useEffect(() => {
    if (!id) return;

    if (!section) {
      setActiveTab('info');
      loadedSectionRef.current = null;
      return;
    }

    if (section === 'ssh') {
      setActiveTab('info');
      return;
    }

    const targetSection = getNodeSectionById(section);
    if (!targetSection) {
      setError('Seção não encontrada');
      return;
    }

    setActiveTab(targetSection.id);

    if (loadedSectionRef.current === targetSection.id) return;
    loadedSectionRef.current = targetSection.id;

    if (targetSection.id === 'info' && !details) {
      loadNodeDetails();
    }
    loadTabData(targetSection.id);
  }, [id, section]);

  const loadNode = async () => {
    try {
      setLoading(true);
      const [nodesData, connectionsData] = await Promise.all([
        nodesService.getAllNodes(),
        proxmoxService.getConnections(),
      ]);

      const resolvedNode = resolveNodeByKey(nodesData, nodeKey);
      if (!resolvedNode) {
        throw new Error('Nó não encontrado');
      }

      const routeKey = getNodeRouteKey(resolvedNode);
      if (routeKey && routeKey !== nodeKey) {
        navigate(`/nodes/${routeKey}${section ? `/${section}` : ''}`, { replace: true });
        return;
      }

      setNode(resolvedNode);

      const resolvedConnection = resolveConnectionByKey(connectionsData, resolvedNode?.proxmox_connection_id);
      setConnectionRouteKey(resolvedConnection ? getConnectionRouteKey(resolvedConnection) : '');

      setError('');
    } catch (err) {
      setError(err.message || 'Erro ao carregar detalhes do nó');
    } finally {
      setLoading(false);
    }
  };

  const loadNodeDetails = async () => {
    try {
      const [detailsData, sshData] = await Promise.all([
        nodesService.getNodeDetails(id),
        nodesService.getNodeSSHAccess(id),
      ]);

      setDetails(detailsData);
      setSshAccess(sshData || null);
      setSshForm({
        host: sshData?.host || '',
        port: sshData?.port || 22,
        username: sshData?.username || '',
        auth_type: sshData?.auth_type || 'password',
        password: '',
        private_key: '',
        passphrase: '',
      });
      setSshMessage('');
    } catch (err) {
      setError(loadErrorMessage('os detalhes do nó', err));
    }
  };

  const loadTabData = async (tab, options = {}) => {
    const force = options.force === true;
    setTabError('');

    if (tab === 'tasks' && (force || tasks.length === 0)) {
      setTabLoading(true);
      try {
        const data = await nodesService.getNodeTasks(id);
        setTasks(data || []);
      } catch (err) {
        setTabError(loadErrorMessage('as tarefas', err));
      } finally {
        setTabLoading(false);
      }
    }
    if (tab === 'disco' && (force || !disks)) {
      setTabLoading(true);
      try {
        const data = await nodesService.getNodeDisks(id);
        setDisks(data);
      } catch (err) {
        setTabError(loadErrorMessage('os discos', err));
      } finally {
        setTabLoading(false);
      }
    }
    if (tab === 'updates' && (force || repositories.length === 0)) {
      setTabLoading(true);
      try {
        const [reposData, versionsData] = await Promise.all([
          nodesService.getNodeAptRepositories(id),
          nodesService.getNodeAptVersions(id)
        ]);
        setRepositories(reposData || []);
        setVersions(versionsData || []);
      } catch (err) {
        setTabError(loadErrorMessage('as atualizações', err));
      } finally {
        setTabLoading(false);
      }
    }
    if (tab === 'shell' && (force || syslog.length === 0)) {
      setTabLoading(true);
      try {
        const data = await nodesService.getNodeSyslog(id, 100);
        setSyslog(data || []);
      } catch (err) {
        setTabError(loadErrorMessage('o syslog', err));
      } finally {
        setTabLoading(false);
      }
    }
    if (tab === 'hardware' && (force || pciDevices.length === 0)) {
      setTabLoading(true);
      try {
        const [pciData, usbData] = await Promise.all([
          nodesService.getNodeHardwarePCI(id),
          nodesService.getNodeHardwareUSB(id)
        ]);
        setPciDevices(pciData || []);
        setUsbDevices(usbData || []);
      } catch (err) {
        setTabError(loadErrorMessage('o hardware', err));
      } finally {
        setTabLoading(false);
      }
    }
    if (tab === 'scan' && (force || scanNfs.length === 0)) {
      setTabLoading(true);
      try {
        const [nfsData, lvmData, iscsiData, zfsData] = await Promise.all([
          nodesService.getNodeScanNFS(id),
          nodesService.getNodeScanLVM(id),
          nodesService.getNodeScanISCSI(id),
          nodesService.getNodeScanZFS(id)
        ]);
        setScanNfs(nfsData || []);
        setScanLvm(lvmData || []);
        setScanIscsi(iscsiData || []);
        setScanZfs(zfsData || []);
      } catch (err) {
        setTabError(loadErrorMessage('a varredura de storage', err));
      } finally {
        setTabLoading(false);
      }
    }
    if (tab === 'metrics' && (force || rrddata.length === 0)) {
      setTabLoading(true);
      try {
        const [rrdData, journalData, netstatData] = await Promise.all([
          nodesService.getNodeRRDData(id, metricsTimeframe),
          nodesService.getNodeJournal(id, 100),
          nodesService.getNodeNetstat(id)
        ]);
        setRrddata(rrdData || []);
        setJournal(journalData || []);
        setNetstat(netstatData || []);
      } catch (err) {
        setTabError(loadErrorMessage('as métricas', err));
      } finally {
        setTabLoading(false);
      }
    }
    if (tab === 'vms' && (force || qemuVMs.length === 0)) {
      setTabLoading(true);
      try {
        const [qemuData, lxcData] = await Promise.all([
          nodesService.getNodeQemu(id),
          nodesService.getNodeLXC(id)
        ]);
        setQemuVMs(qemuData || []);
        setLxcContainers(lxcData || []);
      } catch (err) {
        setTabError(loadErrorMessage('as VMs e containers', err));
      } finally {
        setTabLoading(false);
      }
    }
  };

  const openVmConsole = async (vm) => {
    const vmid = vm?.vmid || vm?.id;
    if (!id || !vmid) {
      return;
    }

    const viewerTab = window.open('about:blank', '_blank');
    if (viewerTab) {
      viewerTab.opener = null;
    }

    try {
      const session = await nodesService.createNodeQemuVncSession(id, vmid);
      if (!session?.websocket_path) {
        throw new Error('Sessão VNC indisponível');
      }

      const viewerParams = new URLSearchParams();
      if (session.ticket) viewerParams.set('ticket', session.ticket);
      if (session.username) viewerParams.set('username', session.username);
      if (session.password) viewerParams.set('password', session.password);

      const viewerUrl = `/vnc-viewer.html?ws=${encodeURIComponent(resolveWebSocketUrl(session.websocket_path))}${
        viewerParams.size ? `#${viewerParams.toString()}` : ''
      }`;
      if (viewerTab) {
        viewerTab.location.href = viewerUrl;
      } else {
        window.open(viewerUrl, '_blank');
      }
    } catch (err) {
      console.error('Failed to open VM VNC console:', err);
      if (viewerTab) {
        viewerTab.close();
      }
      toast.error(err.message || 'Falha ao abrir o console VNC');
    }
  };

  const handleRefresh = async () => {
    if (section) {
      await loadTabData(section, { force: true });
      return;
    }

    await loadNode();
  };

  const handleSaveSSHAccess = async () => {
    try {
      setSshSaving(true);
      setSshMessage('');
      const payload = {
        host: sshForm.host,
        port: Number(sshForm.port) || 22,
        username: sshForm.username,
        auth_type: sshForm.auth_type,
        password: sshForm.password,
        private_key: sshForm.private_key,
        passphrase: sshForm.passphrase,
      };
      const data = await nodesService.updateNodeSSHAccess(id, payload);
      setSshAccess(data);
      setSshForm({
        host: data?.host || '',
        port: data?.port || 22,
        username: data?.username || '',
        auth_type: data?.auth_type || 'password',
        password: '',
        private_key: '',
        passphrase: '',
      });
      setSshMessage('Credenciais SSH salvas com sucesso.');
    } catch (err) {
      setSshMessage(err.message || 'Falha ao salvar credenciais SSH');
    } finally {
      setSshSaving(false);
    }
  };

  const handleDeleteSSHAccess = async () => {
    if (!(await confirm({ title: 'Remover credenciais SSH', message: 'O terminal deste nó deixa de funcionar até novas credenciais serem salvas.', confirmLabel: 'Remover', danger: true }))) {
      return;
    }

    try {
      setSshSaving(true);
      setSshMessage('');
      await nodesService.deleteNodeSSHAccess(id);
      setSshAccess(null);
      setSshForm({
        host: '',
        port: 22,
        username: '',
        auth_type: 'password',
        password: '',
        private_key: '',
        passphrase: '',
      });
      setSshMessage('Credenciais SSH removidas.');
    } catch (err) {
      setSshMessage(err.message || 'Falha ao remover credenciais SSH');
    } finally {
      setSshSaving(false);
    }
  };

  const renderSectionContent = (tab) => {
    // A tab whose read failed says so (with a retry) instead of looking empty.
    const wrap = (node) => (
      <Suspense fallback={<div className="loading"><div className="spinner"></div></div>}>
        {tabError && (
          <div className="error-message" role="alert">
            {tabError}{' '}
            <button type="button" className="btn btn-secondary btn-sm" onClick={() => loadTabData(tab, { force: true })}>
              Tentar novamente
            </button>
          </div>
        )}
        {node}
      </Suspense>
    );

    switch (tab) {
      case 'info':
        return wrap(
          <InfoTab
            node={node}
            details={details}
            sshAccess={sshAccess}
            sshSaving={sshSaving}
            sshMessage={sshMessage}
            sshForm={sshForm}
            onChangeSSHForm={setSshForm}
            onSaveSSHAccess={handleSaveSSHAccess}
            onDeleteSSHAccess={handleDeleteSSHAccess}
          />
        );
      case 'services':
        return wrap(<ServicesTab nodeId={id} connectionId={node?.proxmox_connection_id} />);
      case 'tasks':
        return wrap(<TasksTab tasks={tasks} loading={tabLoading} />);
      case 'storage':
        return wrap(<StorageTab nodeId={id} connectionId={node?.proxmox_connection_id} />);
      case 'disco':
        return wrap(<DiscoTab disks={disks} loading={tabLoading} nodeId={id} />);
      case 'dns':
        return wrap(<NodeSettingTab kind="dns" nodeId={id} connectionId={node?.proxmox_connection_id} />);
      case 'time':
        return wrap(<NodeSettingTab kind="time" nodeId={id} connectionId={node?.proxmox_connection_id} />);
      case 'network':
        return wrap(<NetworkTab nodeId={id} connectionId={node?.proxmox_connection_id} />);
      case 'shell':
        return wrap(<ShellTab syslog={syslog} loading={tabLoading} />);
      case 'updates':
        return wrap(
          <UpdatesTab
            repositories={repositories}
            versions={versions}
            loading={tabLoading}
            nodeId={id}
            connectionId={node?.proxmox_connection_id}
            onRefresh={() => loadTabData('updates', { force: true })}
          />
        );
      case 'firewall':
        return wrap(<FirewallTab nodeId={id} connectionId={node?.proxmox_connection_id} />);
      case 'hardware':
        return wrap(<HardwareTab pciDevices={pciDevices} usbDevices={usbDevices} loading={tabLoading} />);
      case 'scan':
        return wrap(<ScanTab scanNfs={scanNfs} scanLvm={scanLvm} scanIscsi={scanIscsi} scanZfs={scanZfs} loading={tabLoading} />);
      case 'vms':
        return wrap(
          <VMsTab
            qemuVMs={qemuVMs}
            lxcContainers={lxcContainers}
            loading={tabLoading}
            onSelectVM={setSelectedVM}
            onSelectContainer={setSelectedCT}
            onOpenVmConsole={openVmConsole}
            nodeId={id}
            connectionId={node?.proxmox_connection_id}
            onChanged={() => loadTabData('vms', { force: true })}
          />
        );
      case 'operations':
        return wrap(<NodeOperationsTab nodeId={id} connectionId={node?.proxmox_connection_id} nodeName={node?.node_name} />);
      case 'metrics':
        return wrap(
          <MetricsTab
            rrddata={rrddata}
            journal={journal}
            netstat={netstat}
            loading={tabLoading}
            timeframe={metricsTimeframe}
            onTimeframeChange={(tf) => {
              setMetricsTimeframe(tf);
              loadTabData('metrics', { force: true });
            }}
          />
        );
      default:
        return null;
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

  if (!node) {
    return (
      <div className="page">
        <div className="error-message">Nó não encontrado</div>
        <Link to="/connections" className="btn btn-secondary mt-3">
          Voltar
        </Link>
      </div>
    );
  }

  const activeSectionMeta = section && section !== 'ssh' ? getNodeSectionById(section) : null;
  const nodeRouteKey = getNodeRouteKey(node);
  const isSshAlias = section === 'ssh';
  const showOverview = !section || isSshAlias;
  const cpuPercent = node.cpu_usage ? (node.cpu_usage * 100).toFixed(1) : '0';
  const memoryPercent = (node.memory_used && node.memory_total)
    ? (node.memory_used / node.memory_total * 100).toFixed(1)
    : '0';
  const diskPercent = (node.disk_used && node.disk_total)
    ? (node.disk_used / node.disk_total * 100).toFixed(1)
    : '0';
  const backPath = connectionRouteKey ? `/connections/${connectionRouteKey}/cluster` : '/nodes';
  const loadText = Array.isArray(node.loadavg) && node.loadavg.length
    ? node.loadavg.map((v) => Number(v).toFixed(2)).join(' · ')
    : '-';
  const swapPercent = node.swap_total ? percent(node.swap_used, node.swap_total).toFixed(1) : null;
  const iowaitPercent = node.iowait !== undefined && node.iowait !== null ? (Number(node.iowait) * 100).toFixed(1) : null;
  const summaryStats = [
    { label: 'CPU', value: `${cpuPercent}%`, hint: iowaitPercent !== null ? `IO wait ${iowaitPercent}%` : 'uso atual' },
    { label: 'Load average', value: loadText, hint: '1 · 5 · 15 min' },
    { label: 'Memória', value: `${memoryPercent}%`, hint: node.memory_total ? `${formatBytes(node.memory_used)} / ${formatBytes(node.memory_total)}` : '-' },
    { label: 'Swap', value: swapPercent !== null ? `${swapPercent}%` : '-', hint: node.swap_total ? `${formatBytes(node.swap_used)} / ${formatBytes(node.swap_total)}` : 'sem swap' },
    { label: 'Disco', value: `${diskPercent}%`, hint: node.disk_total ? `${formatBytes(node.disk_used)} / ${formatBytes(node.disk_total)}` : '-' },
    { label: 'Convidados', value: guestCounts ? `${guestCounts.running}/${guestCounts.total}` : '-', hint: 'ligados / total' },
    { label: 'Uptime', value: formatUptime(node.uptime_seconds), hint: node.status || 'unknown' },
  ];

  return (
    <div className="page cluster-page node-details-page">
      <section className="cluster-hero node-details-hero">
        <div className="cluster-hero-copy">
          <div className="cluster-eyebrow">
            <Server size={14} />
            Node
          </div>
          <h1 className="page-title cluster-title">{node.node_name}</h1>
          <p className="page-description cluster-description">{node.pve_version || 'Versão PVE não informada'}</p>

          <div className="cluster-breadcrumb">
            <Link to="/nodes">Nodes</Link>
            <span>/</span>
            <span>{node.node_name}</span>
            {activeSectionMeta && (
              <>
                <span>/</span>
                <span>{activeSectionMeta.label}</span>
              </>
            )}
          </div>

          <div className="cluster-node-chip-list cluster-node-chip-list-hero">
            <span className={`cluster-node-chip node-status-chip ${node.status === 'online' ? 'success' : 'muted'}`}>
              {node.status || 'unknown'}
            </span>
            {node.metrics_stale && (
              <span className="cluster-node-chip muted" title="O Proxmox não respondeu; estes são os últimos valores salvos, não os atuais.">
                métricas desatualizadas
              </span>
            )}
            <span className="cluster-node-chip muted">{cpuPercent}% CPU</span>
            <span className="cluster-node-chip muted">{memoryPercent}% memória</span>
            <span className="cluster-node-chip muted">{diskPercent}% disco</span>
            {loadText !== '-' && <span className="cluster-node-chip muted">load {loadText}</span>}
            {swapPercent !== null && <span className="cluster-node-chip muted">{swapPercent}% swap</span>}
            {guestCounts && <span className="cluster-node-chip muted">{guestCounts.running}/{guestCounts.total} convidados ligados</span>}
          </div>
        </div>

        <div className="cluster-hero-actions">
          <div className="cluster-hero-note">
            <Clock size={16} />
            {formatUptime(node.uptime_seconds)}
          </div>
          <div className="cluster-actions">
            <Link to={backPath} className="btn btn-secondary">
              <ArrowLeft size={16} />
              Voltar
            </Link>
            <button onClick={handleRefresh} className="btn btn-primary" disabled={tabLoading || loading}>
              <RefreshCw size={16} className={tabLoading ? 'spinning' : ''} />
              Atualizar
            </button>
          </div>
        </div>
      </section>

      {error && (
        <div className="alert alert-error">
          <AlertCircle size={18} />
          <span>{error}</span>
        </div>
      )}

      <section className="cluster-stats node-summary-stats">
        {summaryStats.map((stat) => (
          <article key={stat.label} className="cluster-stat-card">
            <span className="cluster-stat-label">{stat.label}</span>
            <strong className="cluster-stat-value">{stat.value}</strong>
            <span className="cluster-stat-hint">{stat.hint}</span>
          </article>
        ))}
      </section>

      {showOverview ? (
        <section className="cluster-section-grid node-section-grid">
          {NODE_SECTIONS.map((item) => {
            const Icon = item.icon;
            return (
              <Link
                key={item.id}
                to={`/nodes/${nodeRouteKey}/${item.id}`}
                className="cluster-section-card node-section-card"
              >
                <div>
                  <div className="node-section-card-icon">
                    <Icon size={18} />
                  </div>
                  <h2>{item.label}</h2>
                  <p>{item.description}</p>
                </div>
                <span className="cluster-section-count">abrir</span>
              </Link>
            );
          })}
        </section>
      ) : activeSectionMeta ? (
        <section className="cluster-section-page">
          <div className="cluster-section-header">
            <div>
              <Link to={`/nodes/${nodeRouteKey}`} className="cluster-back-link">
                <ArrowLeft size={14} />
                Visão geral
              </Link>
              <h2 className="cluster-section-title">{activeSectionMeta.label}</h2>
              <p className="cluster-section-description">{activeSectionMeta.description}</p>
            </div>
            <div className="cluster-section-meta">
              <span className="cluster-section-chip">
                <Server size={14} />
                {node.node_name}
              </span>
              <span className="cluster-section-chip">
                <Clock size={14} />
                sob demanda
              </span>
            </div>
          </div>

          <div className="cluster-endpoint-layout">
            <aside className="cluster-endpoint-list">
              {NODE_SECTIONS.map((item) => {
                const Icon = item.icon;
                return (
                  <Link
                    key={item.id}
                    to={`/nodes/${nodeRouteKey}/${item.id}`}
                    className={`cluster-endpoint-button node-section-link ${activeTab === item.id ? 'active' : ''}`}
                  >
                    <span>
                      <Icon size={14} />
                      {item.label}
                    </span>
                    <small>{item.description}</small>
                  </Link>
                );
              })}
            </aside>

            <div className="cluster-endpoint-panel">
              <div className="cluster-endpoint-header">
                <div>
                  <h3 className="cluster-endpoint-title">{activeSectionMeta.label}</h3>
                  <p className="cluster-endpoint-description">{activeSectionMeta.description}</p>
                </div>
                <div className="cluster-endpoint-status">
                  {tabLoading ? (
                    <span className="badge badge-info">Carregando</span>
                  ) : (
                    <span className="badge badge-success">OK</span>
                  )}
                  <span className="cluster-endpoint-path">/nodes/{node.node_name}/{activeSectionMeta.id}</span>
                </div>
              </div>

              {renderSectionContent(activeSectionMeta.id)}
            </div>
          </div>
        </section>
      ) : (
        <div className="empty-state">
          <AlertCircle size={48} className="empty-state-icon" />
          <h3 className="empty-state-title">Seção não encontrada</h3>
        </div>
      )}

      {selectedVM && (
        <VMDetailsModal
          nodeId={id}
          vmid={selectedVM.vmid}
          name={selectedVM.name}
          status={selectedVM.status}
          connectionId={node?.proxmox_connection_id}
          onChanged={() => loadTabData('vms', { force: true })}
          onClose={() => setSelectedVM(null)}
        />
      )}

      {selectedCT && (
        <ContainerDetailsModal
          nodeId={id}
          connectionId={node?.proxmox_connection_id}
          vmid={selectedCT.vmid}
          name={selectedCT.name}
          status={selectedCT.status}
          onChanged={() => loadTabData('vms', { force: true })}
          onClose={() => setSelectedCT(null)}
        />
      )}
    </div>
  );
}

export default NodeDetailsPage;
