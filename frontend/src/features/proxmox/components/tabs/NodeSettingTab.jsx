import React, { useCallback, useEffect, useState } from 'react';
import { Globe, Clock, Pencil, RefreshCw } from 'lucide-react';
import { pveService } from '../../../../shared/services/pveService';
import { useActionCatalog } from '../../../../shared/hooks/useActionCatalog';
import ActionButton from '../../../../shared/components/actions/ActionButton';
import { Section, KeyValue, Loading, EmptyState } from '../../../../shared/components/ui';

const fmtEpoch = (v) => (v ? new Date(Number(v) * 1000).toLocaleString() : undefined);

// One editable node setting read from Proxmox (DNS or time).
const KINDS = {
  dns: {
    title: 'DNS do host',
    icon: Globe,
    path: '/dns',
    action: 'node.dns.update',
    rows: (d) => [
      ['Domínio de busca', d.search],
      ['DNS primário', d.dns1],
      ['DNS secundário', d.dns2],
      ['DNS terciário', d.dns3],
    ],
    initial: (d) => ({ search: d.search, dns1: d.dns1, dns2: d.dns2, dns3: d.dns3 }),
  },
  time: {
    title: 'Data e hora',
    icon: Clock,
    path: '/time',
    action: 'node.time.update',
    rows: (d) => [
      ['Fuso horário', d.timezone],
      ['Hora local', fmtEpoch(d.localtime)],
      ['UTC', d.time ? new Date(Number(d.time) * 1000).toISOString().replace('T', ' ').slice(0, 19) : undefined],
    ],
    initial: (d) => ({ timezone: d.timezone }),
  },
};

function NodeSettingTab({ kind, nodeId, connectionId }) {
  const spec = KINDS[kind];
  const catalog = useActionCatalog();
  const target = { type: 'node', id: nodeId, connectionId };
  const [data, setData] = useState(null);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setError('');
    try {
      setData(await pveService.readNode(nodeId, spec.path));
    } catch (err) {
      setError(err.message || 'Falha ao carregar');
    }
  }, [nodeId, spec.path]);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <Section
      icon={spec.icon}
      title={spec.title}
      actions={
        <>
          <button type="button" className="btn btn-secondary btn-sm" onClick={load} title="Recarregar" aria-label="Recarregar">
            <RefreshCw size={14} />
          </button>
          {data && (
            <ActionButton catalog={catalog} target={target} actionKey={spec.action} icon={Pencil} label="Editar"
              initialParams={spec.initial(data)} onDone={load} />
          )}
        </>
      }
    >
      {error ? (
        <EmptyState icon={spec.icon} title="Não foi possível ler do Proxmox" description={error} />
      ) : !data ? (
        <Loading />
      ) : (
        <KeyValue items={spec.rows(data)} />
      )}
    </Section>
  );
}

export default NodeSettingTab;
