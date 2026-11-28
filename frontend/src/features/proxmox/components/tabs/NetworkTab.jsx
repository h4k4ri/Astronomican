import React from 'react';
import { Check, Undo2 } from 'lucide-react';
import { useActionCatalog } from '../../../../shared/hooks/useActionCatalog';
import ActionButton from '../../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../../shared/components/actions/ResourceTable';

function NetworkTab({ nodeId, connectionId }) {
  const catalog = useActionCatalog();
  const target = { type: 'node', id: nodeId, connectionId };
  return (
    <>
      <div className="px-action-bar">
        <ActionButton catalog={catalog} target={target} actionKey="node.network.apply" icon={Check} className="btn btn-primary btn-sm" />
        <ActionButton catalog={catalog} target={target} actionKey="node.network.revert" icon={Undo2} quick />
      </div>
      <ResourceTable
        catalog={catalog}
        target={target}
        readPath="/network"
        title="Interfaces"
        rowKey={(i) => i.iface}
        columns={[
          { key: 'iface', label: 'Interface', render: (i) => <code>{i.iface}</code> },
          { key: 'type', label: 'Tipo', render: (i) => <span className="badge badge-info">{i.type}</span> },
          { key: 'active', label: 'Ativa', render: (i) => <span className={`badge ${i.active ? 'badge-success' : 'badge-secondary'}`}>{i.active ? 'sim' : 'não'}</span> },
          { key: 'cidr', label: 'Endereço', render: (i) => <code>{i.cidr || i.address || '—'}</code> },
          { key: 'gateway', label: 'Gateway' },
          { key: 'bridge_ports', label: 'Portas' },
          { key: 'comments', label: 'Comentário' },
        ]}
        create={{ action: 'node.network.create', initialParams: { autostart: 1 }, label: 'Nova interface' }}
        update={{ action: 'node.network.update', path: (i) => ({ iface: i.iface }), initialParams: (i) => ({ type: i.type }) }}
        remove={{ action: 'node.network.delete', path: (i) => ({ iface: i.iface }), confirmText: (i) => i.iface }}
        emptyText="Nenhuma interface encontrada."
      />
      <p className="text-muted text-sm">Alterações ficam pendentes no Proxmox até você clicar em “Aplicar rede”.</p>
    </>
  );
}

export default NetworkTab;
