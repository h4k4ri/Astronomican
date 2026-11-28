import React, { useEffect, useState } from 'react';
import { containersService } from '../services/containersService';

/** Hook: active connections plus the nodes of the selected one. */
export function useClusterNodes(connectionId) {
  const [connections, setConnections] = useState([]);
  const [nodes, setNodes] = useState([]);
  const [error, setError] = useState('');

  useEffect(() => {
    let alive = true;
    containersService
      .listConnections()
      .then((list) => alive && setConnections(list))
      .catch((err) => alive && setError(err.message || 'Falha ao carregar os clusters'));
    return () => {
      alive = false;
    };
  }, []);

  useEffect(() => {
    let alive = true;
    setNodes([]);
    if (!connectionId) return undefined;
    containersService
      .listNodes(connectionId)
      .then((list) => alive && setNodes(list))
      .catch((err) => alive && setError(err.message || 'Falha ao carregar os nós'));
    return () => {
      alive = false;
    };
  }, [connectionId]);

  return { connections, nodes, error };
}

/** Cluster and node selects; picks the only option automatically. */
function ClusterNodePicker({ connectionId, nodeId, onChange, connections, nodes, disabled }) {
  useEffect(() => {
    if (!connectionId && connections.length === 1) onChange({ connectionId: connections[0].id, nodeId: '' });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [connections, connectionId]);
  useEffect(() => {
    if (connectionId && !nodeId && nodes.length === 1) onChange({ connectionId, nodeId: nodes[0].id });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nodes, nodeId, connectionId]);

  return (
    <>
      <label className="ct-field">
        <span className="form-label">Cluster</span>
        <select
          className="form-input"
          value={connectionId}
          disabled={disabled}
          onChange={(e) => onChange({ connectionId: e.target.value, nodeId: '' })}
        >
          <option value="">Selecione…</option>
          {connections.map((c) => (
            <option key={c.id} value={c.id}>{c.name}</option>
          ))}
        </select>
      </label>
      <label className="ct-field">
        <span className="form-label">Nó</span>
        <select
          className="form-input"
          value={nodeId}
          disabled={disabled || !connectionId}
          onChange={(e) => onChange({ connectionId, nodeId: e.target.value })}
        >
          <option value="">Selecione…</option>
          {nodes.map((n) => (
            <option key={n.id} value={n.id}>
              {n.node_name}{n.status && n.status !== 'online' ? ` (${n.status})` : ''}
            </option>
          ))}
        </select>
      </label>
    </>
  );
}

export default ClusterNodePicker;
