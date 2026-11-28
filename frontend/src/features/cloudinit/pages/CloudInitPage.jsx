import React, { useEffect, useMemo, useState } from 'react';
import { AlertCircle, CheckCircle, Check, ChevronDown, Clock3, FileCode2, HardDrive, KeyRound, Plus, Server, Square, Sparkles, Trash2, Play, UserPlus, Users, X } from 'lucide-react';
import AstronomicanIcon from '../../../shared/components/AstronomicanIcon';
import { useAuth } from '../../auth/context/AuthContext';
import { cloudinitService } from '../services/cloudinitService';
import { nodesService } from '../../nodes/services/nodesService';
import { proxmoxService } from '../../proxmox/services/proxmoxService';
import './CloudInitPage.css';
import { useConfirm, useToast } from '../../../shared/components/ui';
import { Modal } from '../../../shared/components/ui';
import ExecutorBadge from '../components/ExecutorBadge';

const emptyImageForm = {
  name: '',
  os_type: 'ubuntu',
  os_version: '',
  node_id: '',
  source_storage_id: '',
  source_volume_id: '',
  default_username: 'ubuntu',
  checksum_sha256: '',
};

const emptyUserForm = {
  name: '',
  username: '',
  ssh_keys: '',
  is_default: false,
};

const emptyDeploymentForm = {
  name: '',
  vmid: '',
  node_id: '',
  source_storage_id: '',
  source_volume_id: '',
  target_storage_id: '',
  bridge: 'vmbr0',
  resource_pool: '',
  user_ids: [],
  cpu_cores: 2,
  memory_mb: 2048,
  disk_gb: 20,
  username: 'ubuntu',
  ssh_keys: '',
  password: '',
};

const emptyTemplateForm = {
  name: '',
  node_id: '',
  source_url: '',
  download_path: '',
  checksum: '',
  target_storage_id: '',
  bridge: 'vmbr0',
  vmid: '',
  cpu_cores: 2,
  memory_mb: 2048,
};

function CloudInitPage() {
  const confirm = useConfirm();
  const toast = useToast();
  const { hasPermission } = useAuth();
  const [activeTab, setActiveTab] = useState('deployments');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const [images, setImages] = useState([]);
  const [templates, setTemplates] = useState([]);
  const [users, setUsers] = useState([]);
  const [deployments, setDeployments] = useState([]);
  const [jobs, setJobs] = useState([]);
  const [nodes, setNodes] = useState([]);
  const [connections, setConnections] = useState([]);
  const [storageCache, setStorageCache] = useState({});
  const [storageContentCache, setStorageContentCache] = useState({});
  const [networkCache, setNetworkCache] = useState({});
  const [poolCache, setPoolCache] = useState({});

  const [imageForm, setImageForm] = useState(emptyImageForm);
  const [templateForm, setTemplateForm] = useState(emptyTemplateForm);
  const [userForm, setUserForm] = useState(emptyUserForm);
  const [deploymentForm, setDeploymentForm] = useState(emptyDeploymentForm);
  const [imageModalOpen, setImageModalOpen] = useState(false);
  const [templateModalOpen, setTemplateModalOpen] = useState(false);
  const [userModalOpen, setUserModalOpen] = useState(false);
  const [deploymentModalOpen, setDeploymentModalOpen] = useState(false);

  const [savingImage, setSavingImage] = useState(false);
  const [savingTemplate, setSavingTemplate] = useState(false);
  const [savingUser, setSavingUser] = useState(false);
  const [savingDeployment, setSavingDeployment] = useState(false);
  const [actionLoading, setActionLoading] = useState('');
  const [trackedJobId, setTrackedJobId] = useState('');
  const [jobSnapshot, setJobSnapshot] = useState(null);

  useEffect(() => {
    loadPageData();
  }, []);

  useEffect(() => {
    if (!trackedJobId) {
      return undefined;
    }

    const refresh = () => {
      loadJob(trackedJobId);
    };

    refresh();
    const interval = setInterval(refresh, 2500);
    return () => clearInterval(interval);
  }, [trackedJobId]);

  useEffect(() => {
    const selectedNodeId = imageForm.node_id;
    if (selectedNodeId && !storageCache[selectedNodeId]) {
      loadStorages(selectedNodeId);
    }
  }, [imageForm.node_id]);

  useEffect(() => {
    const selectedNodeId = imageForm.node_id;
    const selectedStorageId = imageForm.source_storage_id;
    if (selectedNodeId && selectedStorageId) {
      const cacheKey = `${selectedNodeId}:${selectedStorageId}`;
      if (!storageContentCache[cacheKey]) {
        loadStorageContent(selectedNodeId, selectedStorageId);
      }
    }
  }, [imageForm.node_id, imageForm.source_storage_id]);

  useEffect(() => {
    const selectedNodeId = deploymentForm.node_id;
    if (selectedNodeId && !storageCache[selectedNodeId]) {
      loadStorages(selectedNodeId);
    }
  }, [deploymentForm.node_id]);

  useEffect(() => {
    const selectedNodeId = templateForm.node_id;
    if (selectedNodeId && !storageCache[selectedNodeId]) {
      loadStorages(selectedNodeId);
    }
  }, [templateForm.node_id]);

  useEffect(() => {
    const selectedNodeId = deploymentForm.node_id;
    const selectedStorageId = deploymentForm.source_storage_id;
    if (selectedNodeId && selectedStorageId) {
      const cacheKey = `${selectedNodeId}:${selectedStorageId}`;
      if (!storageContentCache[cacheKey]) {
        loadStorageContent(selectedNodeId, selectedStorageId);
      }
    }
  }, [deploymentForm.node_id, deploymentForm.source_storage_id]);

  useEffect(() => {
    const selectedNodeId = deploymentForm.node_id;
    if (selectedNodeId && !networkCache[selectedNodeId]) {
      loadNetworks(selectedNodeId);
    }
  }, [deploymentForm.node_id]);

  useEffect(() => {
    const interval = setInterval(() => {
      loadPageData(true);
    }, 10000);

    return () => clearInterval(interval);
  }, []);

  function openUserModal() {
    setUserForm(emptyUserForm);
    setUserModalOpen(true);
  }

  function openTemplateModal() {
    setTemplateForm(emptyTemplateForm);
    setTemplateModalOpen(true);
  }

  const nodeById = useMemo(() => {
    const map = new Map();
    nodes.forEach((node) => {
      map.set(node.id, node);
    });
    return map;
  }, [nodes]);

  const connectionById = useMemo(() => {
    const map = new Map();
    connections.forEach((conn) => {
      map.set(conn.id, conn);
    });
    return map;
  }, [connections]);

  const defaultUserIds = useMemo(
    () => users.filter((user) => user.is_default && user.status === 'active').map((user) => user.id),
    [users],
  );

  const selectedImageNode = imageForm.node_id ? nodeById.get(imageForm.node_id) : null;
  const selectedTemplateNode = templateForm.node_id ? nodeById.get(templateForm.node_id) : null;
  const selectedDeployNode = deploymentForm.node_id ? nodeById.get(deploymentForm.node_id) : null;
  const selectedDeploymentUserIds = useMemo(() => {
    const selected = new Set(defaultUserIds);
    (deploymentForm.user_ids || []).forEach((userId) => {
      if (userId) {
        selected.add(userId);
      }
    });
    return Array.from(selected);
  }, [defaultUserIds, deploymentForm.user_ids]);

  useEffect(() => {
    const selectedConnectionId = selectedDeployNode?.proxmox_connection_id;
    if (selectedConnectionId && !poolCache[selectedConnectionId]) {
      loadResourcePools(selectedConnectionId);
    }
  }, [selectedDeployNode?.proxmox_connection_id]);

  const imageStorages = filterDiskStorages(storageCache[imageForm.node_id] || []);
  const deploymentStorages = filterDiskStorages(storageCache[deploymentForm.node_id] || []);
  const deploymentSourceVolumeOptions = filterSourceVolumes(
    selectedDeployNode && deploymentForm.source_storage_id
      ? storageContentCache[`${deploymentForm.node_id}:${deploymentForm.source_storage_id}`] || []
      : [],
  );
  const deploymentBridgeOptions = networkCache[deploymentForm.node_id] || [];
  const deploymentPoolOptions = filterResourcePools(poolCache[selectedDeployNode?.proxmox_connection_id] || []);

  const statusSummary = useMemo(() => {
    const running = deployments.filter((d) => d.status === 'running').length;
    const pending = deployments.filter((d) => ['pending', 'creating', 'importing_disk', 'configuring', 'resizing', 'starting', 'stopping', 'deleting'].includes(d.status)).length;
    const errored = deployments.filter((d) => d.status === 'error').length;

    return [
      { label: 'Imagens', value: images.length, hint: 'cadastradas' },
      { label: 'Templates', value: templates.length, hint: 'via agente ou SSH' },
      { label: 'Usuários', value: users.length, hint: 'perfis salvos' },
      { label: 'Deployments', value: deployments.length, hint: 'registrados' },
      { label: 'Em execução', value: running, hint: 'VMs ativas' },
      { label: 'Em fila', value: pending + errored, hint: 'pendentes ou com erro' },
    ];
  }, [deployments, images.length, templates.length, users.length]);

  async function loadPageData(silent = false) {
    try {
      if (!silent) {
        setLoading(true);
      }
      setError('');

      // Each list is independent: one that fails must not blank the others,
      // and must not pass for an empty list either.
      const sources = [
        ['imagens', cloudinitService.getImages()],
        ['templates', cloudinitService.getTemplates()],
        ['usuários', cloudinitService.getUsers()],
        ['deployments', cloudinitService.getDeployments()],
        ['jobs', cloudinitService.getJobs()],
        ['nós', nodesService.getAllNodes()],
        ['conexões', proxmoxService.getConnections()],
      ];
      const results = await Promise.allSettled(sources.map(([, promise]) => promise));
      const [imagesData, templatesData, usersData, deploymentsData, jobsData, nodesData, connectionsData] =
        results.map((r) => (r.status === 'fulfilled' ? r.value : []));
      const failed = results
        .map((r, index) => (r.status === 'rejected' ? { name: sources[index][0], reason: r.reason } : null))
        .filter(Boolean);
      if (failed.length > 0) {
        setError(`Não foi possível carregar: ${failed.map((f) => f.name).join(', ')} (${failed[0].reason?.message || 'erro desconhecido'})`);
      }

      setImages(Array.isArray(imagesData) ? imagesData : []);
      setTemplates(Array.isArray(templatesData) ? templatesData : []);
      setUsers(Array.isArray(usersData) ? usersData : []);
      setDeployments(Array.isArray(deploymentsData) ? deploymentsData : []);
      setJobs(Array.isArray(jobsData) ? jobsData : []);
      setNodes(Array.isArray(nodesData) ? nodesData : []);
      setConnections(Array.isArray(connectionsData) ? connectionsData : []);
    } catch (err) {
      setError(err.message || 'Falha ao carregar CloudInit');
    } finally {
      if (!silent) {
        setLoading(false);
      }
    }
  }

  async function loadStorages(nodeId) {
    try {
      const data = await nodesService.getNodeStorage(nodeId);
      setStorageCache((current) => ({
        ...current,
        [nodeId]: Array.isArray(data) ? data : [],
      }));
    } catch (err) {
      setError(err.message || 'Falha ao carregar storages do node');
    }
  }

  async function loadStorageContent(nodeId, storageId) {
    try {
      const data = await nodesService.getNodeStorageContent(nodeId, storageId);
      const cacheKey = `${nodeId}:${storageId}`;
      setStorageContentCache((current) => ({
        ...current,
        [cacheKey]: Array.isArray(data) ? data : [],
      }));
    } catch (err) {
      setError(err.message || 'Falha ao carregar conteúdo do storage');
    }
  }

  async function loadNetworks(nodeId) {
    try {
      const data = await cloudinitService.getNetworkOptions(nodeId);
      setNetworkCache((current) => ({
        ...current,
        [nodeId]: Array.isArray(data) ? data : [],
      }));
    } catch (err) {
      setError(err.message || 'Falha ao carregar opções de rede');
    }
  }

  async function loadResourcePools(connectionId) {
    try {
      const data = await cloudinitService.getResourcePools(connectionId);
      setPoolCache((current) => ({
        ...current,
        [connectionId]: Array.isArray(data) ? data : [],
      }));
    } catch (err) {
      setError(err.message || 'Falha ao carregar resource pools');
    }
  }

  async function handleUserSubmit(event) {
    event.preventDefault();
    try {
      setSavingUser(true);
      setError('');
      setNotice('');

      const sshKeys = userForm.ssh_keys
        .split('\n')
        .map((line) => line.trim())
        .filter(Boolean);

      await cloudinitService.createUser({
        name: userForm.name,
        username: userForm.username,
        ssh_keys: sshKeys,
        is_default: userForm.is_default,
      });

      setUserForm(emptyUserForm);
      setUserModalOpen(false);
      setNotice('Usuário cadastrado com sucesso.');
      await loadPageData(true);
    } catch (err) {
      setError(err.message || 'Falha ao cadastrar usuário');
    } finally {
      setSavingUser(false);
    }
  }

  async function handleTemplateSubmit(event) {
    event.preventDefault();
    try {
      setSavingTemplate(true);
      setError('');
      setNotice('');

      if (!selectedTemplateNode) {
        throw new Error('Selecione um node para o template');
      }
      if (!templateForm.target_storage_id) {
        throw new Error('Selecione o storage de destino');
      }
      if (!templateForm.source_url.trim()) {
        throw new Error('Informe a URL da imagem');
      }
      if (templateForm.checksum.trim() && !/^(sha256:[0-9a-fA-F]{64}|sha512:[0-9a-fA-F]{128})$/.test(templateForm.checksum.trim())) {
        throw new Error('Checksum deve ser sha256:<64 hex> ou sha512:<128 hex>');
      }
      if (!templateForm.download_path.trim()) {
        throw new Error('Informe o caminho de download');
      }

      const result = await cloudinitService.createTemplate({
        name: templateForm.name,
        connection_id: selectedTemplateNode.proxmox_connection_id,
        node_id: selectedTemplateNode.id,
        source_url: templateForm.source_url,
        download_path: templateForm.download_path,
        checksum: templateForm.checksum.trim() || undefined,
        target_storage_id: templateForm.target_storage_id,
        bridge: templateForm.bridge,
        vmid: templateForm.vmid ? Number(templateForm.vmid) : 0,
        cpu_cores: Number(templateForm.cpu_cores),
        memory_mb: Number(templateForm.memory_mb),
      });

      setTemplateForm((current) => ({
        ...emptyTemplateForm,
        node_id: current.node_id,
        target_storage_id: current.target_storage_id,
        bridge: current.bridge,
      }));
      setTemplateModalOpen(false);
      setTrackedJobId(result.job_id);
      setNotice('Template enviado para criação via SSH.');
      await loadPageData(true);
      setActiveTab('templates');
    } catch (err) {
      setError(err.message || 'Falha ao criar template');
    } finally {
      setSavingTemplate(false);
    }
  }

  async function loadJob(jobId) {
    try {
      const data = await cloudinitService.getJob(jobId);
      const job = data?.job || data;
      if (!job) {
        return;
      }

      setJobSnapshot(job);
      if (['completed', 'failed'].includes(job.status)) {
        setTrackedJobId('');
        await loadPageData(true);
      }
    } catch (err) {
      setError(err.message || 'Falha ao carregar job');
    }
  }

  async function handleImageSubmit(event) {
    event.preventDefault();
    try {
      setSavingImage(true);
      setError('');
      setNotice('');

      if (!selectedImageNode) {
        throw new Error('Selecione um node para a imagem');
      }
      if (!imageForm.source_storage_id) {
        throw new Error('Selecione o storage de origem');
      }
      if (!imageForm.source_volume_id) {
        throw new Error('Informe o volid da imagem');
      }

      await cloudinitService.createImage({
        name: imageForm.name,
        os_type: imageForm.os_type,
        os_version: imageForm.os_version,
        connection_id: selectedImageNode.proxmox_connection_id,
        node_name: selectedImageNode.node_name,
        source_storage_id: imageForm.source_storage_id,
        source_volume_id: imageForm.source_volume_id,
        default_username: imageForm.default_username,
        checksum_sha256: imageForm.checksum_sha256,
      });

      setImageForm(emptyImageForm);
      setNotice('Imagem cadastrada com sucesso.');
      setImageModalOpen(false);
      await loadPageData(true);
      setActiveTab('images');
    } catch (err) {
      setError(err.message || 'Falha ao cadastrar imagem');
    } finally {
      setSavingImage(false);
    }
  }

  async function handleDeploymentSubmit(event) {
    event.preventDefault();
    try {
      setSavingDeployment(true);
      setError('');
      setNotice('');

      if (!selectedDeployNode) {
        throw new Error('Selecione um node para o deployment');
      }
      if (!deploymentForm.source_storage_id) {
        throw new Error('Selecione o storage de origem');
      }
      if (!deploymentForm.source_volume_id) {
        throw new Error('Selecione o volume de origem');
      }
      if (!deploymentForm.target_storage_id) {
        throw new Error('Selecione o storage de destino');
      }

      const sshKeys = deploymentForm.ssh_keys
        .split('\n')
        .map((line) => line.trim())
        .filter(Boolean);

      const result = await cloudinitService.createDeployment({
        name: deploymentForm.name,
        vmid: Number(deploymentForm.vmid),
        connection_id: selectedDeployNode.proxmox_connection_id,
        node_name: selectedDeployNode.node_name,
        source_storage_id: deploymentForm.source_storage_id,
        source_volume_id: deploymentForm.source_volume_id,
        target_storage_id: deploymentForm.target_storage_id,
        bridge: deploymentForm.bridge,
        resource_pool: deploymentForm.resource_pool,
        user_ids: selectedDeploymentUserIds,
        cpu_cores: Number(deploymentForm.cpu_cores),
        memory_mb: Number(deploymentForm.memory_mb),
        disk_gb: Number(deploymentForm.disk_gb),
        username: deploymentForm.username,
        ssh_keys: sshKeys,
        password: deploymentForm.password,
        ip_config: 'ip=dhcp',
      });

      setDeploymentForm((current) => ({
        ...emptyDeploymentForm,
        node_id: current.node_id,
        source_storage_id: current.source_storage_id,
        username: current.username,
      }));
      setNotice('Deployment criado e enviado para processamento.');
      setDeploymentModalOpen(false);
      setTrackedJobId(result.job_id);
      await loadPageData(true);
      setActiveTab('deployments');
    } catch (err) {
      setError(err.message || 'Falha ao criar deployment');
    } finally {
      setSavingDeployment(false);
    }
  }

  async function handleDeploymentAction(id, action) {
    try {
      setActionLoading(`${action}:${id}`);
      setError('');
      setNotice('');

      let result;
      if (action === 'start') {
        result = await cloudinitService.startDeployment(id);
      } else if (action === 'stop') {
        result = await cloudinitService.stopDeployment(id);
      } else if (action === 'delete') {
        if (!(await confirm({ title: 'Remover VM', message: 'A VM do deployment será removida do Proxmox.', confirmLabel: 'Remover', danger: true }))) {
          return;
        }
        result = await cloudinitService.deleteDeployment(id);
      }

      setTrackedJobId(result.job_id);
      setNotice('Ação enviada para processamento.');
      await loadPageData(true);
    } catch (err) {
      setError(err.message || 'Falha na ação');
    } finally {
      setActionLoading('');
    }
  }

  async function handleTemplateAction(id, action) {
    try {
      setActionLoading(`${action}:${id}`);
      setError('');
      setNotice('');

      if (action !== 'delete') {
        return;
      }

      if (!(await confirm({ title: 'Remover template', message: 'O template será removido.', confirmLabel: 'Remover', danger: true }))) {
        return;
      }

      await cloudinitService.deleteTemplate(id);
      setNotice('Template removido com sucesso.');
      await loadPageData(true);
    } catch (err) {
      setError(err.message || 'Falha ao remover template');
    } finally {
      setActionLoading('');
    }
  }

  function updateImageForm(field, value) {
    setImageForm((current) => {
      const next = { ...current, [field]: value };
      if (field === 'node_id') {
        next.source_storage_id = '';
        next.source_volume_id = '';
      }
      if (field === 'source_storage_id') {
        next.source_volume_id = '';
      }
      return next;
    });
  }

  function updateDeploymentForm(field, value) {
    setDeploymentForm((current) => {
      const next = { ...current, [field]: value };
      if (field === 'node_id') {
        next.target_storage_id = '';
        next.source_storage_id = '';
        next.source_volume_id = '';
        next.bridge = 'vmbr0';
        next.resource_pool = '';
      }
      if (field === 'source_storage_id') {
        next.source_volume_id = '';
      }
      if (field === 'user_ids') {
        next.user_ids = Array.isArray(value)
          ? Array.from(new Set(value.map((item) => String(item).trim()).filter(Boolean)))
          : [];
      }
      return next;
    });
  }

  function updateTemplateForm(field, value) {
    setTemplateForm((current) => {
      const next = { ...current, [field]: value };
      if (field === 'node_id') {
        next.target_storage_id = '';
        next.bridge = 'vmbr0';
      }
      return next;
    });
  }

  if (loading) {
    return (
      <div className="page">
        <div className="loading">
          <div className="spinner" />
        </div>
      </div>
    );
  }

  const imageWriteAllowed = hasPermission('cloudinit', 'write');
  const imageDeleteAllowed = hasPermission('cloudinit', 'delete');
  const executeAllowed = hasPermission('cloudinit', 'execute');
  const imageSourceVolumeOptions = filterSourceVolumes(
    selectedImageNode && imageForm.source_storage_id
      ? storageContentCache[`${imageForm.node_id}:${imageForm.source_storage_id}`] || []
      : [],
  );

  let tabContent;
  if (activeTab === 'deployments') {
    tabContent = (
      <section className="cloudinit-list-section">
        <div className="cloudinit-list-header">
          <div>
            <h2 className="section-title">Deployments</h2>
            <p className="cloudinit-list-description">VMs provisionadas e seus estados atuais.</p>
          </div>
          <button type="button" className="btn btn-secondary" onClick={() => setDeploymentModalOpen(true)} disabled={!imageWriteAllowed}>
            <Plus size={16} />
            Novo deployment
          </button>
        </div>

        {deployments.length === 0 ? (
          <div className="card cloudinit-empty">
            <div className="cloudinit-empty-icon">
              <Server size={28} />
            </div>
            <div className="empty-state-title">Nenhum deployment ainda</div>
            <p className="cloudinit-empty-text">Crie o primeiro deployment a partir de uma imagem QCOW2 cadastrada.</p>
          </div>
        ) : (
          <div className="cloudinit-cards">
            {deployments.map((deployment) => (
              <article key={deployment.id} className="cloudinit-card">
                <div className="cloudinit-card-top">
                  <div>
                    <span className="cloudinit-card-kicker">VM {deployment.vmid}</span>
                    <h3 className="cloudinit-card-title">{deployment.name}</h3>
                    <p className="cloudinit-card-meta">
                      {deployment.image_name || deployment.source_volume_id || deployment.image_id}
                    </p>
                  </div>
                  <div className={`cloudinit-status-pill ${deployment.status}`}>
                    {renderStatusIcon(deployment.status)}
                    {deployment.status}
                  </div>
                </div>

                <div className="cloudinit-card-summary">
                  <div className="cloudinit-card-chip">
                    <span>Node</span>
                    <strong>{deployment.node_name}</strong>
                  </div>
                  <div className="cloudinit-card-chip">
                    <span>Usuários</span>
                    <strong>{Array.isArray(deployment.user_names) ? deployment.user_names.length : 0}</strong>
                  </div>
                  <div className="cloudinit-card-chip">
                    <span>Storage</span>
                    <strong>{deployment.target_storage_id}</strong>
                  </div>
                </div>

                {deployment.error_message && (
                  <div className="cloudinit-card-error">
                    <AlertCircle size={14} />
                    <span>{deployment.error_message}</span>
                  </div>
                )}

                <details className="cloudinit-card-details">
                  <summary className="cloudinit-card-details-summary">
                    <span>Detalhes</span>
                    <span className="cloudinit-card-details-hint">Usuários, rede, recurso e origem</span>
                  </summary>
                  <div className="cloudinit-card-details-body">
                    <div className="cloudinit-card-grid cloudinit-card-details-grid">
                      <div className="cloudinit-card-metric">
                        <span>Source</span>
                        <strong className="cloudinit-card-ellipsis">
                          {deployment.source_storage_id && deployment.source_volume_id
                            ? `${deployment.source_storage_id} / ${deployment.source_volume_id}`
                            : '-'}
                        </strong>
                      </div>
                      <div className="cloudinit-card-metric">
                        <span>Bridge / VNet</span>
                        <strong>{deployment.bridge || 'vmbr0'}</strong>
                      </div>
                      <div className="cloudinit-card-metric">
                        <span>Pool</span>
                        <strong>{deployment.resource_pool || '-'}</strong>
                      </div>
                      <div className="cloudinit-card-metric">
                        <span>CPU / RAM</span>
                        <strong>{deployment.cpu_cores} / {deployment.memory_mb} MB</strong>
                      </div>
                      <div className="cloudinit-card-metric">
                        <span>Disco</span>
                        <strong>{deployment.disk_gb} GB</strong>
                      </div>
                      <div className="cloudinit-card-metric">
                        <span>Usuarios inseridos</span>
                        <strong>{Array.isArray(deployment.user_names) && deployment.user_names.length > 0 ? deployment.user_names.join(', ') : '-'}</strong>
                      </div>
                    </div>

                    <div className="cloudinit-card-details-list">
                      <div className="cloudinit-card-details-item">
                        <span>Node</span>
                        <strong>{deployment.node_name}</strong>
                      </div>
                      <div className="cloudinit-card-details-item">
                        <span>Storage</span>
                        <strong>{deployment.target_storage_id}</strong>
                      </div>
                      <div className="cloudinit-card-details-item">
                        <span>Criado em</span>
                        <strong>{formatDate(deployment.created_at)}</strong>
                      </div>
                    </div>
                  </div>
                </details>

                <div className="cloudinit-card-actions">
                  <div className="cloudinit-card-footnote">
                    <Clock3 size={14} />
                    {formatDate(deployment.created_at)}
                  </div>
                  <div className="cloudinit-card-action-group">
                    <button
                      className="btn btn-secondary btn-sm"
                      type="button"
                      onClick={() => handleDeploymentAction(deployment.id, 'start')}
                      disabled={savingDeployment || actionLoading === `start:${deployment.id}` || !executeAllowed}
                    >
                      <Play size={14} />
                      {actionLoading === `start:${deployment.id}` ? '...' : 'Start'}
                    </button>
                    <button
                      className="btn btn-secondary btn-sm"
                      type="button"
                      onClick={() => handleDeploymentAction(deployment.id, 'stop')}
                      disabled={savingDeployment || actionLoading === `stop:${deployment.id}` || !executeAllowed}
                    >
                      <Square size={14} />
                      {actionLoading === `stop:${deployment.id}` ? '...' : 'Stop'}
                    </button>
                    <button
                      className="btn btn-danger btn-sm"
                      type="button"
                      onClick={() => handleDeploymentAction(deployment.id, 'delete')}
                      disabled={savingDeployment || actionLoading === `delete:${deployment.id}` || !imageDeleteAllowed}
                    >
                      <Trash2 size={14} />
                      {actionLoading === `delete:${deployment.id}` ? '...' : 'Delete'}
                    </button>
                  </div>
                </div>
              </article>
            ))}
          </div>
        )}
      </section>
    );
  } else if (activeTab === 'images') {
    tabContent = (
      <section className="cloudinit-list-section">
        <div className="cloudinit-list-header">
          <div>
            <h2 className="section-title">Imagens cadastradas</h2>
            <p className="cloudinit-list-description">Referências para imagens QCOW2 já visíveis no Proxmox.</p>
          </div>
          <button type="button" className="btn btn-secondary" onClick={() => setImageModalOpen(true)} disabled={!imageWriteAllowed}>
            <Plus size={16} />
            Cadastrar imagem
          </button>
        </div>

        {images.length === 0 ? (
          <div className="card cloudinit-empty">
            <div className="cloudinit-empty-icon">
              <FileCode2 size={28} />
            </div>
            <div className="empty-state-title">Nenhuma imagem cadastrada</div>
            <p className="cloudinit-empty-text">Cadastre a primeira imagem QCOW2 para habilitar o deploy API-only.</p>
          </div>
        ) : (
          <div className="cloudinit-cards">
            {images.map((image) => (
              <article key={image.id} className="cloudinit-card">
                <div className="cloudinit-card-top">
                  <div>
                    <span className="cloudinit-card-kicker">{image.os_type}</span>
                    <h3 className="cloudinit-card-title">{image.name}</h3>
                    <p className="cloudinit-card-meta">
                      {image.os_version || 'sem versão'} · {image.node_name}
                    </p>
                  </div>
                  <div className={`cloudinit-status-pill ${image.status}`}>
                    {renderStatusIcon(image.status)}
                    {image.status}
                  </div>
                </div>

                <div className="cloudinit-card-grid">
                  <div className="cloudinit-card-metric">
                    <span>Connection</span>
                    <strong>{image.connection_name || image.connection_id}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Source Storage</span>
                    <strong>{image.source_storage_id}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Default User</span>
                    <strong>{image.default_username}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Source Volume</span>
                    <strong className="cloudinit-card-ellipsis">{image.source_volume_id}</strong>
                  </div>
                </div>

                {image.checksum_sha256 && (
                  <div className="cloudinit-card-note">
                    <HardDrive size={14} />
                    <span>{image.checksum_sha256}</span>
                  </div>
                )}

                <div className="cloudinit-card-actions">
                  <div className="cloudinit-card-footnote">
                    <Clock3 size={14} />
                    {formatDate(image.created_at)}
                  </div>
                  <div className="cloudinit-card-action-group">
                    {imageDeleteAllowed && (
                      <button
                        className="btn btn-danger btn-sm"
                        type="button"
                        onClick={async () => {
                          if (!(await confirm({ title: 'Remover imagem', message: 'O cadastro desta imagem será removido.', confirmLabel: 'Remover', danger: true }))) return;
                          try {
                            setActionLoading(`delete-image:${image.id}`);
                            await cloudinitService.deleteImage(image.id);
                            setNotice('Imagem removida.');
                            await loadPageData(true);
                          } catch (err) {
                            setError(err.message || 'Falha ao remover imagem');
                          } finally {
                            setActionLoading('');
                          }
                        }}
                        disabled={actionLoading === `delete-image:${image.id}`}
                      >
                        <Trash2 size={14} />
                        {actionLoading === `delete-image:${image.id}` ? '...' : 'Delete'}
                      </button>
                    )}
                  </div>
                </div>
              </article>
            ))}
          </div>
        )}
      </section>
    );
  } else if (activeTab === 'templates') {
    tabContent = (
      <section className="cloudinit-list-section">
        <div className="cloudinit-list-header">
          <div>
            <h2 className="section-title">Templates criados via SSH</h2>
            <p className="cloudinit-list-description">Baixe uma imagem por URL no node e converta em template Proxmox.</p>
          </div>
          <button type="button" className="btn btn-secondary" onClick={openTemplateModal} disabled={!imageWriteAllowed}>
            <Plus size={16} />
            Novo template
          </button>
        </div>

        {templates.length === 0 ? (
          <div className="card cloudinit-empty">
            <div className="cloudinit-empty-icon">
              <HardDrive size={28} />
            </div>
            <div className="empty-state-title">Nenhum template criado</div>
            <p className="cloudinit-empty-text">Crie o primeiro template informando URL, caminho local e storage de destino.</p>
          </div>
        ) : (
          <div className="cloudinit-cards">
            {templates.map((template) => (
              <article key={template.id} className="cloudinit-card">
                <div className="cloudinit-card-top">
                  <div>
                    <span className="cloudinit-card-kicker">VM {template.vmid}</span>
                    <h3 className="cloudinit-card-title">{template.name}</h3>
                    <p className="cloudinit-card-meta">
                      {template.node_name} · {template.target_storage_id}
                    </p>
                  </div>
                  <div className={`cloudinit-status-pill ${template.status}`}>
                    {renderStatusIcon(template.status)}
                    {template.status}
                  </div>
                </div>

                <div className="cloudinit-card-grid">
                  <div className="cloudinit-card-metric">
                    <span>Connection</span>
                    <strong>{template.connection_name || template.connection_id}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Node</span>
                    <strong>{template.node_name}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Storage</span>
                    <strong>{template.target_storage_id}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>CPU / RAM</span>
                    <strong>
                      {template.cpu_cores} / {template.memory_mb} MB
                    </strong>
                  </div>
                </div>

                <div className="cloudinit-card-note">
                  <Sparkles size={14} />
                  <span className="cloudinit-card-ellipsis">{template.source_url}</span>
                </div>

                <div className="cloudinit-card-note">
                  <HardDrive size={14} />
                  <span className="cloudinit-card-ellipsis">{template.download_path}</span>
                </div>

                {template.error_message && (
                  <div className="cloudinit-card-error">
                    <AlertCircle size={14} />
                    <span>{template.error_message}</span>
                  </div>
                )}

                <div className="cloudinit-card-actions">
                  <div className="cloudinit-card-footnote">
                    <Clock3 size={14} />
                    {formatDate(template.created_at)}
                  </div>
                  <div className="cloudinit-card-action-group">
                    <button
                      className="btn btn-danger btn-sm"
                      type="button"
                      onClick={() => handleTemplateAction(template.id, 'delete')}
                      disabled={actionLoading === `delete:${template.id}` || !imageDeleteAllowed}
                    >
                      <Trash2 size={14} />
                      {actionLoading === `delete:${template.id}` ? '...' : 'Delete'}
                    </button>
                  </div>
                </div>
              </article>
            ))}
          </div>
        )}
      </section>
    );
  } else if (activeTab === 'users') {
    tabContent = (
      <section className="cloudinit-list-section">
        <div className="cloudinit-list-header">
          <div>
            <h2 className="section-title">Usuários Cloud-Init</h2>
            <p className="cloudinit-list-description">Perfis reutilizáveis com username e chaves SSH para selecionar no deployment.</p>
          </div>
          <button type="button" className="btn btn-secondary" onClick={openUserModal} disabled={!imageWriteAllowed}>
            <UserPlus size={16} />
            Cadastrar usuário
          </button>
        </div>

        {users.length === 0 ? (
          <div className="card cloudinit-empty">
            <div className="cloudinit-empty-icon">
              <Users size={28} />
            </div>
            <div className="empty-state-title">Nenhum usuário cadastrado</div>
            <p className="cloudinit-empty-text">Cadastre perfis com username e chaves para reutilizar no deploy.</p>
          </div>
        ) : (
          <div className="cloudinit-cards">
            {users.map((user) => (
              <article key={user.id} className="cloudinit-card">
                <div className="cloudinit-card-top">
                  <div>
                    <span className="cloudinit-card-kicker">Cloud-Init user</span>
                    <h3 className="cloudinit-card-title">{user.name}</h3>
                    <p className="cloudinit-card-meta">{user.username}</p>
                  </div>
                  <div className={`cloudinit-status-pill ${user.status}`}>
                    {renderStatusIcon(user.status)}
                    {user.status}
                  </div>
                </div>

                <div className="cloudinit-card-grid">
                  <div className="cloudinit-card-metric">
                    <span>Username</span>
                    <strong>{user.username}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>SSH Keys</span>
                    <strong>{Array.isArray(user.ssh_keys) ? user.ssh_keys.length : 0}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Status</span>
                    <strong>{user.status}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Criado</span>
                    <strong>{formatDate(user.created_at)}</strong>
                  </div>
                </div>
                {user.is_default && user.status === 'active' && (
                  <div className="cloudinit-card-note">
                    <Sparkles size={14} />
                    <span>Default em todos os deployments</span>
                  </div>
                )}

                <div className="cloudinit-card-actions">
                  <div className="cloudinit-card-footnote">
                    <Clock3 size={14} />
                    {formatDate(user.created_at)}
                  </div>
                  <div className="cloudinit-card-action-group">
                    <button
                      className="btn btn-secondary btn-sm"
                      type="button"
                      onClick={() => {
                        setDeploymentForm((current) => ({
                          ...current,
                          user_ids: Array.from(new Set([...(current.user_ids || []), user.id])),
                          username: current.username && current.username !== emptyDeploymentForm.username ? current.username : user.username,
                        }));
                        setDeploymentModalOpen(true);
                      }}
                      disabled={!imageWriteAllowed}
                    >
                      <Play size={14} />
                      Usar no deploy
                    </button>
                    {imageDeleteAllowed && (
                      <button
                        className="btn btn-danger btn-sm"
                        type="button"
                        onClick={async () => {
                          if (!(await confirm({ title: 'Remover perfil', message: 'O perfil de usuário cloud-init será removido.', confirmLabel: 'Remover', danger: true }))) return;
                          try {
                            setActionLoading(`delete-user:${user.id}`);
                            await cloudinitService.deleteUser(user.id);
                            setNotice('Usuário removido.');
                            await loadPageData(true);
                          } catch (err) {
                            setError(err.message || 'Falha ao remover usuário');
                          } finally {
                            setActionLoading('');
                          }
                        }}
                        disabled={actionLoading === `delete-user:${user.id}`}
                      >
                        <Trash2 size={14} />
                        {actionLoading === `delete-user:${user.id}` ? '...' : 'Delete'}
                      </button>
                    )}
                  </div>
                </div>
              </article>
            ))}
          </div>
        )}
      </section>
    );
  } else {
    tabContent = (
      <section className="cloudinit-list-section">
        <div className="cloudinit-list-header">
          <div>
            <h2 className="section-title">Logs de jobs</h2>
            <p className="cloudinit-list-description">
              Histórico recente das ações assíncronas. Os erros permanecem aqui para consulta.
            </p>
          </div>
          <div className="cloudinit-log-counter">
            <span>Registros</span>
            <strong>{jobs.length}</strong>
          </div>
        </div>

        {jobs.length === 0 ? (
          <div className="card cloudinit-empty">
            <div className="cloudinit-empty-icon">
              <AlertCircle size={28} />
            </div>
            <div className="empty-state-title">Nenhum log disponível</div>
            <p className="cloudinit-empty-text">
              Quando houver jobs de criação, start, stop ou delete, eles aparecerão aqui.
            </p>
          </div>
        ) : (
          <div className="cloudinit-log-list">
            {jobs.map((job) => (
              <article key={job.id} className={`cloudinit-log-card ${job.status === 'failed' ? 'failed' : ''}`}>
                <div className="cloudinit-card-top cloudinit-log-top">
                  <div>
                    <span className="cloudinit-card-kicker">{job.type}</span>
                    <h3 className="cloudinit-card-title">{job.message || 'Job sem mensagem'}</h3>
                    <p className="cloudinit-card-meta">
                      {job.resource_type || '-'} {job.resource_id ? `· ${job.resource_id}` : ''}
                    </p>
                  </div>
                  <div className={`cloudinit-status-pill ${job.status}`}>
                    {renderStatusIcon(job.status)}
                    {job.status}
                  </div>
                </div>

                <div className="cloudinit-card-grid cloudinit-log-grid">
                  <div className="cloudinit-card-metric">
                    <span>Progress</span>
                    <strong>{job.progress}%</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Created</span>
                    <strong>{formatDate(job.created_at)}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Started</span>
                    <strong>{formatDate(job.started_at)}</strong>
                  </div>
                  <div className="cloudinit-card-metric">
                    <span>Finished</span>
                    <strong>{formatDate(job.completed_at || job.failed_at)}</strong>
                  </div>
                </div>

                {job.proxmox_task_upid && (
                  <div className="cloudinit-card-note">
                    <HardDrive size={14} />
                    <span>{job.proxmox_task_upid}</span>
                  </div>
                )}

                {job.error_message && (
                  <div className="cloudinit-card-error">
                    <AlertCircle size={14} />
                    <span>{job.error_message}</span>
                  </div>
                )}
              </article>
            ))}
          </div>
        )}
      </section>
    );
  }

  return (
    <div className="page cloudinit-page">
      <section className="cloudinit-hero">
        <div className="cloudinit-hero-copy">
          <div className="cloudinit-eyebrow">
            <AstronomicanIcon size={16} />
            CloudInit
          </div>
          <h1 className="page-title cloudinit-title">Provisionamento API-only de VMs a partir de QCOW2</h1>
          <p className="page-description cloudinit-description">
            Cadastre imagens já disponíveis no storage do Proxmox, crie templates via SSH no node e acompanhe deployments assíncronos sem sair da tela.
          </p>
        </div>
        <div className="cloudinit-hero-actions">
          <button type="button" className="btn btn-primary" onClick={() => setDeploymentModalOpen(true)} disabled={!imageWriteAllowed}>
            <Play size={18} /> Novo deployment
          </button>
          <button type="button" className="btn btn-secondary" onClick={openTemplateModal} disabled={!imageWriteAllowed}>
            <Sparkles size={18} /> Novo template
          </button>
        </div>
      </section>

      <section className="cloudinit-stats">
        {statusSummary.map((stat) => (
          <article key={stat.label} className="cloudinit-stat-card">
            <span className="cloudinit-stat-label">{stat.label}</span>
            <strong className="cloudinit-stat-value">{stat.value}</strong>
            <span className="cloudinit-stat-hint">{stat.hint}</span>
          </article>
        ))}
      </section>

      {(error || notice) && (
        <div className={`alert ${error ? 'alert-error' : 'alert-success'}`}>
          {error ? <AlertCircle size={18} /> : <CheckCircle size={18} />}
          <span>{error || notice}</span>
          <button type="button" onClick={() => { setError(''); setNotice(''); }} className="alert-close">×</button>
        </div>
      )}

      {jobSnapshot && (
        <section className="cloudinit-job-banner">
          <div className="cloudinit-job-banner-copy">
            <span className="cloudinit-job-kicker">Job atual</span>
            <strong>{jobSnapshot.type}</strong>
            <p>{jobSnapshot.message || 'Processando operação assíncrona.'}</p>
          </div>
          <div className={`cloudinit-job-pill ${jobSnapshot.status}`}>
            {renderStatusIcon(jobSnapshot.status)}
            {jobSnapshot.status}
          </div>
        </section>
      )}

      <section className="cloudinit-tabs">
        <button
          className={`cloudinit-tab ${activeTab === 'deployments' ? 'active' : ''}`}
          type="button"
          onClick={() => setActiveTab('deployments')}
        >
          Deployments
        </button>
        <button
          className={`cloudinit-tab ${activeTab === 'images' ? 'active' : ''}`}
          type="button"
          onClick={() => setActiveTab('images')}
        >
          Imagens
        </button>
        <button
          className={`cloudinit-tab ${activeTab === 'templates' ? 'active' : ''}`}
          type="button"
          onClick={() => setActiveTab('templates')}
        >
          Templates
        </button>
        <button
          className={`cloudinit-tab ${activeTab === 'users' ? 'active' : ''}`}
          type="button"
          onClick={() => setActiveTab('users')}
        >
          Usuários
        </button>
        <button
          className={`cloudinit-tab ${activeTab === 'logs' ? 'active' : ''}`}
          type="button"
          onClick={() => setActiveTab('logs')}
        >
          Logs
        </button>
      </section>

      <section className="cloudinit-layout">
        <div className="cloudinit-main">
          {tabContent}
        </div>
      </section>

      {imageModalOpen && (
        <ImageFormModal
          imageForm={imageForm}
          imageStorages={imageStorages}
          sourceVolumeOptions={imageSourceVolumeOptions}
          nodes={nodes}
          connectionById={connectionById}
          selectedImageNode={selectedImageNode}
          savingImage={savingImage}
          imageWriteAllowed={imageWriteAllowed}
          onClose={() => setImageModalOpen(false)}
          onSubmit={handleImageSubmit}
          onChange={updateImageForm}
        />
      )}

      {templateModalOpen && (
        <TemplateFormModal
          templateForm={templateForm}
          templateStorages={filterDiskStorages(storageCache[templateForm.node_id] || [])}
          nodes={nodes}
          connectionById={connectionById}
          selectedTemplateNode={selectedTemplateNode}
          savingTemplate={savingTemplate}
          templateWriteAllowed={imageWriteAllowed}
          onClose={() => setTemplateModalOpen(false)}
          onSubmit={handleTemplateSubmit}
          onChange={updateTemplateForm}
        />
      )}

      {userModalOpen && (
        <UserFormModal
          userForm={userForm}
          savingUser={savingUser}
          onClose={() => setUserModalOpen(false)}
          onSubmit={handleUserSubmit}
          onChange={(field, value) => setUserForm((current) => ({ ...current, [field]: value }))}
        />
      )}

      {deploymentModalOpen && (
      <DeploymentFormModal
        deploymentForm={deploymentForm}
        deploymentStorages={deploymentStorages}
        deploymentSourceVolumeOptions={deploymentSourceVolumeOptions}
        deploymentBridgeOptions={deploymentBridgeOptions}
        deploymentPoolOptions={deploymentPoolOptions}
        users={users}
        defaultUserIds={defaultUserIds}
        selectedDeploymentUserIds={selectedDeploymentUserIds}
        nodes={nodes}
        connectionById={connectionById}
        selectedDeployNode={selectedDeployNode}
          savingDeployment={savingDeployment}
          deployAllowed={imageWriteAllowed}
          onClose={() => setDeploymentModalOpen(false)}
          onSubmit={handleDeploymentSubmit}
          onChange={updateDeploymentForm}
        />
      )}
    </div>
  );
}

function filterDiskStorages(storages) {
  return storages.filter((storage) => {
    const content = String(storage.content || '').toLowerCase();
    return content.includes('images') || content.includes('rootdir');
  });
}

function filterResourcePools(pools) {
  return pools
    .map((pool) => ({
      pool_id: String(pool.pool_id || pool.poolid || '').trim(),
      comment: String(pool.comment || '').trim(),
    }))
    .filter((pool, index, array) => pool.pool_id && array.findIndex((item) => item.pool_id === pool.pool_id) === index);
}

function filterSourceVolumes(entries) {
  return entries
    .map((entry) => {
      const volid = String(entry.volid || entry.volume || entry.id || '').trim();
      const format = String(entry.format || '').trim();
      const content = String(entry.content || '').trim();
      const filename = String(entry.filename || entry.name || '').trim();
      const size = Number(entry.size || 0);
      const label = [volid, format ? `(${format})` : '', filename && filename !== volid ? `- ${filename}` : '']
        .filter(Boolean)
        .join(' ');

      return {
        volid,
        format,
        content,
        filename,
        size,
        label: label || volid,
      };
    })
    .filter((entry) => {
      if (!entry.volid) {
        return false;
      }
      if (!entry.format && !entry.content && !entry.filename) {
        return true;
      }
      const candidate = `${entry.format} ${entry.content} ${entry.filename} ${entry.volid}`.toLowerCase();
      return candidate.includes('qcow2') || candidate.includes('raw') || candidate.includes('image') || candidate.includes('.qcow2') || candidate.includes('.raw') || candidate.includes('.img');
    })
    .filter((entry, index, array) => array.findIndex((item) => item.volid === entry.volid) === index);
}

function renderStatusIcon(status) {
  switch (status) {
    case 'running':
    case 'active':
    case 'completed':
      return <CheckCircle size={14} />;
    case 'error':
    case 'failed':
      return <AlertCircle size={14} />;
    case 'pending':
    case 'creating':
    case 'importing_disk':
    case 'downloading':
    case 'configuring':
    case 'resizing':
    case 'starting':
    case 'stopping':
    case 'deleting':
      return <Clock3 size={14} />;
    case 'stopped':
    case 'deleted':
      return <Square size={14} />;
    default:
      return <CheckCircle size={14} />;
  }
}

function formatDate(value) {
  if (!value) {
    return '-';
  }

  try {
    return new Intl.DateTimeFormat('pt-BR', {
      dateStyle: 'medium',
      timeStyle: 'short',
    }).format(new Date(value));
  } catch {
    return value;
  }
}

function ModalShell({ title, subtitle, onClose, children }) {
  return (
    <Modal size="lg" kicker="Cloud-init" title={title} description={subtitle} onClose={onClose} className="cloudinit-modal">
      {children}
    </Modal>
  );
}

function ImageFormModal({
  imageForm,
  imageStorages,
  sourceVolumeOptions,
  nodes,
  connectionById,
  selectedImageNode,
  savingImage,
  imageWriteAllowed,
  onClose,
  onSubmit,
  onChange,
}) {
  const connectionLabel = selectedImageNode ? connectionById.get(selectedImageNode.proxmox_connection_id)?.name || selectedImageNode.proxmox_connection_id : '';

  return (
    <ModalShell
      title="Cadastrar imagem"
      subtitle="Registre a referência da QCOW2 já disponível no storage do Proxmox."
      onClose={onClose}
    >
      <form className="cloudinit-form-card" onSubmit={onSubmit}>
        <div className="cloudinit-form-grid">
          <label className="cloudinit-field">
            <span>Nome</span>
            <input
              type="text"
              value={imageForm.name}
              onChange={(event) => onChange('name', event.target.value)}
              placeholder="Ubuntu 24.04 Noble"
              disabled={!imageWriteAllowed || savingImage}
              required
            />
          </label>

          <label className="cloudinit-field">
            <span>OS type</span>
            <select
              value={imageForm.os_type}
              onChange={(event) => onChange('os_type', event.target.value)}
              disabled={!imageWriteAllowed || savingImage}
            >
              <option value="ubuntu">ubuntu</option>
              <option value="debian">debian</option>
              <option value="centos">centos</option>
              <option value="fedora">fedora</option>
              <option value="alpine">alpine</option>
            </select>
          </label>

          <label className="cloudinit-field">
            <span>OS version</span>
            <input
              type="text"
              value={imageForm.os_version}
              onChange={(event) => onChange('os_version', event.target.value)}
              placeholder="24.04"
              disabled={!imageWriteAllowed || savingImage}
            />
          </label>

          <label className="cloudinit-field">
            <span>Node</span>
            <select
              value={imageForm.node_id}
              onChange={(event) => onChange('node_id', event.target.value)}
              disabled={!imageWriteAllowed || savingImage}
              required
            >
              <option value="">Selecione</option>
              {nodes.map((node) => (
                <option key={node.id} value={node.id}>
                  {node.node_name || node.name}
                </option>
              ))}
            </select>
          </label>
        </div>

        <div className="cloudinit-form-grid">
          <label className="cloudinit-field">
            <span>Connection</span>
            <input type="text" value={connectionLabel || '-'} disabled />
          </label>

          <label className="cloudinit-field">
            <span>Default username</span>
            <input
              type="text"
              value={imageForm.default_username}
              onChange={(event) => onChange('default_username', event.target.value)}
              placeholder="ubuntu"
              disabled={!imageWriteAllowed || savingImage}
              required
            />
          </label>

          <label className="cloudinit-field cloudinit-field-wide">
            <span>Source storage</span>
            <select
              value={imageForm.source_storage_id}
              onChange={(event) => onChange('source_storage_id', event.target.value)}
              disabled={!imageWriteAllowed || savingImage || !imageForm.node_id}
              required
            >
              <option value="">{imageForm.node_id ? 'Selecione' : 'Selecione um node primeiro'}</option>
              {imageStorages.map((storage) => (
                <option key={storage.storage || storage.id} value={storage.storage || storage.id}>
                  {storage.storage || storage.id} {storage.content ? `(${storage.content})` : ''}
                </option>
              ))}
            </select>
          </label>
        </div>

        <label className="cloudinit-field">
          <span>Source volume ID</span>
          <select
            value={imageForm.source_volume_id}
            onChange={(event) => onChange('source_volume_id', event.target.value)}
            disabled={!imageWriteAllowed || savingImage || !imageForm.node_id || !imageForm.source_storage_id}
            required
          >
            <option value="">
              {imageForm.source_storage_id
                ? 'Selecione um volume'
                : imageForm.node_id
                  ? 'Selecione o storage primeiro'
                  : 'Selecione um node primeiro'}
            </option>
            {sourceVolumeOptions.map((volume) => (
              <option key={volume.volid} value={volume.volid}>
                {volume.label}
              </option>
            ))}
          </select>
          {!imageForm.node_id || !imageForm.source_storage_id ? (
            <span className="cloudinit-field-help">Escolha o node e o storage de origem para carregar os volumes disponíveis.</span>
          ) : sourceVolumeOptions.length === 0 ? (
            <span className="cloudinit-field-help">Nenhum volume compatível encontrado nesse storage.</span>
          ) : null}
        </label>

        <label className="cloudinit-field">
          <span>Checksum SHA-256</span>
          <input
            type="text"
            value={imageForm.checksum_sha256}
            onChange={(event) => onChange('checksum_sha256', event.target.value)}
            placeholder="Opcional"
            disabled={!imageWriteAllowed || savingImage}
          />
        </label>

        <div className="cloudinit-form-footer">
          <div className="cloudinit-form-hint">
            <KeyRound size={14} />
            A imagem já precisa existir no storage do Proxmox.
          </div>
          <div className="cloudinit-card-action-group">
            <button type="button" className="btn btn-secondary" onClick={onClose} disabled={savingImage}>
              Cancelar
            </button>
            <button type="submit" className="btn btn-primary" disabled={!imageWriteAllowed || savingImage}>
              {savingImage ? 'Salvando...' : 'Cadastrar imagem'}
            </button>
          </div>
        </div>
      </form>
    </ModalShell>
  );
}

function TemplateFormModal({
  templateForm,
  templateStorages,
  nodes,
  connectionById,
  selectedTemplateNode,
  savingTemplate,
  templateWriteAllowed,
  onClose,
  onSubmit,
  onChange,
}) {
  const connectionLabel = selectedTemplateNode ? connectionById.get(selectedTemplateNode.proxmox_connection_id)?.name || selectedTemplateNode.proxmox_connection_id : '';

  return (
    <ModalShell
      title="Criar template"
      subtitle="Baixe uma imagem no node selecionado, crie a VM e converta em template Proxmox."
      onClose={onClose}
    >
      <form className="cloudinit-form-card" onSubmit={onSubmit}>
        <div className="cloudinit-form-grid">
          <label className="cloudinit-field">
            <span>Nome do template</span>
            <input
              type="text"
              value={templateForm.name}
              onChange={(event) => onChange('name', event.target.value)}
              placeholder="ubuntu-template-24.04"
              disabled={!templateWriteAllowed || savingTemplate}
              required
            />
          </label>

          <label className="cloudinit-field">
            <span>Node</span>
            <select
              value={templateForm.node_id}
              onChange={(event) => onChange('node_id', event.target.value)}
              disabled={!templateWriteAllowed || savingTemplate}
              required
            >
              <option value="">Selecione</option>
              {nodes.map((node) => (
                <option key={node.id} value={node.id}>
                  {node.node_name || node.name}
                </option>
              ))}
            </select>
          </label>

          <label className="cloudinit-field">
            <span>Connection</span>
            <input type="text" value={connectionLabel || '-'} disabled />
          </label>

          <label className="cloudinit-field">
            <span>Target storage</span>
            <select
              value={templateForm.target_storage_id}
              onChange={(event) => onChange('target_storage_id', event.target.value)}
              disabled={!templateWriteAllowed || savingTemplate || !templateForm.node_id}
              required
            >
              <option value="">{templateForm.node_id ? 'Selecione' : 'Selecione um node primeiro'}</option>
              {templateStorages.map((storage) => (
                <option key={storage.storage || storage.id} value={storage.storage || storage.id}>
                  {storage.storage || storage.id} {storage.content ? `(${storage.content})` : ''}
                </option>
              ))}
            </select>
          </label>

          <label className="cloudinit-field cloudinit-field-wide">
            <span>URL da imagem</span>
            <input
              type="url"
              value={templateForm.source_url}
              onChange={(event) => onChange('source_url', event.target.value)}
              placeholder="https://example.com/images/ubuntu.qcow2"
              disabled={!templateWriteAllowed || savingTemplate}
              required
            />
          </label>
        </div>

        <label className="cloudinit-field">
          <span>Caminho de download no node</span>
          <input
            type="text"
            value={templateForm.download_path}
            onChange={(event) => onChange('download_path', event.target.value)}
            placeholder="/var/lib/vz/template/cache/ubuntu.qcow2"
            disabled={!templateWriteAllowed || savingTemplate}
            required
          />
          <span className="cloudinit-field-help">
            O arquivo será baixado nesse caminho via SSH antes da conversão para template. Com agente, só o nome do arquivo é usado (cache do agente).
          </span>
        </label>

        <label className="cloudinit-field">
          <span>Checksum da imagem (opcional)</span>
          <input
            type="text"
            value={templateForm.checksum}
            onChange={(event) => onChange('checksum', event.target.value)}
            placeholder="sha256:… ou sha512:…"
            pattern="^(sha256:[0-9a-fA-F]{64}|sha512:[0-9a-fA-F]{128})$"
            disabled={!templateWriteAllowed || savingTemplate}
          />
          <span className="cloudinit-field-help">
            Verificado pelo agente do nó antes do import; o caminho via SSH não verifica.
          </span>
        </label>

        {selectedTemplateNode && (
          <div className="cloudinit-field">
            <ExecutorBadge connectionId={selectedTemplateNode.proxmox_connection_id} nodeName={selectedTemplateNode.node_name} />
          </div>
        )}

        <div className="cloudinit-form-grid">
          <label className="cloudinit-field">
            <span>VMID opcional</span>
            <input
              type="number"
              min="1"
              value={templateForm.vmid}
              onChange={(event) => onChange('vmid', event.target.value)}
              placeholder="Automático"
              disabled={!templateWriteAllowed || savingTemplate}
            />
          </label>

          <label className="cloudinit-field">
            <span>Bridge</span>
            <input
              type="text"
              value={templateForm.bridge}
              onChange={(event) => onChange('bridge', event.target.value)}
              placeholder="vmbr0"
              disabled={!templateWriteAllowed || savingTemplate}
            />
          </label>

          <label className="cloudinit-field">
            <span>CPU cores</span>
            <input
              type="number"
              min="1"
              value={templateForm.cpu_cores}
              onChange={(event) => onChange('cpu_cores', event.target.value)}
              disabled={!templateWriteAllowed || savingTemplate}
              required
            />
          </label>

          <label className="cloudinit-field">
            <span>Memory MB</span>
            <input
              type="number"
              min="512"
              value={templateForm.memory_mb}
              onChange={(event) => onChange('memory_mb', event.target.value)}
              disabled={!templateWriteAllowed || savingTemplate}
              required
            />
          </label>
        </div>

        <div className="cloudinit-card-note">
          <Sparkles size={14} />
          <span>O backend usa o SSH do node para executar o fluxo `qm create`, `qm importdisk` e `qm template`.</span>
        </div>

        <div className="cloudinit-form-footer">
          <div className="cloudinit-form-hint">
            <KeyRound size={14} />
            A conexão é inferida a partir do node selecionado.
          </div>
          <div className="cloudinit-card-action-group">
            <button type="button" className="btn btn-secondary" onClick={onClose} disabled={savingTemplate}>
              Cancelar
            </button>
            <button type="submit" className="btn btn-primary" disabled={!templateWriteAllowed || savingTemplate}>
              {savingTemplate ? 'Enviando...' : 'Criar template'}
            </button>
          </div>
        </div>
      </form>
    </ModalShell>
  );
}

function UserFormModal({
  userForm,
  savingUser,
  onClose,
  onSubmit,
  onChange,
}) {
  return (
    <ModalShell
      title="Cadastrar usuário"
      subtitle="Crie um perfil reutilizável com username e chaves SSH para aplicar no deployment."
      onClose={onClose}
    >
      <form className="cloudinit-form-card" onSubmit={onSubmit}>
        <div className="cloudinit-form-grid">
          <label className="cloudinit-field">
            <span>Nome</span>
            <input
              type="text"
              value={userForm.name}
              onChange={(event) => onChange('name', event.target.value)}
              placeholder="Equipe de app"
              disabled={savingUser}
              required
            />
          </label>

          <label className="cloudinit-field">
            <span>Username</span>
            <input
              type="text"
              value={userForm.username}
              onChange={(event) => onChange('username', event.target.value)}
              placeholder="ubuntu"
              disabled={savingUser}
              required
            />
          </label>
        </div>

        <label className="cloudinit-field">
          <span>SSH keys</span>
          <textarea
            value={userForm.ssh_keys}
            onChange={(event) => onChange('ssh_keys', event.target.value)}
            placeholder="Uma chave por linha"
            disabled={savingUser}
          />
        </label>

        <label className="cloudinit-checkbox-field">
          <input
            type="checkbox"
            checked={Boolean(userForm.is_default)}
            onChange={(event) => onChange('is_default', event.target.checked)}
            disabled={savingUser}
          />
          <div>
            <strong>Sempre adicionar aos deployments</strong>
            <span>O perfil entra automaticamente em todos os novos deployments.</span>
          </div>
        </label>

        <div className="cloudinit-form-footer">
          <div className="cloudinit-form-hint">
            <KeyRound size={14} />
            O perfil pode ser selecionado depois no modal de deployment.
          </div>
          <div className="cloudinit-card-action-group">
            <button type="button" className="btn btn-secondary" onClick={onClose} disabled={savingUser}>
              Cancelar
            </button>
            <button type="submit" className="btn btn-primary" disabled={savingUser}>
              {savingUser ? 'Salvando...' : 'Cadastrar usuário'}
            </button>
          </div>
        </div>
      </form>
    </ModalShell>
  );
}

function DeploymentFormModal({
  deploymentForm,
  deploymentStorages,
  deploymentSourceVolumeOptions,
  deploymentBridgeOptions,
  deploymentPoolOptions,
  users,
  defaultUserIds,
  selectedDeploymentUserIds,
  nodes,
  connectionById,
  selectedDeployNode,
  savingDeployment,
  deployAllowed,
  onClose,
  onSubmit,
  onChange,
}) {
  const [currentStep, setCurrentStep] = useState(0);
  const [stepError, setStepError] = useState('');
  const [userDropdownOpen, setUserDropdownOpen] = useState(false);
  const connectionLabel = selectedDeployNode ? connectionById.get(selectedDeployNode.proxmox_connection_id)?.name || selectedDeployNode.proxmox_connection_id : '';
  const steps = [
    { label: 'Origem', hint: 'Nome, node e imagem' },
    { label: 'Recursos', hint: 'VMID, storage e rede' },
    { label: 'Acesso', hint: 'Usuários e credenciais' },
    { label: 'Revisão', hint: 'Conferência final' },
  ];

  const validateStep = (stepIndex) => {
    if (stepIndex === 0) {
      if (!deploymentForm.name.trim()) return 'Informe o nome da VM.';
      if (!selectedDeployNode) return 'Selecione o node onde a VM será criada.';
      if (!deploymentForm.source_storage_id) return 'Selecione o storage de origem.';
      if (!deploymentForm.source_volume_id) return 'Selecione o volume de origem.';
    }
    if (stepIndex === 1) {
      if (!deploymentForm.vmid) return 'Informe o VMID.';
      if (!deploymentForm.target_storage_id) return 'Selecione o storage de destino.';
      if (!deploymentForm.bridge) return 'Selecione a bridge ou VNet.';
      if (Number(deploymentForm.cpu_cores) < 1) return 'CPU precisa ser maior que zero.';
      if (Number(deploymentForm.memory_mb) < 512) return 'Memória precisa ter pelo menos 512 MB.';
      if (Number(deploymentForm.disk_gb) < 1) return 'Disco precisa ser maior que zero.';
    }
    if (stepIndex === 2 && !deploymentForm.username.trim()) {
      return 'Informe o username do cloud-init.';
    }
    return '';
  };

  const goToNextStep = () => {
    const errorMessage = validateStep(currentStep);
    if (errorMessage) {
      setStepError(errorMessage);
      return;
    }
    setStepError('');
    setCurrentStep((step) => Math.min(step + 1, steps.length - 1));
  };

  const goToPreviousStep = () => {
    setStepError('');
    setCurrentStep((step) => Math.max(step - 1, 0));
  };

  const handleWizardSubmit = (event) => {
    const invalidStep = [0, 1, 2].find((stepIndex) => validateStep(stepIndex));
    if (invalidStep !== undefined) {
      event.preventDefault();
      setCurrentStep(invalidStep);
      setStepError(validateStep(invalidStep));
      return;
    }
    onSubmit(event);
  };

  const selectedUsers = users.filter((user) => selectedDeploymentUserIds.includes(user.id));
  const selectedUserCount = selectedUsers.length;
  const selectedUserPreview = selectedUsers
    .slice(0, 3)
    .map((user) => user.name)
    .join(', ');

  const toggleDeploymentUser = (userId) => {
    if (defaultUserIds.includes(userId)) {
      return;
    }

    const next = new Set(deploymentForm.user_ids || []);
    if (next.has(userId)) {
      next.delete(userId);
    } else {
      next.add(userId);
    }
    onChange('user_ids', Array.from(next));
  };

  const reviewItems = [
    ['VM', deploymentForm.name || '-'],
    ['VMID', deploymentForm.vmid || '-'],
    ['Node', selectedDeployNode?.node_name || selectedDeployNode?.name || '-'],
    ['Origem', deploymentForm.source_storage_id && deploymentForm.source_volume_id ? `${deploymentForm.source_storage_id} / ${deploymentForm.source_volume_id}` : '-'],
    ['Destino', deploymentForm.target_storage_id || '-'],
    ['Rede', deploymentForm.bridge || 'vmbr0'],
    ['Recursos', `${deploymentForm.cpu_cores} CPU / ${deploymentForm.memory_mb} MB / ${deploymentForm.disk_gb} GB`],
    ['Cloud-init user', deploymentForm.username || '-'],
    ['Perfis', selectedUsers.length > 0 ? selectedUsers.map((user) => user.name).join(', ') : 'Nenhum perfil extra'],
  ];

  return (
    <ModalShell
      title="Novo deployment"
      subtitle="Crie a VM passo a passo para evitar combinações inválidas de node, volume, storage e acesso."
      onClose={onClose}
    >
      <form className="cloudinit-form-card cloudinit-wizard-form" onSubmit={handleWizardSubmit}>
        <div className="cloudinit-wizard-steps">
          {steps.map((step, index) => (
            <button
              key={step.label}
              type="button"
              className={`cloudinit-wizard-step ${index === currentStep ? 'active' : ''} ${index < currentStep ? 'complete' : ''}`}
              onClick={() => {
                if (index <= currentStep) {
                  setStepError('');
                  setCurrentStep(index);
                }
              }}
            >
              <span>{index + 1}</span>
              <strong>{step.label}</strong>
              <small>{step.hint}</small>
            </button>
          ))}
        </div>

        {selectedDeployNode && (
          <div className="cloudinit-field">
            <ExecutorBadge connectionId={selectedDeployNode.proxmox_connection_id} nodeName={selectedDeployNode.node_name} />
          </div>
        )}

        {stepError && (
          <div className="cloudinit-wizard-error">
            <AlertCircle size={15} />
            {stepError}
          </div>
        )}

        <div className="cloudinit-wizard-body">
          {currentStep === 0 && (
            <div className="cloudinit-wizard-panel">
              <div className="cloudinit-form-grid">
                <label className="cloudinit-field">
                  <span>VM name</span>
                  <input
                    type="text"
                    value={deploymentForm.name}
                    onChange={(event) => onChange('name', event.target.value)}
                    placeholder="app-01"
                    disabled={!deployAllowed || savingDeployment}
                    required
                  />
                </label>

                <label className="cloudinit-field">
                  <span>Node</span>
                  <select
                    value={deploymentForm.node_id}
                    onChange={(event) => onChange('node_id', event.target.value)}
                    disabled={!deployAllowed || savingDeployment}
                    required
                  >
                    <option value="">Selecione</option>
                    {nodes.map((node) => (
                      <option key={node.id} value={node.id}>
                        {node.node_name || node.name}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="cloudinit-field">
                  <span>Connection</span>
                  <input type="text" value={connectionLabel || '-'} disabled />
                </label>

                <label className="cloudinit-field">
                  <span>Source storage</span>
                  <select
                    value={deploymentForm.source_storage_id}
                    onChange={(event) => onChange('source_storage_id', event.target.value)}
                    disabled={!deployAllowed || savingDeployment || !deploymentForm.node_id}
                    required
                  >
                    <option value="">{deploymentForm.node_id ? 'Selecione' : 'Selecione um node primeiro'}</option>
                    {deploymentStorages.map((storage) => (
                      <option key={storage.storage || storage.id} value={storage.storage || storage.id}>
                        {storage.storage || storage.id} {storage.content ? `(${storage.content})` : ''}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="cloudinit-field cloudinit-field-wide">
                  <span>Source volume</span>
                  <select
                    value={deploymentForm.source_volume_id}
                    onChange={(event) => onChange('source_volume_id', event.target.value)}
                    disabled={!deployAllowed || savingDeployment || !deploymentForm.source_storage_id}
                    required
                  >
                    <option value="">
                      {deploymentForm.source_storage_id
                        ? 'Selecione um volume'
                        : 'Selecione o storage de origem primeiro'}
                    </option>
                    {deploymentSourceVolumeOptions.map((volume) => (
                      <option key={volume.volid} value={volume.volid}>
                        {volume.label}
                      </option>
                    ))}
                  </select>
                  {!deploymentForm.source_storage_id ? (
                    <span className="cloudinit-field-help">Escolha o node e o storage de origem para carregar os volumes.</span>
                  ) : deploymentSourceVolumeOptions.length === 0 ? (
                    <span className="cloudinit-field-help">Nenhum volume QCOW2 ou RAW encontrado nesse storage.</span>
                  ) : null}
                </label>
              </div>
            </div>
          )}

          {currentStep === 1 && (
            <div className="cloudinit-wizard-panel">
              <div className="cloudinit-form-grid">
                <label className="cloudinit-field">
                  <span>VMID</span>
                  <input
                    type="number"
                    min="1"
                    value={deploymentForm.vmid}
                    onChange={(event) => onChange('vmid', event.target.value)}
                    placeholder="1201"
                    disabled={!deployAllowed || savingDeployment}
                    required
                  />
                </label>

                <label className="cloudinit-field">
                  <span>Target storage</span>
                  <select
                    value={deploymentForm.target_storage_id}
                    onChange={(event) => onChange('target_storage_id', event.target.value)}
                    disabled={!deployAllowed || savingDeployment || !deploymentForm.node_id}
                    required
                  >
                    <option value="">{deploymentForm.node_id ? 'Selecione' : 'Selecione um node primeiro'}</option>
                    {deploymentStorages.map((storage) => (
                      <option key={storage.storage || storage.id} value={storage.storage || storage.id}>
                        {storage.storage || storage.id} {storage.content ? `(${storage.content})` : ''}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="cloudinit-field">
                  <span>Bridge / VNet</span>
                  <select
                    value={deploymentForm.bridge}
                    onChange={(event) => onChange('bridge', event.target.value)}
                    disabled={!deployAllowed || savingDeployment}
                    required
                  >
                    {deploymentBridgeOptions.length === 0 && <option value="vmbr0">vmbr0</option>}
                    {deploymentBridgeOptions.map((bridge) => (
                      <option key={bridge.value} value={bridge.value}>
                        {bridge.label || bridge.value}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="cloudinit-field">
                  <span>Resource pool</span>
                  <input
                    type="text"
                    value={deploymentForm.resource_pool}
                    onChange={(event) => onChange('resource_pool', event.target.value)}
                    placeholder="Opcional"
                    disabled={!deployAllowed || savingDeployment || !deploymentForm.node_id}
                    list="cloudinit-resource-pool-options"
                  />
                  <datalist id="cloudinit-resource-pool-options">
                    {deploymentPoolOptions.map((pool) => (
                      <option key={pool.pool_id} value={pool.pool_id}>
                        {pool.comment ? `${pool.pool_id} - ${pool.comment}` : pool.pool_id}
                      </option>
                    ))}
                  </datalist>
                </label>

                <label className="cloudinit-field">
                  <span>CPU cores</span>
                  <input
                    type="number"
                    min="1"
                    value={deploymentForm.cpu_cores}
                    onChange={(event) => onChange('cpu_cores', event.target.value)}
                    disabled={!deployAllowed || savingDeployment}
                    required
                  />
                </label>

                <label className="cloudinit-field">
                  <span>Memory MB</span>
                  <input
                    type="number"
                    min="512"
                    value={deploymentForm.memory_mb}
                    onChange={(event) => onChange('memory_mb', event.target.value)}
                    disabled={!deployAllowed || savingDeployment}
                    required
                  />
                </label>

                <label className="cloudinit-field">
                  <span>Disk GB</span>
                  <input
                    type="number"
                    min="1"
                    value={deploymentForm.disk_gb}
                    onChange={(event) => onChange('disk_gb', event.target.value)}
                    disabled={!deployAllowed || savingDeployment}
                    required
                  />
                </label>
              </div>
            </div>
          )}

          {currentStep === 2 && (
            <div className="cloudinit-wizard-panel">
              <div className="cloudinit-field cloudinit-field-wide cloudinit-user-dropdown-field">
                <span>Perfis de usuário</span>
                <div className={`cloudinit-user-dropdown ${userDropdownOpen ? 'open' : ''}`}>
                  <button
                    type="button"
                    className="cloudinit-user-dropdown-trigger"
                    onClick={() => setUserDropdownOpen((current) => !current)}
                    disabled={!deployAllowed || savingDeployment || users.length === 0}
                    aria-expanded={userDropdownOpen}
                    aria-haspopup="listbox"
                  >
                    <div className="cloudinit-user-dropdown-trigger-copy">
                      <strong>
                        {selectedUserCount > 0
                          ? `${selectedUserCount} usuário${selectedUserCount > 1 ? 's' : ''} selecionado${selectedUserCount > 1 ? 's' : ''}`
                          : 'Selecionar usuários'}
                      </strong>
                      <span>
                        {selectedUserCount > 0
                          ? selectedUserPreview
                          : 'Os perfis default entram automaticamente e não podem ser removidos.'}
                      </span>
                    </div>
                    <div className="cloudinit-user-dropdown-trigger-meta">
                      {selectedUserCount > 0 ? (
                        <div className="cloudinit-user-count-badge">{selectedUserCount}</div>
                      ) : (
                        <div className="cloudinit-user-count-badge muted">0</div>
                      )}
                      <ChevronDown size={16} className="cloudinit-user-dropdown-chevron" />
                    </div>
                  </button>

                  {userDropdownOpen && (
                    <div className="cloudinit-user-dropdown-panel" role="listbox" aria-multiselectable="true">
                      <div className="cloudinit-user-dropdown-panel-header">
                        <div>
                          <strong>Usuários do deployment</strong>
                          <span>Selecione um ou mais perfis. Os defaults permanecem fixos.</span>
                        </div>
                        <button
                          type="button"
                          className="cloudinit-user-dropdown-close"
                          onClick={() => setUserDropdownOpen(false)}
                          aria-label="Fechar lista de usuários"
                        >
                          <X size={14} />
                        </button>
                      </div>

                      <div className="cloudinit-user-dropdown-list">
                        {users.length === 0 ? (
                          <div className="cloudinit-user-dropdown-empty">Nenhum usuário cadastrado.</div>
                        ) : (
                          users.map((user) => {
                            const isDefault = Boolean(user.is_default && user.status === 'active');
                            const checked = selectedDeploymentUserIds.includes(user.id);

                            return (
                              <button
                                key={user.id}
                                type="button"
                                className={`cloudinit-user-dropdown-option ${checked ? 'selected' : ''} ${isDefault ? 'default' : ''}`}
                                onClick={() => toggleDeploymentUser(user.id)}
                                disabled={!deployAllowed || savingDeployment || isDefault}
                                role="option"
                                aria-selected={checked}
                              >
                                <div className="cloudinit-user-dropdown-option-main">
                                  <div className="cloudinit-user-dropdown-option-copy">
                                    <strong>{user.name}</strong>
                                    <span>{user.username}</span>
                                  </div>
                                  <div className="cloudinit-user-dropdown-option-meta">
                                    <span>{Array.isArray(user.ssh_keys) ? `${user.ssh_keys.length} chave(s)` : '0 chaves'}</span>
                                    {isDefault && <span className="cloudinit-form-badge">Default</span>}
                                  </div>
                                </div>
                                <div className="cloudinit-user-dropdown-option-check">
                                  {checked ? <Check size={14} /> : null}
                                </div>
                              </button>
                            );
                          })
                        )}
                      </div>

                      <div className="cloudinit-user-dropdown-panel-footer">
                        <span>
                          {selectedUserCount > 0
                            ? `${selectedUserCount} selecionado${selectedUserCount > 1 ? 's' : ''}`
                            : 'Nenhum usuário extra selecionado'}
                        </span>
                        <button type="button" className="btn btn-secondary btn-sm" onClick={() => setUserDropdownOpen(false)}>
                          Concluir
                        </button>
                      </div>
                    </div>
                  )}
                </div>
                <span className="cloudinit-field-help">
                  Clique para abrir o seletor e marque quantos perfis quiser. Os perfis default ficam sempre inclusos.
                </span>
              </div>

              <div className="cloudinit-form-grid">
                <label className="cloudinit-field">
                  <span>Username do cloud-init</span>
                  <input
                    type="text"
                    value={deploymentForm.username}
                    onChange={(event) => onChange('username', event.target.value)}
                    disabled={!deployAllowed || savingDeployment}
                    required
                  />
                </label>

                <label className="cloudinit-field">
                  <span>Password</span>
                  <input
                    type="password"
                    value={deploymentForm.password}
                    onChange={(event) => onChange('password', event.target.value)}
                    placeholder="Opcional"
                    disabled={!deployAllowed || savingDeployment}
                  />
                </label>
              </div>

              <label className="cloudinit-field">
                <span>SSH keys</span>
                <textarea
                  value={deploymentForm.ssh_keys}
                  onChange={(event) => onChange('ssh_keys', event.target.value)}
                  placeholder="Uma chave por linha"
                  disabled={!deployAllowed || savingDeployment}
                />
              </label>
            </div>
          )}

          {currentStep === 3 && (
            <div className="cloudinit-wizard-panel">
              <div className="cloudinit-wizard-review">
                {reviewItems.map(([label, value]) => (
                  <div key={label} className="cloudinit-card-metric">
                    <span>{label}</span>
                    <strong className="cloudinit-card-ellipsis">{value}</strong>
                  </div>
                ))}
              </div>
              <div className="cloudinit-card-note">
                <KeyRound size={14} />
                <span>A VM será criada com cloud-init nativo, rede via DHCP e os usuários selecionados.</span>
              </div>
            </div>
          )}
        </div>

        <div className="cloudinit-form-footer">
          <div className="cloudinit-form-hint">
            <KeyRound size={14} />
            Etapa {currentStep + 1} de {steps.length}: {steps[currentStep].hint}
          </div>
          <div className="cloudinit-card-action-group">
            <button type="button" className="btn btn-secondary" onClick={onClose} disabled={savingDeployment}>
              Cancelar
            </button>
            {currentStep > 0 && (
              <button type="button" className="btn btn-secondary" onClick={goToPreviousStep} disabled={savingDeployment}>
                Voltar
              </button>
            )}
            {currentStep < steps.length - 1 ? (
              <button type="button" className="btn btn-primary" onClick={goToNextStep} disabled={!deployAllowed || savingDeployment}>
                Próximo
              </button>
            ) : (
              <button type="submit" className="btn btn-primary" disabled={!deployAllowed || savingDeployment}>
                {savingDeployment ? 'Enviando...' : 'Criar deployment'}
              </button>
            )}
          </div>
        </div>
      </form>
    </ModalShell>
  );
}

export default CloudInitPage;
