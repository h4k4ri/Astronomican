import React, { useState } from 'react';
import { Bell, KeyRound, Lock, RefreshCw, Settings2, ShieldOff, ShieldCheck, Trash2, Undo2, Unlock } from 'lucide-react';
import ActionButton from '../../../shared/components/actions/ActionButton';
import ResourceTable from '../../../shared/components/actions/ResourceTable';

const yesNo = (v) => (v ? 'sim' : 'não');
const expiry = (v) => (v ? new Date(v * 1000).toLocaleDateString() : 'nunca');

// PVE access control: users, API tokens, groups, roles, ACL and realms.
export function AccessSection({ catalog, target }) {
  const [tokensOf, setTokensOf] = useState('');
  const common = { catalog, target };
  return (
    <>
      <ResourceTable
        {...common} readPath="/access/users" title="Usuários do Proxmox"
        rowKey={(u) => u.userid}
        columns={[
          { key: 'userid', label: 'Usuário' },
          { key: 'enable', label: 'Ativo', render: (u) => yesNo(u.enable !== 0) },
          { key: 'expire', label: 'Expira', render: (u) => expiry(u.expire) },
          { key: 'groups', label: 'Grupos' },
          { key: 'email', label: 'E-mail' },
          { key: 'comment', label: 'Comentário' },
        ]}
        create={{ action: 'access.user.create', initialParams: { enable: 1 }, label: 'Novo usuário' }}
        update={{
          action: 'access.user.update', path: (u) => ({ userid: u.userid }),
          initialParams: (u) => ({ comment: u.comment, email: u.email, groups: u.groups, enable: u.enable !== 0 ? 1 : 0 }),
        }}
        remove={{ action: 'access.user.delete', path: (u) => ({ userid: u.userid }), confirmText: (u) => u.userid }}
        rowActions={(u, reload) => (
          <>
            <button type="button" className="btn btn-secondary btn-sm" onClick={() => setTokensOf(u.userid)}>tokens</button>
            <ActionButton {...common} actionKey="access.user.password" initialParams={{ userid: u.userid }} icon={KeyRound} label={null} confirmText={u.userid} />
            <ActionButton {...common} actionKey="access.user.unlock-tfa" path={{ userid: u.userid }} icon={Unlock} label={null} quick onDone={reload} />
          </>
        )}
      />
      {tokensOf && (
        <ResourceTable
          {...common} readPath={`/access/users/${tokensOf}/token`} title={`API tokens de ${tokensOf}`}
          rowKey={(t) => t.tokenid}
          columns={[
            { key: 'tokenid', label: 'Token' },
            { key: 'privsep', label: 'Privilégios separados', render: (t) => yesNo(t.privsep) },
            { key: 'expire', label: 'Expira', render: (t) => expiry(t.expire) },
            { key: 'comment', label: 'Comentário' },
          ]}
          create={{ action: 'access.token.create', path: { userid: tokensOf }, initialParams: { privsep: 1 }, label: 'Novo token' }}
          update={{ action: 'access.token.update', path: (t) => ({ userid: tokensOf, tokenid: t.tokenid }), initialParams: (t) => ({ comment: t.comment }) }}
          remove={{ action: 'access.token.delete', path: (t) => ({ userid: tokensOf, tokenid: t.tokenid }), confirmText: (t) => t.tokenid }}
          rowActions={(t, reload) => (
            <ActionButton {...common} actionKey="access.token.regenerate" path={{ userid: tokensOf, tokenid: t.tokenid }} icon={RefreshCw} label={null} confirmText={t.tokenid} onDone={reload} />
          )}
          emptyText="Nenhum token."
        />
      )}
      <ResourceTable
        {...common} readPath="/access/groups" title="Grupos"
        rowKey={(g) => g.groupid}
        columns={[{ key: 'groupid', label: 'Grupo' }, { key: 'users', label: 'Membros' }, { key: 'comment', label: 'Comentário' }]}
        create={{ action: 'access.group.create', label: 'Novo grupo' }}
        update={{ action: 'access.group.update', path: (g) => ({ groupid: g.groupid }), initialParams: (g) => ({ comment: g.comment }) }}
        remove={{ action: 'access.group.delete', path: (g) => ({ groupid: g.groupid }), confirmText: (g) => g.groupid }}
        emptyText="Nenhum grupo."
      />
      <ResourceTable
        {...common} readPath="/access/roles" title="Papéis"
        rowKey={(r) => r.roleid}
        columns={[
          { key: 'roleid', label: 'Papel' },
          { key: 'special', label: 'Embutido', render: (r) => yesNo(r.special) },
          { key: 'privs', label: 'Privilégios' },
        ]}
        create={{ action: 'access.role.create', label: 'Novo papel' }}
        update={{ action: 'access.role.update', path: (r) => ({ roleid: r.roleid }), initialParams: (r) => ({ privs: r.privs }) }}
        remove={{ action: 'access.role.delete', path: (r) => ({ roleid: r.roleid }), confirmText: (r) => r.roleid }}
      />
      <ResourceTable
        {...common} readPath="/access/acl" title="Permissões (ACL)"
        rowKey={(a) => `${a.path}|${a.type}|${a.ugid}|${a.roleid}`}
        columns={[
          { key: 'path', label: 'Caminho' },
          { key: 'type', label: 'Tipo' },
          { key: 'ugid', label: 'Usuário / grupo / token' },
          { key: 'roleid', label: 'Papel' },
          { key: 'propagate', label: 'Propaga', render: (a) => yesNo(a.propagate) },
        ]}
        create={{ action: 'access.acl.grant', initialParams: { path: '/', propagate: 1 }, label: 'Conceder' }}
        rowActions={(a, reload) => (
          <ActionButton
            {...common} actionKey="access.acl.revoke" icon={Trash2} label={null} onDone={reload}
            initialParams={{ path: a.path, roles: a.roleid, [a.type === 'group' ? 'groups' : a.type === 'token' ? 'tokens' : 'users']: a.ugid }}
          />
        )}
        emptyText="Nenhuma ACL."
      />
      <ResourceTable
        {...common} readPath="/access/tfa" title="Autenticação em dois fatores (TFA)"
        transform={(data) => (Array.isArray(data) ? data : []).flatMap((u) => (u.entries || []).map((e) => ({ ...e, userid: u.userid })))}
        rowKey={(e) => `${e.userid}/${e.id}`}
        columns={[
          { key: 'userid', label: 'Usuário' }, { key: 'type', label: 'Tipo' }, { key: 'description', label: 'Descrição' },
          { key: 'enable', label: 'Ativo', render: (e) => yesNo(e.enable !== 0) },
          { key: 'created', label: 'Criado em', render: (e) => (e.created ? new Date(e.created * 1000).toLocaleDateString() : '-') },
        ]}
        create={{ action: 'access.tfa.add', initialParams: { type: 'recovery' }, label: 'Adicionar TFA' }}
        update={{ action: 'access.tfa.update', path: (e) => ({ userid: e.userid, tfaid: e.id }), initialParams: (e) => ({ description: e.description }) }}
        remove={{ action: 'access.tfa.delete', path: (e) => ({ userid: e.userid, tfaid: e.id }), confirmText: (e) => e.userid }}
        emptyText="Nenhum segundo fator cadastrado."
      />
      <ResourceTable
        {...common} readPath="/access/domains" title="Realms de autenticação"
        rowKey={(d) => d.realm}
        columns={[{ key: 'realm', label: 'Realm' }, { key: 'type', label: 'Tipo' }, { key: 'tfa', label: 'TFA' }, { key: 'comment', label: 'Comentário' }]}
        create={{ action: 'access.realm.create', label: 'Novo realm' }}
        update={{ action: 'access.realm.update', path: (d) => ({ realm: d.realm }), initialParams: (d) => ({ comment: d.comment }) }}
        remove={{ action: 'access.realm.delete', path: (d) => ({ realm: d.realm }), confirmText: (d) => d.realm }}
        rowActions={(d, reload) => (
          <ActionButton {...common} actionKey="access.realm.sync" path={{ realm: d.realm }} icon={RefreshCw} label={null} onDone={reload} />
        )}
      />
      <ResourceTable
        {...common} readPath="/cluster/jobs/realm-sync" title="Jobs de sincronização de realm"
        rowKey={(j) => j.id}
        columns={[
          { key: 'id', label: 'Job' }, { key: 'realm', label: 'Realm' }, { key: 'schedule', label: 'Agenda' },
          { key: 'enabled', label: 'Ativo', render: (j) => yesNo(j.enabled !== 0) }, { key: 'comment', label: 'Comentário' },
        ]}
        create={{ action: 'realmsync.create', initialParams: { schedule: '*/30' }, label: 'Novo job' }}
        update={{ action: 'realmsync.update', path: (j) => ({ id: j.id }), initialParams: (j) => ({ schedule: j.schedule }) }}
        remove={{ action: 'realmsync.delete', path: (j) => ({ id: j.id }), confirmText: (j) => j.id }}
        emptyText="Nenhum job."
      />
    </>
  );
}

export function PoolsSection({ catalog, target }) {
  const [pool, setPool] = useState('');
  const common = { catalog, target };
  return (
    <>
      <ResourceTable
        {...common} readPath="/pools" title="Resource pools"
        rowKey={(p) => p.poolid}
        columns={[{ key: 'poolid', label: 'Pool' }, { key: 'comment', label: 'Comentário' }]}
        create={{ action: 'pool.create', label: 'Novo pool' }}
        update={{ action: 'pool.update', path: (p) => ({ poolid: p.poolid }), initialParams: (p) => ({ comment: p.comment }) }}
        remove={{ action: 'pool.delete', path: (p) => ({ poolid: p.poolid }), confirmText: (p) => p.poolid }}
        rowActions={(p) => (
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => setPool(p.poolid)}>membros</button>
        )}
        emptyText="Nenhum pool."
      />
      {pool && (
        <ResourceTable
          {...common} readPath={`/pools/${pool}`} title={`Membros de ${pool}`}
          transform={(data) => data?.members || []}
          rowKey={(m) => m.id}
          columns={[
            { key: 'id', label: 'ID' }, { key: 'type', label: 'Tipo' }, { key: 'name', label: 'Nome', render: (m) => m.name || m.storage || '-' },
            { key: 'node', label: 'Nó' }, { key: 'status', label: 'Status' },
          ]}
          create={{ action: 'pool.update', path: { poolid: pool }, label: 'Adicionar membros' }}
          rowActions={(m, reload) => (
            <ActionButton
              {...common} actionKey="pool.members.remove" path={{ poolid: pool }} icon={Trash2} label={null} onDone={reload}
              initialParams={m.type === 'storage' ? { storage: m.storage } : { vms: String(m.vmid) }}
            />
          )}
          emptyText="Pool vazio."
        />
      )}
    </>
  );
}

// Datacenter settings: options, notifications, metric servers, mappings, CPU models.
export function DatacenterSection({ catalog, target }) {
  const common = { catalog, target };
  const endpointKind = (e) => e.type;
  return (
    <>
      <div className="px-action-bar">
        <ActionButton {...common} actionKey="cluster.options.update" icon={Settings2} />
      </div>
      <ResourceTable
        {...common} readPath="/cluster/notifications/targets" title="Destinos de notificação"
        rowKey={(e) => `${e.type}/${e.name}`}
        columns={[
          { key: 'name', label: 'Nome' }, { key: 'type', label: 'Tipo' },
          { key: 'disable', label: 'Desativado', render: (e) => yesNo(e.disable) },
          { key: 'origin', label: 'Origem' }, { key: 'comment', label: 'Comentário' },
        ]}
        rowActions={(e, reload) => (
          <>
            <ActionButton {...common} actionKey="notification.target.test" path={{ name: e.name }} icon={Bell} label={null} quick />
            <ActionButton {...common} actionKey={`notification.${endpointKind(e)}.update`} path={{ name: e.name }} label="editar" onDone={reload} />
            <ActionButton {...common} actionKey={`notification.${endpointKind(e)}.delete`} path={{ name: e.name }} icon={Trash2} label={null} confirmText={e.name} onDone={reload} />
          </>
        )}
        emptyText="Nenhum destino."
      />
      <div className="px-action-bar">
        {['sendmail', 'smtp', 'gotify', 'webhook'].map((kind) => (
          <ActionButton key={kind} {...common} actionKey={`notification.${kind}.create`} label={`Novo ${kind}`} />
        ))}
      </div>
      <ResourceTable
        {...common} readPath="/cluster/notifications/matchers" title="Regras de notificação"
        rowKey={(m) => m.name}
        columns={[
          { key: 'name', label: 'Regra' }, { key: 'target', label: 'Destinos' }, { key: 'mode', label: 'Modo' },
          { key: 'match-severity', label: 'Severidade' }, { key: 'disable', label: 'Desativada', render: (m) => yesNo(m.disable) },
          { key: 'comment', label: 'Comentário' },
        ]}
        create={{ action: 'notification.matcher.create', label: 'Nova regra' }}
        update={{ action: 'notification.matcher.update', path: (m) => ({ name: m.name }), initialParams: (m) => ({ comment: m.comment }) }}
        remove={{ action: 'notification.matcher.delete', path: (m) => ({ name: m.name }), confirmText: (m) => m.name }}
      />
      <ResourceTable
        {...common} readPath="/cluster/metrics/server" title="Servidores de métricas"
        rowKey={(s) => s.id}
        columns={[
          { key: 'id', label: 'ID' }, { key: 'type', label: 'Tipo' }, { key: 'server', label: 'Servidor' }, { key: 'port', label: 'Porta' },
          { key: 'disable', label: 'Desativado', render: (s) => yesNo(s.disable) },
        ]}
        create={{ action: 'metrics.server.create', initialParams: { type: 'influxdb' }, label: 'Novo servidor' }}
        update={{ action: 'metrics.server.update', path: (s) => ({ id: s.id }), initialParams: (s) => ({ server: s.server, port: s.port }) }}
        remove={{ action: 'metrics.server.delete', path: (s) => ({ id: s.id }), confirmText: (s) => s.id }}
        emptyText="Nenhum servidor de métricas."
      />
      {['pci', 'usb', 'dir'].map((kind) => (
        <ResourceTable
          key={kind}
          {...common} readPath={`/cluster/mapping/${kind}`} title={`Mapeamentos ${kind.toUpperCase()}`}
          rowKey={(m) => m.id}
          columns={[{ key: 'id', label: 'ID' }, { key: 'description', label: 'Descrição' }, { key: 'map', label: 'Mapa' }]}
          create={{ action: `mapping.${kind}.create`, label: 'Novo mapeamento' }}
          update={{ action: `mapping.${kind}.update`, path: (m) => ({ id: m.id }), initialParams: (m) => ({ description: m.description }) }}
          remove={{ action: `mapping.${kind}.delete`, path: (m) => ({ id: m.id }), confirmText: (m) => m.id }}
          emptyText="Nenhum mapeamento."
        />
      ))}
      <ResourceTable
        {...common} readPath="/cluster/qemu/custom-cpu-models" title="Modelos de CPU personalizados"
        rowKey={(c) => c.cputype}
        columns={[{ key: 'cputype', label: 'Modelo' }, { key: 'reported-model', label: 'Modelo reportado' }, { key: 'flags', label: 'Flags' }]}
        create={{ action: 'cpumodel.create', label: 'Novo modelo' }}
        update={{ action: 'cpumodel.update', path: (c) => ({ cputype: String(c.cputype).replace(/^custom-/, '') }) }}
        remove={{ action: 'cpumodel.delete', path: (c) => ({ cputype: String(c.cputype).replace(/^custom-/, '') }), confirmText: (c) => c.cputype }}
        emptyText="Nenhum modelo personalizado."
      />
    </>
  );
}

// SDN objects beyond zones/vnets/subnets.
const fwRuleColumns = [
  { key: 'pos', label: '#' }, { key: 'type', label: 'Direção' }, { key: 'action', label: 'Ação' }, { key: 'macro', label: 'Macro' },
  { key: 'proto', label: 'Proto' }, { key: 'source', label: 'Origem' }, { key: 'dest', label: 'Destino' }, { key: 'dport', label: 'Porta' },
  { key: 'enable', label: 'Ativa', render: (r) => (r.enable ? 'sim' : 'não') }, { key: 'comment', label: 'Comentário' },
];

export function SDNExtraSection({ catalog, target }) {
  const common = { catalog, target };
  const [fabric, setFabric] = useState('');
  const [prefixList, setPrefixList] = useState('');
  const [fwVnet, setFwVnet] = useState('');
  const simple = [
    { title: 'Controladores', path: '/cluster/sdn/controllers', id: 'controller', key: 'controller' },
    { title: 'IPAM', path: '/cluster/sdn/ipams', id: 'ipam', key: 'ipam' },
    { title: 'DNS', path: '/cluster/sdn/dns', id: 'dns', key: 'dns' },
  ];
  return (
    <>
      <div className="px-action-bar">
        <ActionButton {...common} actionKey="sdn.lock.acquire" icon={Lock} />
        <ActionButton {...common} actionKey="sdn.lock.release" icon={Unlock} />
        <ActionButton {...common} actionKey="sdn.rollback" icon={Undo2} />
      </div>
      {simple.map((o) => (
        <ResourceTable
          key={o.key}
          {...common} readPath={o.path} title={o.title}
          rowKey={(r) => r[o.id]}
          columns={[{ key: o.id, label: 'ID' }, { key: 'type', label: 'Tipo' }, { key: 'pending', label: 'Pendente', render: (r) => (r.pending ? 'sim' : '-') }]}
          create={{ action: `sdn.${o.key}.create`, label: 'Novo' }}
          update={{ action: `sdn.${o.key}.update`, path: (r) => ({ [o.id]: r[o.id] }) }}
          remove={{ action: `sdn.${o.key}.delete`, path: (r) => ({ [o.id]: r[o.id] }), confirmText: (r) => r[o.id] }}
          emptyText="Nada configurado."
        />
      ))}
      <ResourceTable
        {...common} readPath="/cluster/sdn/fabrics/fabric" title="Fabrics"
        rowKey={(f) => f.id}
        columns={[{ key: 'id', label: 'Fabric' }, { key: 'protocol', label: 'Protocolo' }, { key: 'ip_prefix', label: 'Prefixo IPv4' }, { key: 'ip6_prefix', label: 'Prefixo IPv6' }]}
        create={{ action: 'sdn.fabric.create', label: 'Novo fabric' }}
        update={{ action: 'sdn.fabric.update', path: (f) => ({ id: f.id }), initialParams: (f) => ({ protocol: f.protocol }) }}
        remove={{ action: 'sdn.fabric.delete', path: (f) => ({ id: f.id }), confirmText: (f) => f.id }}
        rowActions={(f) => (
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => setFabric(f.id)}>nós</button>
        )}
        emptyText="Nenhum fabric (PVE 9)."
      />
      {fabric && (
        <ResourceTable
          {...common} readPath={`/cluster/sdn/fabrics/node/${fabric}`} title={`Nós do fabric ${fabric}`}
          rowKey={(n) => n.node_id}
          columns={[{ key: 'node_id', label: 'Nó' }, { key: 'protocol', label: 'Protocolo' }, { key: 'ip', label: 'IPv4' }, { key: 'ip6', label: 'IPv6' }, { key: 'interfaces', label: 'Interfaces' }]}
          create={{ action: 'sdn.fabric.node.create', path: { fabric }, label: 'Adicionar nó' }}
          update={{ action: 'sdn.fabric.node.update', path: (n) => ({ fabric, fabricnode: n.node_id }), initialParams: (n) => ({ protocol: n.protocol }) }}
          remove={{ action: 'sdn.fabric.node.delete', path: (n) => ({ fabric, fabricnode: n.node_id }), confirmText: (n) => n.node_id }}
          emptyText="Fabric sem nós."
        />
      )}
      <ResourceTable
        {...common} readPath="/cluster/sdn/prefix-lists" title="Prefix-lists"
        rowKey={(p) => p.id}
        columns={[{ key: 'id', label: 'ID' }, { key: 'entries', label: 'Entradas' }]}
        create={{ action: 'sdn.prefixlist.create', label: 'Nova prefix-list' }}
        update={{ action: 'sdn.prefixlist.update', path: (p) => ({ id: p.id }) }}
        remove={{ action: 'sdn.prefixlist.delete', path: (p) => ({ id: p.id }), confirmText: (p) => p.id }}
        rowActions={(p) => (
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => setPrefixList(p.id)}>entradas</button>
        )}
        emptyText="Nenhuma prefix-list."
      />
      {prefixList && (
        <ResourceTable
          {...common} readPath={`/cluster/sdn/prefix-lists/${prefixList}/entries`} title={`Entradas de ${prefixList}`}
          rowKey={(e) => e.seq}
          columns={[{ key: 'seq', label: 'Seq' }, { key: 'action', label: 'Ação' }, { key: 'prefix', label: 'Prefixo' }, { key: 'ge', label: 'ge' }, { key: 'le', label: 'le' }]}
          create={{ action: 'sdn.prefixlist.entry.create', path: { id: prefixList }, initialParams: { action: 'permit' }, label: 'Nova entrada' }}
          update={{ action: 'sdn.prefixlist.entry.update', path: (e) => ({ id: prefixList, seq: e.seq }), initialParams: (e) => ({ action: e.action, prefix: e.prefix }) }}
          remove={{ action: 'sdn.prefixlist.entry.delete', path: (e) => ({ id: prefixList, seq: e.seq }) }}
          emptyText="Prefix-list vazia."
        />
      )}
      <ResourceTable
        {...common} readPath="/cluster/sdn/route-maps/entries" title="Route-maps (entradas)"
        rowKey={(e) => `${e['route-map-id']}/${e.order}`}
        columns={[
          { key: 'route-map-id', label: 'Route-map' }, { key: 'order', label: 'Ordem' }, { key: 'action', label: 'Ação' },
          { key: 'match', label: 'Match' }, { key: 'set', label: 'Set' }, { key: 'exit-action', label: 'Saída' },
        ]}
        create={{ action: 'sdn.routemap.entry.create', initialParams: { action: 'permit', order: 10 }, label: 'Nova entrada' }}
        update={{ action: 'sdn.routemap.entry.update', path: (e) => ({ routemap: e['route-map-id'], order: e.order }), initialParams: (e) => ({ action: e.action }) }}
        remove={{ action: 'sdn.routemap.entry.delete', path: (e) => ({ routemap: e['route-map-id'], order: e.order }) }}
        emptyText="Nenhum route-map."
      />
      <ResourceTable
        {...common} readPath="/cluster/sdn/vnets" title="VNets: firewall e IPs"
        rowKey={(v) => v.vnet}
        columns={[{ key: 'vnet', label: 'VNet' }, { key: 'zone', label: 'Zona' }, { key: 'alias', label: 'Alias' }]}
        rowActions={(v, reload) => (
          <>
            <button type="button" className="btn btn-secondary btn-sm" onClick={() => setFwVnet(v.vnet)}>firewall</button>
            <ActionButton {...common} actionKey="sdn.vnet.ip.create" path={{ vnet: v.vnet }} initialParams={{ zone: v.zone }} label="+ IP" onDone={reload} />
            <ActionButton {...common} actionKey="sdn.vnet.ip.update" path={{ vnet: v.vnet }} initialParams={{ zone: v.zone }} label="editar IP" onDone={reload} />
            <ActionButton {...common} actionKey="sdn.vnet.ip.delete" path={{ vnet: v.vnet }} initialParams={{ zone: v.zone }} label="liberar IP" onDone={reload} />
          </>
        )}
        emptyText="Nenhuma VNet."
      />
      {fwVnet && (
        <>
          <div className="px-action-bar">
            <ActionButton {...common} actionKey="sdn.vnet.firewall.options.update" path={{ vnet: fwVnet }} icon={ShieldCheck} />
          </div>
          <ResourceTable
            {...common} readPath={`/cluster/sdn/vnets/${fwVnet}/firewall/rules`} title={`Regras de firewall de ${fwVnet}`}
            rowKey={(r) => r.pos} columns={fwRuleColumns}
            create={{ action: 'sdn.vnet.firewall.rule.create', path: { vnet: fwVnet }, initialParams: { type: 'forward', action: 'ACCEPT', enable: 1 }, label: 'Nova regra' }}
            update={{ action: 'sdn.vnet.firewall.rule.update', path: (r) => ({ vnet: fwVnet, pos: r.pos }) }}
            remove={{ action: 'sdn.vnet.firewall.rule.delete', path: (r) => ({ vnet: fwVnet, pos: r.pos }) }}
            emptyText="Sem regras."
          />
        </>
      )}
    </>
  );
}

// HA arm/disarm and Ceph cluster-wide switches.
export function HAControls({ catalog, target }) {
  return (
    <div className="px-action-bar">
      <ActionButton catalog={catalog} target={target} actionKey="ha.arm" icon={ShieldCheck} quick />
      <ActionButton catalog={catalog} target={target} actionKey="ha.disarm" icon={ShieldOff} />
    </div>
  );
}

export function CephClusterSection({ catalog, target }) {
  const common = { catalog, target };
  return (
    <>
      <div className="px-action-bar">
        <ActionButton {...common} actionKey="ceph.flags.update" icon={Settings2} />
        <ActionButton {...common} actionKey="ceph.restart-bulk.cluster" icon={RefreshCw} />
        <ActionButton {...common} actionKey="ceph.health.mute" icon={Bell} />
      </div>
      <ResourceTable
        {...common} readPath="/cluster/ceph/flags" title="Flags do cluster Ceph"
        rowKey={(f) => f.name}
        columns={[{ key: 'name', label: 'Flag' }, { key: 'value', label: 'Ativa', render: (f) => yesNo(f.value) }, { key: 'description', label: 'Descrição' }]}
        rowActions={(f, reload) => (
          <ActionButton {...common} actionKey="ceph.flag.set" path={{ flag: f.name }} initialParams={{ value: f.value ? 0 : 1 }} label={f.value ? 'desativar' : 'ativar'} onDone={reload} />
        )}
        emptyText="Ceph não configurado neste cluster."
      />
    </>
  );
}
