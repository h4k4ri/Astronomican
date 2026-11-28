import React, { useCallback, useEffect, useState } from 'react';
import { ShieldCheck, ScrollText, Settings2, RefreshCw } from 'lucide-react';
import { pveService } from '../../../../shared/services/pveService';
import { useActionCatalog } from '../../../../shared/hooks/useActionCatalog';
import ActionButton from '../../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../../shared/components/actions/ResourceTable';
import { Section, KeyValue, EmptyState, Loading, useToast } from '../../../../shared/components/ui';
import { notifyLoadError } from '../../../../shared/utils/loadError';

const ACTION_BADGE = { ACCEPT: 'badge-success', DROP: 'badge-danger', REJECT: 'badge-warning' };

export const firewallRuleColumns = [
  { key: 'pos', label: '#' },
  { key: 'type', label: 'Direção', render: (r) => <span className="badge badge-info">{r.type}</span> },
  { key: 'action', label: 'Ação', render: (r) => <span className={`badge ${ACTION_BADGE[r.action] || 'badge-secondary'}`}>{r.action}</span> },
  { key: 'macro', label: 'Macro' },
  { key: 'proto', label: 'Proto' },
  { key: 'source', label: 'Origem', render: (r) => (r.source ? <code>{r.source}</code> : '—') },
  { key: 'dest', label: 'Destino', render: (r) => (r.dest ? <code>{r.dest}</code> : '—') },
  { key: 'dport', label: 'Porta' },
  { key: 'enable', label: 'Ativa', render: (r) => (r.enable ? 'sim' : 'não') },
  { key: 'comment', label: 'Comentário' },
];

function FirewallTab({ nodeId, connectionId }) {
  const catalog = useActionCatalog();
  const target = { type: 'node', id: nodeId, connectionId };
  const [options, setOptions] = useState(null);
  const [log, setLog] = useState(null);
  const toast = useToast();

  const loadExtras = useCallback(() => {
    pveService.readNode(nodeId, '/firewall/options').then(setOptions).catch((err) => {
      notifyLoadError(toast, 'as opções do firewall', err);
      setOptions({});
    });
    pveService.readNode(nodeId, '/firewall/log', { limit: 100 }).then((d) => setLog(Array.isArray(d) ? d : [])).catch((err) => {
      notifyLoadError(toast, 'o log do firewall', err);
      setLog([]);
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nodeId]);

  useEffect(() => {
    loadExtras();
  }, [loadExtras]);

  return (
    <>
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/firewall/rules"
        title="Regras do firewall do nó"
        rowKey={(r) => r.pos}
        columns={firewallRuleColumns}
        create={{ action: 'firewall.node.rule.create', initialParams: { type: 'in', action: 'ACCEPT', enable: 1 }, label: 'Nova regra' }}
        update={{ action: 'firewall.node.rule.update', path: (r) => ({ pos: r.pos }) }}
        remove={{ action: 'firewall.node.rule.delete', path: (r) => ({ pos: r.pos }) }}
        emptyText="Nenhuma regra neste nó."
      />

      <Section
        icon={Settings2}
        title="Opções"
        actions={<ActionButton catalog={catalog} target={target} actionKey="firewall.node.options.update" icon={ShieldCheck} label="Editar" onDone={loadExtras} />}
      >
        {!options ? <Loading /> : Object.keys(options).length === 0 ? (
          <p className="text-muted text-sm">Usando os padrões do Proxmox.</p>
        ) : (
          <KeyValue items={Object.entries(options).filter(([k]) => k !== 'digest').map(([k, v]) => [k, String(v)])} />
        )}
      </Section>

      <Section
        icon={ScrollText}
        title="Log"
        actions={
          <button type="button" className="btn btn-secondary btn-sm" onClick={loadExtras} aria-label="Recarregar log">
            <RefreshCw size={14} />
          </button>
        }
      >
        {!log ? <Loading /> : log.length === 0 ? (
          <EmptyState icon={ScrollText} title="Sem entradas" description="O log aparece quando há regras com logging ativo." />
        ) : (
          <pre className="log-output">{log.map((l) => l.t).join('\n')}</pre>
        )}
      </Section>
    </>
  );
}

export default FirewallTab;
