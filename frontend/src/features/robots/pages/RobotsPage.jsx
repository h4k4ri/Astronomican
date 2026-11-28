import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Archive, Bot, HardDrive, LayoutGrid, RefreshCw, Server, ShieldCheck, Wrench } from 'lucide-react';
import { EmptyState, Loading, PageHeader, Section, Tabs, useToast } from '../../../shared/components/ui';
import { useAuth } from '../../auth/context/AuthContext';
import { robotsService } from '../services/robotsService';
import RobotCard from '../components/RobotCard';
import ConfigModal from '../components/ConfigModal';
import HistoryModal from '../components/HistoryModal';
import './RobotsPage.css';

const CATEGORY_ICONS = {
  infraestrutura: Server,
  armazenamento: HardDrive,
  protecao: Archive,
  manutencao: ShieldCheck,
  operacao: Wrench,
};

const POLL_MS = 5000;

function RobotsPage() {
  const toast = useToast();
  const { permissions = [] } = useAuth();
  const canWrite = permissions.includes('robots.write');
  const canExecute = permissions.includes('robots.execute');

  const [data, setData] = useState({ robots: [], categories: [], timezone: '' });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [tab, setTab] = useState('all');
  const [executing, setExecuting] = useState({}); // robotId -> executionId
  const [configuring, setConfiguring] = useState(null);
  const [history, setHistory] = useState(null); // { robot, executionId? }
  const [refreshKey, setRefreshKey] = useState(0);
  const mounted = useRef(true);

  useEffect(() => {
    // Set on every mount: StrictMode mounts, unmounts and mounts again.
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const load = useCallback(async ({ quiet = false } = {}) => {
    if (!quiet) setLoading(true);
    try {
      const d = await robotsService.list();
      if (!mounted.current) return;
      setData(d);
      setError('');
    } catch (err) {
      if (mounted.current) setError(err.message || 'Falha ao carregar robôs');
    } finally {
      if (mounted.current && !quiet) setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const anyRunning = data.robots.some((r) => r.running) || Object.keys(executing).length > 0;
  useEffect(() => {
    if (!anyRunning) return undefined;
    const t = setInterval(() => load({ quiet: true }), POLL_MS);
    return () => clearInterval(t);
  }, [anyRunning, load]);

  const replaceRobot = (robot) => setData((d) => ({ ...d, robots: d.robots.map((r) => (r.id === robot.id ? robot : r)) }));

  const execute = async (robot) => {
    try {
      const exec = await robotsService.execute(robot.id);
      setExecuting((m) => ({ ...m, [robot.id]: exec.id }));
      toast.info(`${robot.name}: execução iniciada`);
      const done = await robotsService.waitFor(exec.id);
      if (!mounted.current) return;
      if (done.status === 'ok') toast.success(`${robot.name}: nenhum problema encontrado`);
      else if (done.status === 'alert') toast.warning(`${robot.name}: ${done.critical_count} crítico(s) e ${done.warning_count} aviso(s)`);
      else if (done.status === 'failed') toast.error(`${robot.name}: falhou — ${done.error_message || 'erro desconhecido'}`);
      else toast.info(`${robot.name}: ainda em execução`);
    } catch (err) {
      toast.error(`${robot.name}: ${err.message}`);
    } finally {
      if (mounted.current) {
        setExecuting((m) => {
          const next = { ...m };
          delete next[robot.id];
          return next;
        });
        setRefreshKey((k) => k + 1);
        load({ quiet: true });
      }
    }
  };

  const toggle = async (robot, enabled) => {
    replaceRobot({ ...robot, config: { ...robot.config, is_enabled: enabled } });
    try {
      replaceRobot(await robotsService.updateConfig(robot.id, { is_enabled: enabled }));
      toast.success(`${robot.name}: agendamento ${enabled ? 'ativado' : 'desativado'}`);
    } catch (err) {
      replaceRobot(robot);
      toast.error(err.message);
    }
  };

  const counts = useMemo(() => {
    const c = { enabled: 0, alerting: 0, failed: 0, critical: 0, warning: 0 };
    for (const r of data.robots) {
      if (r.config?.is_enabled) c.enabled++;
      const st = r.last_execution?.status;
      if (st === 'alert') c.alerting++;
      if (st === 'failed') c.failed++;
      c.critical += r.stats?.open_alerts?.critical || 0;
      c.warning += r.stats?.open_alerts?.warning || 0;
    }
    return c;
  }, [data.robots]);

  const categories = useMemo(() => {
    const known = data.categories.length ? data.categories : [...new Set(data.robots.map((r) => r.category))].map((id) => ({ id, label: id }));
    return known
      .map((c) => ({ ...c, robots: data.robots.filter((r) => r.category === c.id) }))
      .filter((c) => c.robots.length > 0);
  }, [data]);

  const tabs = [
    { id: 'all', label: 'Todos', icon: LayoutGrid, count: data.robots.length },
    ...categories.map((c) => {
      const open = c.robots.reduce((n, r) => n + (r.stats?.open_alerts?.critical || 0) + (r.stats?.open_alerts?.warning || 0), 0);
      return { id: c.id, label: c.label, icon: CATEGORY_ICONS[c.id], count: open || undefined };
    }),
  ];
  const visible = tab === 'all' ? categories : categories.filter((c) => c.id === tab);

  const card = (r) => (
    <RobotCard
      key={r.id}
      robot={r}
      running={Boolean(executing[r.id]) || r.running}
      canWrite={canWrite}
      canExecute={canExecute}
      onToggle={toggle}
      onExecute={execute}
      onConfigure={setConfiguring}
      onHistory={(robot) => setHistory({ robot })}
    />
  );

  return (
    <div className="page rb-page">
      <PageHeader
        icon={Bot}
        title="Robôs"
        subtitle="Verificações automáticas e somente leitura da saúde dos clusters Proxmox, com alertas deduplicados."
        actions={
          <button type="button" className="btn btn-secondary" onClick={() => load()} disabled={loading}>
            <RefreshCw size={16} className={loading ? 'spinning' : ''} /> Atualizar
          </button>
        }
      />

      {error && <div className="error-message">{error}</div>}

      {loading && data.robots.length === 0 ? (
        <Loading />
      ) : data.robots.length === 0 ? (
        <EmptyState icon={Bot} title="Nenhum robô disponível" />
      ) : (
        <>
          <div className="rb-kpis" role="list">
            <div className="rb-kpi" role="listitem">
              <span className="rb-kpi__value">{counts.enabled}/{data.robots.length}</span>
              <span className="rb-kpi__label">agendados</span>
            </div>
            <div className={`rb-kpi ${counts.critical ? 'rb-kpi--critical' : ''}`} role="listitem">
              <span className="rb-kpi__value">{counts.critical}</span>
              <span className="rb-kpi__label">alertas críticos em aberto</span>
            </div>
            <div className={`rb-kpi ${counts.warning ? 'rb-kpi--warning' : ''}`} role="listitem">
              <span className="rb-kpi__value">{counts.warning}</span>
              <span className="rb-kpi__label">avisos em aberto</span>
            </div>
            <div className={`rb-kpi ${counts.failed ? 'rb-kpi--critical' : ''}`} role="listitem">
              <span className="rb-kpi__value">{counts.failed}</span>
              <span className="rb-kpi__label">robôs com falha na última execução</span>
            </div>
          </div>

          <Tabs items={tabs} value={tab} onChange={setTab} className="rb-tabs" />

          {visible.map((c) => (
            <Section key={c.id} icon={CATEGORY_ICONS[c.id]} title={c.label} subtitle={`${c.robots.length} robô(s)`}>
              <div className="rb-grid">{c.robots.map(card)}</div>
            </Section>
          ))}
          {data.timezone && <p className="rb-muted rb-small">Horários de agendamento no fuso {data.timezone}.</p>}
        </>
      )}

      {configuring && (
        <ConfigModal
          robot={configuring}
          timezone={data.timezone}
          onClose={() => setConfiguring(null)}
          onSaved={(saved) => {
            replaceRobot(saved);
            setConfiguring(null);
            toast.success(`${saved.name}: configuração salva`);
          }}
        />
      )}
      {history && (
        <HistoryModal
          robot={history.robot}
          initialExecutionId={history.executionId}
          refreshKey={refreshKey}
          onClose={() => setHistory(null)}
        />
      )}
    </div>
  );
}

export default RobotsPage;
