import React, { useEffect, useState } from 'react';
import { HardDrive, Activity, Database, Layers } from 'lucide-react';
import { pveService } from '../../../../shared/services/pveService';
import { formatBytes, percent } from '../../../../shared/utils/format';
import { EmptyState, Loading, Modal, Section, UsageBar, useToast } from '../../../../shared/components/ui';
import { notifyLoadError } from '../../../../shared/utils/loadError';

const HEALTH_OK = new Set(['PASSED', 'OK', 'ONLINE']);

function HealthBadge({ value }) {
  if (!value) return <span className="text-muted">—</span>;
  const ok = HEALTH_OK.has(String(value).toUpperCase());
  return <span className={`badge ${ok ? 'badge-success' : 'badge-danger'}`}>{value}</span>;
}

// PVE "wearout" is the remaining life in percent (100 = new), or "N/A".
function Wearout({ disk }) {
  const w = Number(disk.wearout);
  if (disk.type === 'hdd' || disk.wearout === 'N/A' || disk.wearout === undefined || !Number.isFinite(w)) {
    return <span className="text-muted">N/A</span>;
  }
  // Bar shows life consumed, so the threshold colors warn as the disk wears.
  return <UsageBar pct={100 - w} label={`${w}% restante`} compact title={`Vida útil restante: ${w}%`} />;
}

function rpmText(disk) {
  const rpm = Number(disk.rpm);
  if (disk.type === 'ssd' || disk.type === 'nvme' || rpm === 0) return 'SSD';
  if (!Number.isFinite(rpm) || rpm < 0) return '—';
  return `${rpm} rpm`;
}

function SmartModal({ nodeId, disk, onClose }) {
  const [data, setData] = useState(null);
  const [error, setError] = useState('');

  useEffect(() => {
    pveService
      .readNode(nodeId, '/disks/smart', { disk: disk.devpath })
      .then(setData)
      .catch((err) => setError(err.message || 'Falha ao ler SMART'));
  }, [nodeId, disk.devpath]);

  const attrs = Array.isArray(data?.attributes) ? data.attributes : [];

  return (
    <Modal size="lg" icon={Activity} kicker="SMART" title={`${disk.devpath} · ${disk.model || ''}`} onClose={onClose}>
      {error ? (
        <EmptyState icon={Activity} title="SMART indisponível" description={error} />
      ) : !data ? (
        <Loading />
      ) : (
        <>
          <p className="mb-4">
            Saúde: <HealthBadge value={data.health} /> <span className="text-muted text-sm">({data.type || 'desconhecido'})</span>
          </p>
          {attrs.length > 0 ? (
            <div className="table-responsive">
              <table className="table">
                <thead>
                  <tr><th>ID</th><th>Atributo</th><th>Valor</th><th>Pior</th><th>Limite</th><th>Bruto</th><th>Falha</th></tr>
                </thead>
                <tbody>
                  {attrs.map((a, i) => {
                    const failing = a.fail && a.fail !== '-';
                    return (
                      <tr key={`${a.id}-${i}`}>
                        <td>{a.id ?? '—'}</td>
                        <td><code>{a.name}</code></td>
                        <td>{a.value ?? a.normalized ?? '—'}</td>
                        <td>{a.worst ?? '—'}</td>
                        <td>{a.threshold ?? '—'}</td>
                        <td className="text-sm">{a.raw ?? '—'}</td>
                        <td>{failing ? <span className="badge badge-danger">{a.fail}</span> : <span className="text-muted">—</span>}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          ) : (
            <pre className="log-output">{data.text || 'Sem atributos SMART.'}</pre>
          )}
        </>
      )}
    </Modal>
  );
}

function useOptionalList(nodeId, path, what) {
  const [rows, setRows] = useState(null);
  const toast = useToast();
  useEffect(() => {
    if (!nodeId) return undefined;
    let cancelled = false;
    pveService
      .readNode(nodeId, path)
      .then((d) => !cancelled && setRows(Array.isArray(d) ? d : []))
      .catch((err) => {
        notifyLoadError(toast, what, err);
        if (!cancelled) setRows([]);
      });
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nodeId, path]);
  return rows;
}

function DiscoTab({ disks, loading, nodeId }) {
  const [smartDisk, setSmartDisk] = useState(null);
  const zfs = useOptionalList(nodeId, '/disks/zfs', 'os pools ZFS');
  const thin = useOptionalList(nodeId, '/disks/lvmthin', 'os thin pools LVM');

  if (loading) return <Loading />;

  const disksList = Array.isArray(disks) ? disks : (disks?.disks || []);

  return (
    <>
      <Section icon={HardDrive} title="Discos físicos" subtitle={disksList.length ? `${disksList.length} dispositivo(s)` : undefined} flush>
        {disksList.length === 0 ? (
          <EmptyState icon={HardDrive} title="Nenhum disco encontrado" />
        ) : (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr>
                  <th>Dispositivo</th>
                  <th>Modelo</th>
                  <th>Fabricante</th>
                  <th>Tamanho</th>
                  <th>Tipo</th>
                  <th>Rotação</th>
                  <th>Saúde</th>
                  <th>Vida útil restante</th>
                  <th>Uso</th>
                  <th>Serial</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {disksList.map((d) => (
                  <tr key={d.devpath || d.serial}>
                    <td><code>{d.devpath || d.dev || '-'}</code></td>
                    <td>{d.model || '-'}</td>
                    <td>{d.vendor && String(d.vendor).trim() !== 'unknown' ? d.vendor : '—'}</td>
                    <td>{formatBytes(d.size)}</td>
                    <td><span className="badge badge-info">{d.type || 'disk'}</span></td>
                    <td className="text-sm">{rpmText(d)}</td>
                    <td><HealthBadge value={d.health} /></td>
                    <td><Wearout disk={d} /></td>
                    <td><span className="badge badge-secondary">{d.used || 'livre'}</span></td>
                    <td className="text-sm">{d.serial || '-'}</td>
                    <td>
                      {nodeId && d.devpath && (
                        <button type="button" className="btn btn-secondary btn-sm" onClick={() => setSmartDisk(d)} title="Ver atributos SMART">
                          <Activity size={14} /> SMART
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Section>

      {zfs && zfs.length > 0 && (
        <Section icon={Database} title="Pools ZFS" subtitle={`${zfs.length} pool(s)`} flush>
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr><th>Pool</th><th>Saúde</th><th>Tamanho</th><th>Uso</th><th>Livre</th><th>Fragmentação</th><th>Dedup</th></tr>
              </thead>
              <tbody>
                {zfs.map((p) => (
                  <tr key={p.name}>
                    <td><code>{p.name}</code></td>
                    <td><HealthBadge value={p.health} /></td>
                    <td>{formatBytes(p.size)}</td>
                    <td><UsageBar used={p.alloc} total={p.size} compact /></td>
                    <td>{formatBytes(p.free)}</td>
                    <td>{p.frag !== undefined ? `${p.frag}%` : '—'}</td>
                    <td>{p.dedup !== undefined ? `${Number(p.dedup).toFixed(2)}x` : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Section>
      )}

      {thin && thin.length > 0 && (
        <Section icon={Layers} title="LVM-thin" subtitle={`${thin.length} thin pool(s)`} flush>
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr><th>Thin pool</th><th>Grupo de volumes</th><th>Dados</th><th>Metadados</th></tr>
              </thead>
              <tbody>
                {thin.map((t) => (
                  <tr key={`${t.vg}/${t.lv}`}>
                    <td><code>{t.lv}</code></td>
                    <td>{t.vg}</td>
                    <td><UsageBar used={t.used} total={t.lv_size} compact /></td>
                    <td>
                      <UsageBar used={t.metadata_used} total={t.metadata_size} compact
                        title={`Metadados ${percent(t.metadata_used, t.metadata_size)}%`} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Section>
      )}

      {smartDisk && <SmartModal nodeId={nodeId} disk={smartDisk} onClose={() => setSmartDisk(null)} />}
    </>
  );
}

export default DiscoTab;
