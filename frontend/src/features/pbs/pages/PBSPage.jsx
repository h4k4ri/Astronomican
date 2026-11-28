import React, { useCallback, useEffect, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { Archive, Briefcase, Compass, HardDriveDownload, ListChecks, Plug, Zap } from 'lucide-react';
import { PageHeader, Tabs, Loading } from '../../../shared/components/ui';
import { usePbsCatalog } from '../hooks/usePbsCatalog';
import { pbsService, pbsTarget } from '../services/pbsService';
import ConnectionsSection from '../components/ConnectionsSection';
import DatastoreSection from '../components/DatastoreSection';
import JobsSection from '../components/JobsSection';
import TasksSection from '../components/TasksSection';
import ActionsSection from '../components/ActionsSection';
import ExplorerSection from '../components/ExplorerSection';
import '../../../shared/components/actions/actions.css';
import './PBSPage.css';

const SECTIONS = [
  { id: 'datastores', label: 'Datastores', icon: Archive },
  { id: 'jobs', label: 'Jobs', icon: Briefcase },
  { id: 'tasks', label: 'Tarefas', icon: ListChecks },
  { id: 'actions', label: 'Ações', icon: Zap },
  { id: 'explorer', label: 'Explorador da API', icon: Compass },
  { id: 'connections', label: 'Conexões', icon: Plug },
];

const LAST_KEY = 'astronomican.pbs.lastConnection';

function remember(id) {
  try {
    window.localStorage.setItem(LAST_KEY, id);
  } catch {
    // Storage unavailable: the page just picks the first connection.
  }
}

function recall() {
  try {
    return window.localStorage.getItem(LAST_KEY) || '';
  } catch {
    return '';
  }
}

function PBSPage() {
  const { connectionId, section } = useParams();
  const navigate = useNavigate();
  const catalog = usePbsCatalog();
  const [connections, setConnections] = useState(null);
  const [error, setError] = useState('');

  const loadConnections = useCallback(() => {
    pbsService
      .listConnections()
      .then((list) => setConnections(Array.isArray(list) ? list : []))
      .catch((err) => {
        setError(err.message);
        setConnections([]);
      });
  }, []);

  useEffect(() => {
    loadConnections();
  }, [loadConnections]);

  const active = connections?.find((c) => c.id === connectionId)
    || connections?.find((c) => c.id === recall())
    || connections?.[0]
    || null;
  const sectionId = connectionId && SECTIONS.some((s) => s.id === section) ? section : connectionId ? 'datastores' : 'connections';

  useEffect(() => {
    if (active) remember(active.id);
  }, [active]);

  if (connections === null || catalog.loading) return <div className="page"><Loading /></div>;

  const go = (id, sec) => navigate(`/pbs/${id}/${sec}`);
  const target = active ? pbsTarget(active.id) : null;
  const props = { catalog, target };

  return (
    <div className="page">
      <PageHeader
        icon={HardDriveDownload}
        title="Backup Server"
        subtitle="Proxmox Backup Server: datastores, snapshots, jobs, fitas e toda a API por ações auditadas."
        actions={connections.length > 0 && (
          <label className="pbs-inline">
            <span className="text-muted text-sm">PBS</span>
            <select className="form-input" value={active?.id || ''} onChange={(e) => go(e.target.value, sectionId === 'connections' ? 'datastores' : sectionId)}>
              {connections.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
            </select>
          </label>
        )}
      />
      {error && <div className="error-message">{error}</div>}
      {catalog.error && <div className="error-message">Catálogo de ações indisponível: {catalog.error}</div>}

      {active && (
        <Tabs
          items={SECTIONS}
          value={sectionId}
          onChange={(id) => (id === 'connections' ? navigate('/pbs') : go(active.id, id))}
        />
      )}

      {(sectionId === 'connections' || !active) && (
        <ConnectionsSection connections={connections} onChanged={loadConnections} onOpen={(c) => go(c.id, 'datastores')} />
      )}
      {active && sectionId === 'datastores' && <DatastoreSection key={active.id} {...props} />}
      {active && sectionId === 'jobs' && <JobsSection key={active.id} {...props} />}
      {active && sectionId === 'tasks' && <TasksSection key={active.id} {...props} />}
      {active && sectionId === 'actions' && <ActionsSection key={active.id} {...props} />}
      {active && sectionId === 'explorer' && <ExplorerSection key={active.id} {...props} />}
    </div>
  );
}

export default PBSPage;
