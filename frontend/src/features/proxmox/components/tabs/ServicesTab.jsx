import React from 'react';
import { Play, Square, RotateCw, RefreshCcw } from 'lucide-react';
import { useActionCatalog } from '../../../../shared/hooks/useActionCatalog';
import ActionButton from '../../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../../shared/components/actions/ResourceTable';

const STATE_BADGE = { running: 'badge-success', active: 'badge-success', dead: 'badge-secondary', failed: 'badge-danger' };

function ServicesTab({ nodeId, connectionId }) {
  const catalog = useActionCatalog();
  const target = { type: 'node', id: nodeId, connectionId };
  const name = (s) => s.service || s.name;

  return (
    <ResourceTable
      catalog={catalog}
      target={target}
      readPath="/services"
      title="Serviços do host"
      rowKey={name}
      columns={[
        { key: 'name', label: 'Serviço', render: (s) => <code>{name(s)}</code> },
        { key: 'desc', label: 'Descrição' },
        {
          key: 'state',
          label: 'Estado',
          render: (s) => <span className={`badge ${STATE_BADGE[s.state] || 'badge-warning'}`}>{s.state || s['active-state'] || '—'}</span>,
        },
        { key: 'unit-state', label: 'Inicialização' },
      ]}
      rowActions={(s, reload) => {
        const running = s.state === 'running' || s['active-state'] === 'active';
        const common = { catalog, target, path: { service: name(s) }, label: null, onDone: reload };
        return (
          <>
            {!running && <ActionButton {...common} actionKey="node.service.start" icon={Play} quick />}
            {running && <ActionButton {...common} actionKey="node.service.stop" icon={Square} />}
            <ActionButton {...common} actionKey="node.service.restart" icon={RotateCw} />
            {running && <ActionButton {...common} actionKey="node.service.reload" icon={RefreshCcw} quick />}
          </>
        );
      }}
      emptyText="Nenhum serviço encontrado."
    />
  );
}

export default ServicesTab;
