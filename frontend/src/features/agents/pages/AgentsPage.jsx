import React, { useCallback, useEffect, useState } from 'react';
import { Cpu, KeyRound, ListChecks, ShieldCheck } from 'lucide-react';
import { PageHeader, Tabs, Section } from '../../../shared/components/ui';
import { agentsService } from '../services/agentsService';
import AgentsList from '../components/AgentsList';
import EnrollmentSection from '../components/EnrollmentSection';
import AgentJobsTable from '../components/AgentJobsTable';
import '../../../shared/components/actions/actions.css';
import './AgentsPage.css';

const SECTIONS = [
  { id: 'agents', label: 'Agentes', icon: Cpu },
  { id: 'enroll', label: 'Inscrição', icon: KeyRound },
  { id: 'jobs', label: 'Jobs recentes', icon: ListChecks },
];

function AgentsPage() {
  const [section, setSection] = useState('agents');
  const [ca, setCa] = useState(null);
  const [caError, setCaError] = useState('');

  const loadCa = useCallback(() => {
    agentsService.ca().then(setCa).catch((e) => setCaError(e.message));
  }, []);
  useEffect(() => { loadCa(); }, [loadCa]);

  return (
    <div className="page">
      <PageHeader
        icon={Cpu}
        title="Agents"
        subtitle="Agente instalado em cada nó Proxmox: imagens e deploy de VMs sem SSH. O agente conecta de saída no Astronomican por gRPC com mTLS."
      />
      {ca && (
        <Section icon={ShieldCheck} title="CA dos agentes" subtitle="Os agentes só confiam no Astronomican se a CA bater com este fingerprint.">
          <div className="agents-kv">
            <span className="text-muted">Fingerprint</span><code className="agents-mono">{ca.fingerprint}</code>
            <span className="text-muted">Endereço do gateway</span><code>{ca.server}</code>
            <span className="text-muted">Validade da CA</span><span>{new Date(ca.not_after).toLocaleDateString()}</span>
          </div>
        </Section>
      )}
      {caError && <div className="error-message">{caError}</div>}

      <Tabs items={SECTIONS} value={section} onChange={setSection} />
      {section === 'agents' && <AgentsList />}
      {section === 'enroll' && <EnrollmentSection ca={ca} />}
      {section === 'jobs' && (
        <Section icon={ListChecks} title="Jobs recentes" subtitle="Tudo que foi despachado para os agentes (deploys, templates, cache de imagens).">
          <AgentJobsTable />
        </Section>
      )}
    </div>
  );
}

export default AgentsPage;
