import React, { useEffect, useRef, useState } from 'react';
import { CheckCircle2, XCircle, Loader2 } from 'lucide-react';
import { pveService } from '../../services/pveService';

// The backend client an action target talks to: PVE by default, or the one
// the target carries (e.g. the Proxmox Backup Server client).
export function serviceFor(target) {
  return target?.service || pveService;
}

// Follows a Proxmox task (UPID) until it stops, then shows its exit status
// and the tail of its log.
function TaskProgress({ target, node, upid, onFinished }) {
  const [status, setStatus] = useState(null);
  const [log, setLog] = useState([]);
  const [error, setError] = useState('');
  const finishedRef = useRef(false);

  useEffect(() => {
    let alive = true;
    let timer;
    const poll = async () => {
      try {
        const s = await serviceFor(target).taskStatus(target, node, upid);
        if (!alive) return;
        setStatus(s);
        if (s?.status === 'stopped') {
          const lines = await serviceFor(target).taskLog(target, node, upid).catch(() => []);
          if (!alive) return;
          setLog(Array.isArray(lines) ? lines.map((l) => l.t).filter(Boolean).slice(-15) : []);
          if (!finishedRef.current) {
            finishedRef.current = true;
            onFinished?.(s);
          }
          return;
        }
      } catch (err) {
        if (!alive) return;
        setError(err.message || 'Falha ao consultar a task');
      }
      timer = setTimeout(poll, 1500);
    };
    poll();
    return () => {
      alive = false;
      clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target.type, target.id, target.connectionId, node, upid]);

  const stopped = status?.status === 'stopped';
  const ok = stopped && (status.exitstatus === 'OK' || String(status.exitstatus || '').startsWith('WARNINGS'));

  return (
    <div className={`px-task ${stopped ? (ok ? 'px-task--ok' : 'px-task--fail') : ''}`}>
      <div className="px-task__head">
        {!stopped && <Loader2 size={16} className="px-spin" />}
        {stopped && ok && <CheckCircle2 size={16} />}
        {stopped && !ok && <XCircle size={16} />}
        <span>
          {!stopped && `Executando${status?.type ? `: ${status.type}` : ''}…`}
          {stopped && (ok ? 'Concluída' : `Falhou: ${status.exitstatus}`)}
        </span>
      </div>
      <code className="px-task__upid">{upid}</code>
      {error && <div className="text-danger text-sm">{error}</div>}
      {log.length > 0 && <pre className="px-task__log">{log.join('\n')}</pre>}
    </div>
  );
}

export default TaskProgress;
