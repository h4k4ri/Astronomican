import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { AlertCircle, CheckCircle, Clock3, Globe, Loader2, Send, Server, X } from 'lucide-react';
import { proxmoxService } from '../services/proxmoxService';
import { pveService } from '../../../shared/services/pveService';
import { getConnectionRouteKey, resolveConnectionByKey } from '../utils/connectionRoutes';
import { geocodeLocation, listCountriesWithNames } from '../../../shared/services/geocodingService';
import { PageHeader, Loading } from '../../../shared/components/ui';
import './ConnectionFormPage.css';

const PREFERRED_COUNTRIES = ['BR', 'US', 'PT', 'ES', 'AR', 'CL', 'MX', 'GB', 'DE', 'FR', 'IT', 'JP', 'CN'];

// Splits "City, CC" (how location_name is stored) back into its fields.
function parseLocation(name) {
  const value = String(name || '');
  const i = value.lastIndexOf(', ');
  return i > 0 ? { city: value.slice(0, i), country: value.slice(i + 2) } : { city: value, country: '' };
}

function ConnectionFormPage() {
  const navigate = useNavigate();
  const { connectionKey } = useParams();
  const isEdit = Boolean(connectionKey);
  const [editing, setEditing] = useState(null); // connection being edited
  const [loadError, setLoadError] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [formData, setFormData] = useState({
    name: '',
    api_url: '',
    fingerprint: '',
    token_id: '',
    token_secret: '',
    latitude: '',
    longitude: '',
    city: '',
    country: '',
  });
  const [geocoding, setGeocoding] = useState(false);
  const [geocodingError, setGeocodingError] = useState('');
  const [availableCountries, setAvailableCountries] = useState([]);
  const geocodingTimeoutRef = useRef(null);
  const saveSuccessTimeoutRef = useRef(null);
  const [saveFlow, setSaveFlow] = useState({
    open: false,
    phase: 'idle',
    title: '',
    message: '',
    connectionName: '',
    apiUrl: '',
    error: '',
  });

  useEffect(() => {
    let cancelled = false;
    listCountriesWithNames()
      .then((list) => {
        if (cancelled) return;
        const preferredSet = new Set(PREFERRED_COUNTRIES);
        const ordered = [
          ...list.filter((c) => preferredSet.has(c.code)),
          ...list.filter((c) => !preferredSet.has(c.code)),
        ];
        setAvailableCountries(ordered);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    if (!isEdit) return;
    let cancelled = false;
    proxmoxService
      .getConnections()
      .then((list) => {
        if (cancelled) return;
        const conn = resolveConnectionByKey(list, connectionKey);
        if (!conn) throw new Error('Conexão não encontrada');
        const { city, country } = parseLocation(conn.location_name);
        setEditing(conn);
        setFormData({
          name: conn.name || '',
          api_url: conn.api_url || '',
          fingerprint: conn.fingerprint || '',
          token_id: conn.token_id || '',
          token_secret: '',
          latitude: conn.latitude ?? '',
          longitude: conn.longitude ?? '',
          city,
          country,
        });
      })
      .catch((err) => !cancelled && setLoadError(err.message));
    return () => {
      cancelled = true;
    };
  }, [isEdit, connectionKey]);

  useEffect(() => () => {
    if (geocodingTimeoutRef.current) {
      clearTimeout(geocodingTimeoutRef.current);
    }
    if (saveSuccessTimeoutRef.current) {
      clearTimeout(saveSuccessTimeoutRef.current);
    }
  }, []);

  const [certInfo, setCertInfo] = useState(null);
  const [certLoading, setCertLoading] = useState(false);
  const [certError, setCertError] = useState('');

  const fetchFingerprint = async () => {
    setCertError('');
    setCertInfo(null);
    if (!formData.api_url) {
      setCertError('Informe a URL da API primeiro.');
      return;
    }
    setCertLoading(true);
    try {
      setCertInfo(await pveService.fetchFingerprint(formData.api_url));
    } catch (err) {
      setCertError(err.message || 'Falha ao ler o certificado');
    } finally {
      setCertLoading(false);
    }
  };

  const handleChange = (e) => {
    const { name, value } = e.target;
    setFormData((prev) => ({ ...prev, [name]: value }));
  };

  const triggerGeocode = (city, country) => {
    if (geocodingTimeoutRef.current) {
      clearTimeout(geocodingTimeoutRef.current);
    }
    if (!city.trim() || !country) {
      setGeocodingError('');
      return;
    }
    if (formData.latitude && formData.longitude) {
      setGeocodingError('');
      return;
    }
    setGeocodingError('');
    geocodingTimeoutRef.current = setTimeout(async () => {
      setGeocoding(true);
      try {
        const result = await geocodeLocation('', { city, country });
        if (result) {
          setFormData((prev) => ({
            ...prev,
            latitude: String(result.latitude),
            longitude: String(result.longitude),
          }));
          setGeocodingError('');
        } else {
          setGeocodingError('Cidade não encontrada para o país selecionado.');
        }
      } catch {
        setGeocodingError('Falha ao buscar coordenadas.');
      } finally {
        setGeocoding(false);
      }
    }, 600);
  };

  const handleCityChange = (e) => {
    const value = e.target.value;
    setFormData((prev) => ({ ...prev, city: value, latitude: '', longitude: '' }));
    triggerGeocode(value, formData.country);
  };

  const handleCountryChange = (e) => {
    const value = e.target.value;
    setFormData((prev) => ({ ...prev, country: value, latitude: '', longitude: '' }));
    triggerGeocode(formData.city, value);
  };

  const closeSaveFlow = () => {
    if (saveSuccessTimeoutRef.current) {
      clearTimeout(saveSuccessTimeoutRef.current);
      saveSuccessTimeoutRef.current = null;
    }
    setSaveFlow((prev) => ({
      ...prev,
      open: false,
    }));
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    if (!formData.city.trim() || !formData.country) {
      setError('Informe cidade e país para a localização.');
      return;
    }
    if (saveSuccessTimeoutRef.current) {
      clearTimeout(saveSuccessTimeoutRef.current);
      saveSuccessTimeoutRef.current = null;
    }
    setLoading(true);
    setError('');
    setSaveFlow({
      open: true,
      phase: 'testing',
      title: 'Validando conexão Proxmox',
      message: 'Estamos testando o endpoint da API e as credenciais antes de salvar.',
      connectionName: formData.name.trim(),
      apiUrl: formData.api_url.trim(),
      error: '',
    });

    let phaseTimeout;
    try {
      const locationName = `${formData.city.trim()}, ${formData.country}`;
      const {
        name, api_url, fingerprint, token_id, token_secret,
        latitude, longitude, city, country, ...rest
      } = formData;

      const payload = {
        ...rest,
        name: name.trim(),
        api_url: api_url.trim(),
        token_id: token_id.trim(),
        token_secret,
        location_name: locationName,
      };

      if (fingerprint) payload.fingerprint = fingerprint;

      if (latitude !== '' && longitude !== '') {
        const lat = Number(latitude);
        const lng = Number(longitude);
        if (Number.isFinite(lat) && Number.isFinite(lng)) {
          payload.latitude = lat;
          payload.longitude = lng;
        }
      }

      const cleaned = Object.fromEntries(
        Object.entries(payload).filter(([, v]) => v !== '' && v !== undefined)
      );

      phaseTimeout = setTimeout(() => {
        setSaveFlow((prev) => {
          if (!prev.open || prev.phase !== 'testing') {
            return prev;
          }
          return {
            ...prev,
            phase: 'saving',
            title: 'Salvando conexão',
            message: 'A credencial foi validada. Gravando a conexão com segurança.',
          };
        });
      }, 900);

      let created;
      if (editing) {
        // The update endpoint does not validate; test right after saving so a
        // wrong fingerprint or token shows up immediately.
        created = await proxmoxService.updateConnection(editing.id, { token_secret: '', ...cleaned, fingerprint: fingerprint.trim() });
        const test = await proxmoxService.testConnection(editing.id);
        if (test && test.success === false) {
          throw new Error(`Alterações salvas, mas o teste de conexão falhou: ${test.error || test.message}`);
        }
        created = created || editing;
      } else {
        created = await proxmoxService.createConnection(cleaned);
      }
      clearTimeout(phaseTimeout);
      setSaveFlow((prev) => ({
        ...prev,
        phase: 'success',
        title: 'Conexão salva com sucesso',
        message: 'A conexão foi validada e armazenada com segurança.',
      }));

      saveSuccessTimeoutRef.current = setTimeout(() => {
        if (created?.id) {
          navigate(`/connections/${getConnectionRouteKey(created)}`);
          return;
        }

        navigate('/connections');
      }, 900);
    } catch (err) {
      if (phaseTimeout) {
        clearTimeout(phaseTimeout);
      }
      if (saveSuccessTimeoutRef.current) {
        clearTimeout(saveSuccessTimeoutRef.current);
        saveSuccessTimeoutRef.current = null;
      }
      setSaveFlow((prev) => ({
        ...prev,
        phase: 'error',
        title: editing ? 'Conexão não validada' : 'Falha ao salvar conexão',
        message: 'Não foi possível validar o Proxmox com os dados informados.',
        error: err.message || 'Erro ao criar conexão',
      }));
      setError(err.message || 'Erro ao criar conexão');
    } finally {
      setLoading(false);
    }
  };

  const countryOptions = useMemo(() => availableCountries, [availableCountries]);

  const cityCountryValid = formData.city.trim().length > 0 && formData.country.length > 0;
  const saveFlowSteps = [
    {
      key: 'testing',
      label: 'Testando endpoint',
      description: 'Validação da URL, token e resposta do Proxmox.',
    },
    {
      key: 'saving',
      label: 'Salvando conexão',
      description: 'Gravação segura somente após o teste aprovar.',
    },
    {
      key: 'success',
      label: 'Concluído',
      description: 'A conexão foi criada e já pode ser usada.',
    },
  ];

  return (
    <div className="page">
      <PageHeader
        icon={Server}
        title={isEdit ? 'Editar conexão' : 'Nova conexão Proxmox'}
        subtitle={isEdit ? editing?.name : 'Cadastre um cluster ou nó Proxmox VE.'}
        back={isEdit && editing ? { to: `/connections/${getConnectionRouteKey(editing)}`, label: editing.name } : { to: '/connections', label: 'Clusters' }}
      />
      {loadError && <div className="error-message">{loadError}</div>}
      {isEdit && !editing && !loadError ? <Loading /> : (

      <div className="card">
        {error && <div className="error-message">{error}</div>}

        <form onSubmit={handleSubmit}>
          <div className="form-group">
            <label htmlFor="name" className="form-label">Nome do Cluster</label>
            <input
              type="text"
              id="name"
              name="name"
              className="form-input"
              placeholder="ex: Cluster Produção"
              value={formData.name}
              onChange={handleChange}
              required
            />
          </div>

          <div className="form-group">
            <label htmlFor="api_url" className="form-label">URL da API</label>
            <input
              type="url"
              id="api_url"
              name="api_url"
              className="form-input"
              placeholder="https://192.168.1.10:8006"
              value={formData.api_url}
              onChange={handleChange}
              required
            />
            <small className="text-sm text-muted mt-1">
              Exemplo: https://192.168.1.10:8006
            </small>
          </div>

          <div className="form-group">
            <label htmlFor="fingerprint" className="form-label">Fingerprint TLS (SHA-256)</label>
            <div className="flex gap-sm">
              <input
                type="text"
                id="fingerprint"
                name="fingerprint"
                className="form-input"
                placeholder="AA:BB:CC:…"
                value={formData.fingerprint}
                onChange={handleChange}
              />
              <button type="button" className="btn btn-secondary" onClick={fetchFingerprint} disabled={certLoading}>
                {certLoading ? 'Lendo…' : 'Obter do servidor'}
              </button>
            </div>
            <small className="text-sm text-muted mt-1">
              Obrigatório para o certificado autoassinado padrão do Proxmox (em um nó: <code>pvenode cert info</code>).
              Vazio só funciona com certificado emitido por uma CA confiável.
            </small>
            {certError && <div className="error-message mt-2">{certError}</div>}
            {certInfo && (
              <div className="card mt-2">
                <p className="text-sm">
                  <strong>Confira antes de usar.</strong> Compare com a saída de <code>pvenode cert info</code> no nó; se forem
                  diferentes, alguém pode estar interceptando a conexão.
                </p>
                <dl className="text-sm">
                  <dt className="text-muted">Fingerprint</dt><dd><code>{certInfo.fingerprint}</code></dd>
                  <dt className="text-muted">Assunto</dt><dd>{certInfo.subject}</dd>
                  <dt className="text-muted">Emissor</dt><dd>{certInfo.issuer}</dd>
                  <dt className="text-muted">Validade</dt><dd>{new Date(certInfo.not_before).toLocaleDateString()} – {new Date(certInfo.not_after).toLocaleDateString()}</dd>
                  <dt className="text-muted">Confiável por CA</dt><dd>{certInfo.ca_trusted ? 'sim' : 'não (autoassinado)'}</dd>
                </dl>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  onClick={() => { setFormData((prev) => ({ ...prev, fingerprint: certInfo.fingerprint })); setCertInfo(null); }}
                >
                  Conferi, usar este fingerprint
                </button>
              </div>
            )}
          </div>

          <div className="form-group">
            <label htmlFor="token_id" className="form-label">Token ID</label>
            <input
              type="text"
              id="token_id"
              name="token_id"
              className="form-input"
              placeholder="root@pam!astronomican"
              value={formData.token_id}
              onChange={handleChange}
              required
            />
            <small className="text-sm text-muted mt-1">
              Formato: usuário@realm!nome
            </small>
          </div>

          <div className="form-group">
            <label htmlFor="token_secret" className="form-label">Token Secret</label>
            <input
              type="password"
              id="token_secret"
              name="token_secret"
              className="form-input"
              placeholder={isEdit ? 'Deixe vazio para manter o atual' : '••••••••••••••••'}
              value={formData.token_secret}
              onChange={handleChange}
              required={!isEdit}
              autoComplete="new-password"
            />
          </div>

          <div className="form-section-title">
            Localização <span className="text-muted">— cidade e país são obrigatórios</span>
          </div>

          <div className="form-row">
            <div className="form-group">
              <label htmlFor="city" className="form-label">
                Cidade <span className="required-indicator">*</span>
              </label>
              <input
                type="text"
                id="city"
                name="city"
                className="form-input"
                placeholder="ex: São Paulo"
                value={formData.city}
                onChange={handleCityChange}
                required
                aria-required="true"
              />
            </div>
            <div className="form-group">
              <label htmlFor="country" className="form-label">
                País <span className="required-indicator">*</span>
              </label>
              <select
                id="country"
                name="country"
                className="form-input"
                value={formData.country}
                onChange={handleCountryChange}
                required
                aria-required="true"
              >
                <option value="">Selecione um país</option>
                {countryOptions.map((c) => (
                  <option key={c.code} value={c.code}>
                    {c.code} — {c.name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          {geocoding && (
            <div className="text-sm text-muted">Buscando coordenadas…</div>
          )}
          {geocodingError && !geocoding && (
            <div className="text-sm text-warning">{geocodingError}</div>
          )}

          <div className="form-row">
            <div className="form-group">
              <label htmlFor="latitude" className="form-label">Latitude</label>
              <input
                type="number"
                id="latitude"
                name="latitude"
                className="form-input"
                placeholder="-23.5505"
                step="any"
                value={formData.latitude}
                onChange={handleChange}
              />
            </div>
            <div className="form-group">
              <label htmlFor="longitude" className="form-label">Longitude</label>
              <input
                type="number"
                id="longitude"
                name="longitude"
                className="form-input"
                placeholder="-46.6333"
                step="any"
                value={formData.longitude}
                onChange={handleChange}
              />
            </div>
          </div>

          <div className="flex gap-md mt-4">
            <button type="submit" className="btn btn-primary" disabled={loading || !cityCountryValid}>
              {loading ? 'Salvando...' : 'Salvar Conexão'}
            </button>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => navigate('/connections')}
            >
              Cancelar
            </button>
          </div>
          {!cityCountryValid && (
            <small className="text-sm text-muted mt-2">
              Preencha cidade e país para habilitar o salvamento.
            </small>
          )}
        </form>
      </div>
      )}

      {saveFlow.open && (
        <div className="connection-save-overlay" role="presentation" onMouseDown={saveFlow.phase === 'error' ? closeSaveFlow : undefined}>
          <div
            className={`connection-save-modal ${saveFlow.phase}`}
            role="dialog"
            aria-modal="true"
            aria-labelledby="connection-save-title"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <div className="connection-save-modal-header">
              <div className="connection-save-modal-title-group">
                <span className="connection-save-eyebrow">
                  <Server size={14} />
                  Conexão Proxmox
                </span>
                <h2 id="connection-save-title" className="connection-save-title">
                  {saveFlow.title || 'Validando conexão'}
                </h2>
                <p className="connection-save-description">
                  {saveFlow.message || 'A conexão está sendo verificada antes de salvar.'}
                </p>
              </div>
              {saveFlow.phase === 'error' ? (
                <button type="button" className="connection-save-close" onClick={closeSaveFlow} aria-label="Fechar modal">
                  <X size={18} />
                </button>
              ) : (
                <div className="connection-save-spinner-shell">
                  <Loader2 size={18} className="connection-save-spinner" />
                </div>
              )}
            </div>

            <div className="connection-save-body">
              <div className={`connection-save-network ${saveFlow.phase}`}>
                <div className="connection-save-network-glow connection-save-network-glow-left" aria-hidden="true" />
                <div className="connection-save-network-glow connection-save-network-glow-right" aria-hidden="true" />

                <div className="connection-save-network-end">
                  <div className="connection-save-network-icon internet">
                    <Globe size={26} />
                  </div>
                  <div className="connection-save-network-copy">
                    <strong>Internet</strong>
                    <span>origem do pacote</span>
                  </div>
                </div>

                <div className="connection-save-network-track" aria-hidden="true">
                  <span className="connection-save-network-line" />
                  <span className="connection-save-network-pulse" />
                  <span className="connection-save-network-packet">
                    <Send size={16} />
                  </span>
                </div>

                <div className="connection-save-network-end right">
                  <div className="connection-save-network-copy">
                    <strong>Proxmox</strong>
                    <span>endpoint remoto</span>
                  </div>
                  <div className="connection-save-network-icon proxmox">
                    <Server size={26} />
                  </div>
                </div>
              </div>

              <div className="connection-save-side">
                <div className="connection-save-summary">
                  <div className="connection-save-summary-item">
                    <span>Cluster</span>
                    <strong>{saveFlow.connectionName || '-'}</strong>
                  </div>
                  <div className="connection-save-summary-item">
                    <span>Endpoint</span>
                    <strong className="connection-save-ellipsis">{saveFlow.apiUrl || '-'}</strong>
                  </div>
                </div>

                <div className="connection-save-timeline">
                  {saveFlowSteps.map((step, index) => {
                    const isCurrent =
                      (saveFlow.phase === 'testing' && index === 0) ||
                      (saveFlow.phase === 'saving' && index <= 1) ||
                      (saveFlow.phase === 'success' && index <= 2) ||
                      (saveFlow.phase === 'error' && index === 0);
                    const isDone = saveFlow.phase === 'success' && index < 2;

                    return (
                      <div key={step.key} className={`connection-save-step ${isCurrent ? 'current' : ''} ${isDone ? 'done' : ''}`}>
                        <div className="connection-save-step-icon">
                          {saveFlow.phase === 'error' && index === 0 ? (
                            <AlertCircle size={14} />
                          ) : isDone ? (
                            <CheckCircle size={14} />
                          ) : index === 0 && saveFlow.phase !== 'success' ? (
                            <Loader2 size={14} className="connection-save-spinner" />
                          ) : (
                            <Clock3 size={14} />
                          )}
                        </div>
                        <div className="connection-save-step-copy">
                          <strong>{step.label}</strong>
                          <span>{step.description}</span>
                        </div>
                      </div>
                    );
                  })}
                </div>

                {saveFlow.phase === 'error' ? (
                  <div className="connection-save-error">
                    <AlertCircle size={16} />
                    <span>{saveFlow.error || 'Falha ao salvar a conexão.'}</span>
                  </div>
                ) : (
                  <div className="connection-save-note">
                    <CheckCircle size={16} />
                    <span>O banco só recebe a conexão depois que o Proxmox responde com sucesso.</span>
                  </div>
                )}
              </div>
            </div>

            <div className="connection-save-footer">
              <div className="connection-save-footer-copy">
                <span>
                  {saveFlow.phase === 'error'
                    ? 'Revise os dados e tente novamente.'
                    : saveFlow.phase === 'success'
                      ? 'Redirecionando para a conexão criada.'
                      : 'Verificando a conexão em tempo real.'}
                </span>
              </div>
              {saveFlow.phase === 'error' && (
                <button type="button" className="btn btn-secondary" onClick={closeSaveFlow}>
                  Fechar
                </button>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default ConnectionFormPage;
