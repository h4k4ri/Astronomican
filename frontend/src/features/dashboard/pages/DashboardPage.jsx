import React, { useEffect, useMemo, useState } from 'react';
import { ComposableMap, Geographies, Geography, Marker, ZoomableGroup, Graticule } from 'react-simple-maps';
import { LayoutGrid, Map, MapPin, MapPinOff, PanelTop, Server, Activity, Settings } from 'lucide-react';
import PanelWidget from '../../panels/widgets/PanelWidget';
import EnvironmentHealth from '../components/EnvironmentHealth';
import { panelsService } from '../../panels/services/panelsService';
import { Section, Tabs, EmptyState } from '../../../shared/components/ui';
import { proxmoxService } from '../../proxmox/services/proxmoxService';
import { getConnectionRouteKey } from '../../proxmox/utils/connectionRoutes';
import { nodesService } from '../../nodes/services/nodesService';
import { geocodeLocation } from '../../../shared/services/geocodingService';
import { Link, useNavigate } from 'react-router-dom';
import { useAuth } from '../../auth/context/AuthContext';
import './DashboardPage.css';
import { loadErrorMessage } from '../../../shared/utils/loadError';

const GEO_URL = 'https://cdn.jsdelivr.net/npm/world-atlas@2/countries-110m.json';

function resolveConnectionPosition(connection) {
  if (
    connection.latitude !== null &&
    connection.latitude !== undefined &&
    connection.longitude !== null &&
    connection.longitude !== undefined
  ) {
    return {
      coordinates: [connection.longitude, connection.latitude],
      source: 'exact',
      label: connection.location_name || connection.name,
    };
  }

  if (!connection.location_name) {
    return null;
  }

  return geocodeLocation(connection.location_name)
    .then((result) => {
      if (!result) return null;
      return {
        coordinates: [result.longitude, result.latitude],
        source: 'approximate',
        label: connection.location_name,
      };
    })
    .catch(() => null);
}

function DashboardPage() {
  const [connections, setConnections] = useState([]);
  const [totalNodes, setTotalNodes] = useState(0);
  const [connectionsLoading, setConnectionsLoading] = useState(true);
  const [selectedConnection, setSelectedConnection] = useState(null);
  const [position, setPosition] = useState({ coordinates: [0, 20], zoom: 1 });
  const [viewMode, setViewMode] = useState('map');
  const [panels, setPanels] = useState([]);
  const navigate = useNavigate();
  const { permissions } = useAuth();
  const canEditConnections = permissions.includes('connections.write');

  useEffect(() => {
    loadConnections();
    fetchPanels();
  }, []);

  const [loadError, setLoadError] = useState('');
  const [panelsError, setPanelsError] = useState('');

  const loadConnections = async () => {
    try {
      setLoadError('');
      setConnectionsLoading(true);
      const [connectionsData, nodesData] = await Promise.all([
        proxmoxService.getConnections(),
        nodesService.getAllNodes(),
      ]);
      setConnections(Array.isArray(connectionsData) ? connectionsData : []);
      setTotalNodes(Array.isArray(nodesData) ? nodesData.length : 0);
    } catch (error) {
      setLoadError(loadErrorMessage('os clusters', error));
    } finally {
      setConnectionsLoading(false);
    }
  };

  const fetchPanels = async () => {
    try {
      setPanels(await panelsService.list());
    } catch (err) {
      setPanelsError(loadErrorMessage('os painéis', err));
    }
  };

  const [resolvedPositions, setResolvedPositions] = useState([]);
  const [positionsLoading, setPositionsLoading] = useState(false);

  useEffect(() => {
    if (connections.length === 0) {
      setResolvedPositions([]);
      return;
    }

    let cancelled = false;
    setPositionsLoading(true);
    Promise.all(
      connections.map(async (connection) => {
        const position = await resolveConnectionPosition(connection);
        return { connection, position };
      })
    )
      .then((results) => {
        if (cancelled) return;
        setResolvedPositions(results);
        setPositionsLoading(false);
      })
      .catch((err) => {
        if (cancelled) return;
        console.error('Failed to resolve connection positions:', err);
        setPositionsLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [connections]);

  const connectionsWithPosition = resolvedPositions
    .filter(({ position }) => position !== null)
    .map(({ connection, position }) => ({ ...connection, position }));

  const connectionsWithoutPosition = resolvedPositions
    .filter(({ position }) => position === null)
    .map(({ connection }) => connection);

  const hasConnectionsWithPosition = connectionsWithPosition.length > 0;

  return (
    <div className="dashboard">
      {(loadError || panelsError) && (
        <div className="error-message" role="alert">
          {[loadError, panelsError].filter(Boolean).join(' · ')}{' '}
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => { loadConnections(); setPanelsError(''); fetchPanels(); }}>
            Tentar novamente
          </button>
        </div>
      )}
      <div className="dashboard-header">
        <div className="dashboard-title">
          <h1>Dashboard</h1>
          <p className="text-muted">Mapa dos clusters</p>
        </div>
        <div className="dashboard-header-actions">
          <div className="view-toggle">
            <button
              className={`view-toggle-btn ${viewMode === 'map' ? 'active' : ''}`}
              onClick={() => setViewMode('map')}
              title="Mapa"
            >
              <Map size={18} />
            </button>
            <button
              className={`view-toggle-btn ${viewMode === 'panels' ? 'active' : ''}`}
              onClick={() => setViewMode('panels')}
              title="Painéis"
            >
              <LayoutGrid size={18} />
            </button>
          </div>
        </div>
      </div>

      <div className="dashboard-stats">
        <div className="stat-card">
          <div className="stat-icon">
            <Server size={20} />
          </div>
          <div className="stat-info">
            <span className="stat-value">{connections.length}</span>
            <span className="stat-label">Clusters</span>
          </div>
        </div>
        <div className="stat-card">
          <div className="stat-icon">
            <MapPin size={20} />
          </div>
          <div className="stat-info">
            <span className="stat-value">{connectionsWithPosition.length}</span>
            <span className="stat-label">No Mapa</span>
          </div>
        </div>
        <div className="stat-card">
          <div className="stat-icon">
            <MapPinOff size={20} />
          </div>
          <div className="stat-info">
            <span className="stat-value">{connectionsWithoutPosition.length}</span>
            <span className="stat-label">Sem Localização</span>
          </div>
        </div>
        <div className="stat-card">
          <div className="stat-icon">
            <Activity size={20} />
          </div>
          <div className="stat-info">
            <span className="stat-value">{totalNodes}</span>
            <span className="stat-label">Total Nodes</span>
          </div>
        </div>
      </div>

      {!connectionsLoading && <EnvironmentHealth connections={connections} />}

      {viewMode === 'map' && (
        <>
          <div className="dashboard-map-container">
        <ComposableMap projection="geoEquirectangular" projectionConfig={{ scale: 250 }}>
          <ZoomableGroup
            zoom={position.zoom}
            center={position.coordinates}
            onMoveEnd={({ coordinates, zoom }) => setPosition({ coordinates, zoom })}
          >
            <Geographies geography={GEO_URL}>
              {({ geographies }) =>
                geographies.map((geo) => (
                  <Geography
                    key={geo.rsmKey}
                    geography={geo}
                    strokeWidth={0.3}
                    style={{
                      default: { fill: 'var(--map-land)', stroke: 'var(--map-border)', outline: 'none' },
                      hover: { fill: 'var(--map-land-hover)', stroke: 'var(--map-border)', outline: 'none' },
                      pressed: { outline: 'none' },
                    }}
                  />
                ))
              }
            </Geographies>

            <Graticule strokeWidth={0.3} strokeOpacity={0.5} style={{ stroke: 'var(--map-grid)' }} />

            {connectionsWithPosition.map((connection) => (
            <Marker
              key={connection.id}
              coordinates={connection.position.coordinates}
              onClick={() => navigate(`/connections/${getConnectionRouteKey(connection)}/cluster`)}
            >
                <circle
                  r={selectedConnection?.id === connection.id ? 10 : 6}
                  strokeWidth={1.5}
                  style={{
                    cursor: 'pointer',
                    transition: 'all 0.2s',
                    fill: connection.is_active ? 'var(--gold-400)' : 'var(--color-text-muted)',
                    stroke: 'var(--color-bg-card)',
                    filter: connection.is_active ? 'drop-shadow(0 0 6px rgba(217, 154, 54, 0.6))' : 'none',
                  }}
                  onMouseEnter={() => setSelectedConnection(connection)}
                  onMouseLeave={() => setSelectedConnection(null)}
                />
              </Marker>
            ))}

            {selectedConnection && (
            <Marker
              coordinates={selectedConnection.position.coordinates}
              onClick={() => navigate(`/connections/${getConnectionRouteKey(selectedConnection)}/cluster`)}
              style={{ cursor: 'pointer' }}
            >
                <g>
                  <rect
                    x={-50}
                    y={selectedConnection.position.source === 'approximate' ? -47 : -35}
                    width={100}
                    height={selectedConnection.position.source === 'approximate' ? 36 : 24}
                    rx={4}
                    fill="var(--color-bg-card)"
                    stroke="var(--color-border)"
                    strokeWidth={1}
                  />
                  <text
                    x={0}
                    y={selectedConnection.position.source === 'approximate' ? -22 : -18}
                    textAnchor="middle"
                    style={{ fontSize: '11px', fontWeight: 'bold', fill: 'var(--color-text)' }}
                  >
                    {selectedConnection.name}
                  </text>
                  {selectedConnection.position.source === 'approximate' && (
                    <text
                      x={0}
                      y={-10}
                      textAnchor="middle"
                      style={{ fontSize: '9px', fill: 'var(--color-text-secondary)' }}
                    >
                      {selectedConnection.position.label}
                    </text>
                  )}
                </g>
              </Marker>
            )}
          </ZoomableGroup>
        </ComposableMap>

        {(connectionsLoading || positionsLoading) && (
          <div className="map-loading-badge">
            <div className="spinner" />
            <span>Carregando localizações</span>
          </div>
        )}

        {/* Clusters without coordinates still show up on the map, parked in a
            corner as warning (yellow) points, each one step from being fixed. */}
        <div className="map-overlays">
          {!connectionsLoading && connectionsWithoutPosition.length > 0 && (
            <section className="map-unplaced" aria-label="Clusters sem localização">
              <header className="map-unplaced__title">
                <MapPinOff size={14} /> Sem localização
                <span className="map-unplaced__count">{connectionsWithoutPosition.length}</span>
              </header>
              <ul>
                {connectionsWithoutPosition.map((connection) => {
                  const key = getConnectionRouteKey(connection);
                  return (
                    <li key={connection.id}>
                      <span className="map-dot map-dot--unplaced" aria-hidden="true" />
                      <Link to={`/connections/${key}`} className="map-unplaced__name" title={connection.api_url}>
                        {connection.name}
                      </Link>
                      {canEditConnections && (
                        <Link to={`/connections/${key}/edit`} className="map-unplaced__fix" title="Definir localização" aria-label={`Definir localização de ${connection.name}`}>
                          <MapPin size={13} />
                        </Link>
                      )}
                    </li>
                  );
                })}
              </ul>
            </section>
          )}
          <div className="map-legend" aria-label="Legenda">
            <span><span className="map-dot map-dot--active" aria-hidden="true" /> Ativo</span>
            <span><span className="map-dot map-dot--inactive" aria-hidden="true" /> Inativo</span>
            <span><span className="map-dot map-dot--unplaced" aria-hidden="true" /> Sem localização</span>
          </div>
        </div>
        </div>
        </>
      )}

      {viewMode === 'panels' && (
        <DashboardPanels panels={panels} onManage={() => navigate('/panels')} />
      )}
    </div>
  );
}

export default DashboardPage;

function DashboardPanels({ panels, onManage }) {
  const initial = (panels.find((p) => p.is_default) || panels[0])?.id;
  const [active, setActive] = useState(initial);
  useEffect(() => {
    if (!panels.some((p) => p.id === active)) setActive(initial);
  }, [panels, active, initial]);
  const panel = panels.find((p) => p.id === active);

  return (
    <div className="dashboard-panels-view">
      {panels.length === 0 ? (
        <Section>
          <EmptyState
            icon={PanelTop}
            title="Nenhum painel ainda"
            description="Crie painéis com indicadores, comparações e tendências dos seus clusters."
            action={<button type="button" className="btn btn-primary" onClick={onManage}><LayoutGrid size={16} /> Criar painel</button>}
          />
        </Section>
      ) : (
        <>
          {panels.length > 1 && (
            <Tabs items={panels.map((p) => ({ id: p.id, label: p.name, count: p.widgets?.length || 0 }))} value={active} onChange={setActive} className="mb-4" />
          )}
          <Section
            icon={LayoutGrid}
            title={panel?.name}
            actions={<button type="button" className="btn btn-secondary btn-sm" onClick={onManage}><Settings size={14} /> Gerenciar</button>}
          >
            {(panel?.widgets || []).length === 0 ? (
              <EmptyState icon={LayoutGrid} title="Painel vazio" description="Adicione widgets na página de painéis."
                action={<button type="button" className="btn btn-secondary" onClick={onManage}>Adicionar widget</button>} />
            ) : (
              <div className="pw-grid">
                {panel.widgets.map((w) => <PanelWidget key={w.id} widget={w} />)}
              </div>
            )}
          </Section>
        </>
      )}
    </div>
  );
}
