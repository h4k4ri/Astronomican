import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Package, Download, Link2, RefreshCw, Trash2, Search } from 'lucide-react';
import ActionButton from '../../../shared/components/actions/ActionButton';
import { EmptyState, Loading, Section, useToast } from '../../../shared/components/ui';
import { formatBytes } from '../../../shared/utils/format';
import ClusterNodePicker, { useClusterNodes } from './ClusterNodePicker';
import { containersService } from '../services/containersService';

const CHECKSUM_ALGOS = ['sha256', 'sha512', 'sha1', 'md5', 'sha224', 'sha384'];

const fileFromURL = (url) => {
  try {
    return decodeURIComponent(new URL(url).pathname.split('/').filter(Boolean).pop() || '');
  } catch {
    return '';
  }
};

const fmtDate = (ctime) => (ctime ? new Date(Number(ctime) * 1000).toLocaleDateString('pt-BR') : '—');

function URLDownloadForm({ disabled, onSubmit }) {
  const [url, setUrl] = useState('');
  const [filename, setFilename] = useState('');
  const [algo, setAlgo] = useState('sha256');
  const [checksum, setChecksum] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e) => {
    e.preventDefault();
    setBusy(true);
    const params = { url: url.trim(), filename: (filename || fileFromURL(url)).trim(), 'verify-certificates': true };
    if (checksum.trim()) {
      params.checksum = checksum.trim();
      params['checksum-algorithm'] = algo;
    }
    const ok = await onSubmit(params);
    setBusy(false);
    if (ok) {
      setUrl('');
      setFilename('');
      setChecksum('');
    }
  };

  return (
    <form className="ct-form-grid" onSubmit={submit}>
      <label className="ct-field ct-field--wide">
        <span className="form-label">URL do template (.tar.gz, .tar.xz, .tar.zst)</span>
        <input className="form-input" type="url" required pattern="https?://.+" value={url} placeholder="https://…/debian-12-standard_12.7-1_amd64.tar.zst"
          onChange={(e) => setUrl(e.target.value)} />
      </label>
      <label className="ct-field">
        <span className="form-label">Nome do arquivo</span>
        <input className="form-input" value={filename} placeholder={fileFromURL(url) || 'automático pela URL'} onChange={(e) => setFilename(e.target.value)} />
      </label>
      <label className="ct-field">
        <span className="form-label">Algoritmo do checksum</span>
        <select className="form-input" value={algo} onChange={(e) => setAlgo(e.target.value)}>
          {CHECKSUM_ALGOS.map((a) => <option key={a} value={a}>{a}</option>)}
        </select>
      </label>
      <label className="ct-field ct-field--wide">
        <span className="form-label">Checksum (opcional, recomendado)</span>
        <input className="form-input" value={checksum} onChange={(e) => setChecksum(e.target.value)} placeholder="hash hexadecimal" />
      </label>
      <div className="ct-form-actions">
        <button type="submit" className="btn btn-primary btn-sm" disabled={disabled || busy || !url}>
          <Link2 size={14} /> {busy ? 'Enviando…' : 'Baixar por URL'}
        </button>
      </div>
    </form>
  );
}

function TemplatesSection({ catalog, onJob }) {
  const toast = useToast();
  const [sel, setSel] = useState({ connectionId: '', nodeId: '' });
  const { connections, nodes, error: pickError } = useClusterNodes(sel.connectionId);
  const [storages, setStorages] = useState([]);
  const [storage, setStorage] = useState('');
  const [templates, setTemplates] = useState([]);
  const [appliances, setAppliances] = useState([]);
  const [loading, setLoading] = useState(false);
  const [aplLoading, setAplLoading] = useState(false);
  const [filter, setFilter] = useState('');
  const [section, setSection] = useState('');
  const [error, setError] = useState('');
  const node = nodes.find((n) => n.id === sel.nodeId);

  useEffect(() => {
    setStorages([]);
    setStorage('');
    setAppliances([]);
    if (!sel.nodeId) return;
    containersService
      .storages(sel.nodeId, 'vztmpl')
      .then((list) => {
        setStorages(list);
        setStorage((cur) => cur || list[0]?.storage || '');
      })
      .catch((err) => setError(err.message));
    setAplLoading(true);
    containersService
      .appliances(sel.nodeId)
      .then(setAppliances)
      .catch(() => setAppliances([]))
      .finally(() => setAplLoading(false));
  }, [sel.nodeId]);

  const reload = useCallback(() => {
    if (!sel.nodeId || !storage) {
      setTemplates([]);
      return;
    }
    setLoading(true);
    setError('');
    containersService
      .templates(sel.nodeId, storage)
      .then((list) => setTemplates(list.sort((a, b) => String(a.volid).localeCompare(String(b.volid)))))
      .catch((err) => setError(err.message))
      .finally(() => setLoading(false));
  }, [sel.nodeId, storage]);

  useEffect(reload, [reload]);

  const present = useMemo(() => new Set(templates.map((t) => String(t.volid).split('/').pop())), [templates]);
  const sections = useMemo(() => [...new Set(appliances.map((a) => a.section).filter(Boolean))].sort(), [appliances]);
  const visibleAppliances = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return appliances
      .filter((a) => !section || a.section === section)
      .filter((a) => !q || [a.template, a.os, a.headline, a.package].some((v) => String(v || '').toLowerCase().includes(q)))
      .sort((a, b) => String(a.template).localeCompare(String(b.template)));
  }, [appliances, filter, section]);

  const startJob = async (label, run) => {
    try {
      const res = await run();
      onJob({ label, connectionId: sel.connectionId, nodeId: sel.nodeId, node: res?.node || node?.node_name, upid: res?.upid, state: res?.upid ? 'running' : 'ok' });
      toast.success(`${label}: iniciado`);
      return true;
    } catch (err) {
      toast.error(err.message || 'Falha ao iniciar o download');
      return false;
    }
  };

  const canDownload = catalog.can('storage.template.download');
  const canURL = catalog.can('storage.download_url');

  return (
    <div className="ct-stack">
      <Section icon={Package} title="Templates de container" subtitle="Templates (vztmpl) disponíveis em cada storage do nó.">
        <div className="ct-form-grid">
          <ClusterNodePicker {...sel} connections={connections} nodes={nodes} onChange={setSel} />
          <label className="ct-field">
            <span className="form-label">Storage</span>
            <select className="form-input" value={storage} disabled={!storages.length} onChange={(e) => setStorage(e.target.value)}>
              {!storages.length && <option value="">{sel.nodeId ? 'Nenhum storage aceita templates' : '—'}</option>}
              {storages.map((s) => (
                <option key={s.storage} value={s.storage}>
                  {s.storage} ({s.type}{s.avail ? `, ${formatBytes(s.avail)} livres` : ''})
                </option>
              ))}
            </select>
          </label>
          <div className="ct-form-actions">
            <button type="button" className="btn btn-secondary btn-sm" onClick={reload} disabled={!storage}>
              <RefreshCw size={14} /> Atualizar
            </button>
          </div>
        </div>
        {(pickError || error) && <div className="ct-alert ct-alert--danger mt-2">{pickError || error}</div>}

        {loading ? (
          <Loading />
        ) : !storage ? (
          <EmptyState icon={Package} title="Escolha cluster, nó e storage" />
        ) : templates.length === 0 ? (
          <EmptyState icon={Package} title="Nenhum template neste storage" description="Baixe um template do catálogo abaixo ou por URL." />
        ) : (
          <div className="table-responsive mt-3">
            <table className="table">
              <thead>
                <tr><th>Template</th><th>Tamanho</th><th>Data</th><th /></tr>
              </thead>
              <tbody>
                {templates.map((t) => (
                  <tr key={t.volid}>
                    <td><code>{String(t.volid).split('/').pop()}</code></td>
                    <td>{formatBytes(t.size)}</td>
                    <td>{fmtDate(t.ctime)}</td>
                    <td className="ct-cell-actions">
                      <ActionButton
                        catalog={catalog}
                        actionKey="storage.content.delete"
                        target={{ type: 'node', id: sel.nodeId, connectionId: sel.connectionId }}
                        path={{ storage, volume: t.volid }}
                        icon={Trash2}
                        label={null}
                        title="Excluir template"
                        confirmText={String(t.volid).split('/').pop()}
                        onDone={reload}
                      />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Section>

      {canURL && (
        <Section icon={Link2} title="Baixar template por URL" subtitle="O próprio nó baixa o arquivo e confere o checksum, quando informado.">
          <URLDownloadForm
            disabled={!storage}
            onSubmit={(params) => startJob(`Download ${params.filename}`, () => containersService.downloadURL(sel.nodeId, storage, params))}
          />
        </Section>
      )}

      <Section
        icon={Download}
        title="Catálogo de appliances"
        subtitle="Templates oficiais listados pelo nó (aplinfo). Um clique baixa para o storage selecionado."
        actions={
          <div className="ui-toolbar">
            <div className="ct-search">
              <Search size={14} />
              <input className="form-input" placeholder="Filtrar…" value={filter} onChange={(e) => setFilter(e.target.value)} />
            </div>
            <select className="form-input ct-select-sm" value={section} onChange={(e) => setSection(e.target.value)}>
              <option value="">Todas as seções</option>
              {sections.map((s) => <option key={s} value={s}>{s}</option>)}
            </select>
          </div>
        }
      >
        {aplLoading ? (
          <Loading />
        ) : !sel.nodeId ? (
          <EmptyState icon={Download} title="Escolha um nó" />
        ) : visibleAppliances.length === 0 ? (
          <EmptyState icon={Download} title="Nenhum appliance encontrado" description="Rode 'pveam update' no nó para atualizar o catálogo." />
        ) : (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr><th>Template</th><th>Sistema</th><th>Seção</th><th>Descrição</th><th /></tr>
              </thead>
              <tbody>
                {visibleAppliances.map((a) => {
                  const have = present.has(a.template);
                  return (
                    <tr key={a.template}>
                      <td><code>{a.template}</code></td>
                      <td>{a.os}{a.version ? <span className="text-muted text-xs"> {a.version}</span> : null}</td>
                      <td><span className="badge badge-secondary">{a.section}</span></td>
                      <td className="ct-cell-desc">{a.headline || a.description}</td>
                      <td className="ct-cell-actions">
                        {have ? (
                          <span className="badge badge-success">no storage</span>
                        ) : canDownload ? (
                          <button
                            type="button"
                            className="btn btn-primary btn-sm"
                            disabled={!storage}
                            onClick={() => startJob(`Download ${a.template}`, () => containersService.downloadAppliance(sel.nodeId, storage, a.template))}
                          >
                            <Download size={14} /> Baixar
                          </button>
                        ) : null}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Section>
    </div>
  );
}

export default TemplatesSection;
