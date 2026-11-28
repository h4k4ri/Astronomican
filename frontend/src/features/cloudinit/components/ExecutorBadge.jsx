import React, { useEffect, useState } from 'react';
import { Cpu, Terminal } from 'lucide-react';
import { cloudinitService } from '../services/cloudinitService';

/**
 * Shows whether jobs for the node will run through its Astronomican agent or
 * fall back to SSH (GET /cloudinit/executor). Re-checked when the node changes.
 */
function ExecutorBadge({ connectionId, nodeName }) {
  const [info, setInfo] = useState(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let alive = true;
    setInfo(null);
    setFailed(false);
    if (!connectionId || !nodeName) return undefined;
    cloudinitService.getExecutor(connectionId, nodeName)
      .then((res) => { if (alive) setInfo(res); })
      .catch(() => { if (alive) setFailed(true); });
    return () => { alive = false; };
  }, [connectionId, nodeName]);

  if (!connectionId || !nodeName) return null;
  if (failed) return <span className="badge badge-secondary">Caminho de execução desconhecido</span>;
  if (!info) return <span className="badge badge-secondary">Verificando agente…</span>;
  if (info.kind === 'agent') {
    return (
      <span className="badge badge-success" title={`Agente ${info.agent_id}`}>
        <Cpu size={12} /> Executará via agente do nó
      </span>
    );
  }
  return (
    <span className="badge badge-warning" title="Nenhum agente online neste nó: usa a API do Proxmox a partir do Astronomican e SSH como root para imagens">
      <Terminal size={12} /> Executará via SSH (sem agente online)
    </span>
  );
}

export default ExecutorBadge;
