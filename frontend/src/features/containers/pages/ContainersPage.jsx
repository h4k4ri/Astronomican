import React, { useState } from 'react';
import { Container, Box, Plus, Package, ListChecks } from 'lucide-react';
import { PageHeader, Tabs } from '../../../shared/components/ui';
import { useActionCatalog } from '../../../shared/hooks/useActionCatalog';
import ContainersList from '../components/ContainersList';
import DeployWizard from '../components/DeployWizard';
import TemplatesSection from '../components/TemplatesSection';
import JobsPanel from '../components/JobsPanel';
import { useContainerJobs } from '../hooks/useContainerJobs';
import './ContainersPage.css';

function ContainersPage() {
  const catalog = useActionCatalog();
  const { jobs, add, update, clearFinished } = useContainerJobs();
  const [tab, setTab] = useState('list');
  const [refreshKey, setRefreshKey] = useState(0);
  const active = jobs.filter((j) => j.state === 'running' || j.state === 'pending').length;

  const updateJob = (id, patch) => {
    update(id, patch);
    // A finished creation changes the list.
    if (patch.state === 'ok' || patch.state === 'failed') setRefreshKey((k) => k + 1);
  };

  return (
    <div className="page ct-page">
      <PageHeader
        icon={Container}
        title="Containers"
        subtitle="Templates, criação em massa e operação de containers LXC em todos os clusters."
        actions={
          catalog.can('lxc.create') && tab !== 'new' && (
            <button type="button" className="btn btn-primary" onClick={() => setTab('new')}>
              <Plus size={16} /> Novo container
            </button>
          )
        }
      />
      <Tabs
        className="mb-4"
        value={tab}
        onChange={setTab}
        items={[
          { id: 'list', label: 'Containers', icon: Box },
          { id: 'new', label: 'Novo container', icon: Plus },
          { id: 'templates', label: 'Templates', icon: Package },
          { id: 'jobs', label: 'Tarefas', icon: ListChecks, count: active || undefined },
        ]}
      />
      {tab === 'list' && <ContainersList catalog={catalog} refreshKey={refreshKey} />}
      {tab === 'new' && <DeployWizard catalog={catalog} onJob={add} onJobUpdate={updateJob} onDeployed={() => setTab('jobs')} />}
      {tab === 'templates' && <TemplatesSection catalog={catalog} onJob={add} />}
      {tab === 'jobs' && <JobsPanel jobs={jobs} onUpdate={updateJob} onClear={clearFinished} />}
    </div>
  );
}

export default ContainersPage;
