import React, { useCallback, useEffect, useState } from 'react';
import { Download, HardDrive, RefreshCw, Trash2 } from 'lucide-react';
import { useConfirm, useToast } from '../../../shared/components/ui';
import { useAuth } from '../../auth/context/AuthContext';
import { agentsService } from '../services/agentsService';
import { fmtBytes } from './format';

const CHECKSUM_RE = /^(sha256:[0-9a-fA-F]{64}|sha512:[0-9a-fA-F]{128})$/;

/** Cloud images cached on the node by its agent. */
function ImageCachePanel({ agent }) {
  const confirm = useConfirm();
  const toast = useToast();
  const { hasAnyPermission } = useAuth();
  const canWrite = hasAnyPermission(['agents.write']);
  const canDelete = hasAnyPermission(['agents.delete']);
  const [images, setImages] = useState(null);
  const [error, setError] = useState('');
  const [form, setForm] = useState({ url: '', checksum: '', file_name: '' });
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    if (!agent.online) {
      setImages([]);
      setError('Agente offline: o cache só pode ser lido com o agente conectado.');
      return;
    }
    setError('');
    agentsService.listImages(agent.id)
      .then((list) => setImages(Array.isArray(list) ? list : []))
      .catch((e) => { setError(e.message); setImages([]); });
  }, [agent.id, agent.online]);

  useEffect(() => { load(); }, [load]);

  const download = async (e) => {
    e.preventDefault();
    const url = form.url.trim();
    if (!/^https?:\/\//i.test(url)) {
      toast.error('A URL deve ser http:// ou https://');
      return;
    }
    if (form.checksum.trim() && !CHECKSUM_RE.test(form.checksum.trim())) {
      toast.error('Checksum deve ser sha256:<64 hex> ou sha512:<128 hex>');
      return;
    }
    setBusy(true);
    try {
      await agentsService.downloadImage(agent.id, { url, checksum: form.checksum.trim(), file_name: form.file_name.trim() });
      toast.success('Download enviado ao agente; acompanhe em Jobs.');
      setForm({ url: '', checksum: '', file_name: '' });
    } catch (err) {
      toast.error(err.message);
    } finally {
      setBusy(false);
    }
  };

  const remove = async (name) => {
    const ok = await confirm({ title: 'Apagar imagem do cache', message: `Apaga ${name} do cache do nó ${agent.node_name}.`, confirmLabel: 'Apagar', danger: true });
    if (!ok) return;
    try {
      await agentsService.deleteImage(agent.id, name);
      toast.success('Imagem apagada');
      load();
    } catch (err) {
      toast.error(err.message);
    }
  };

  return (
    <div>
      <div className="flex gap-sm" style={{ alignItems: 'center', justifyContent: 'space-between' }}>
        <h4><HardDrive size={14} /> Cache de imagens</h4>
        <button type="button" className="btn btn-secondary btn-sm" onClick={load} disabled={!agent.online}><RefreshCw size={14} /></button>
      </div>
      {error && <div className="text-muted text-sm">{error}</div>}
      {canWrite && agent.online && (
        <form className="agents-form mb-2" onSubmit={download}>
          <label style={{ flex: 2 }}>
            <span className="text-sm">URL da imagem</span>
            <input className="form-input" placeholder="https://cloud-images.ubuntu.com/.../jammy-server-cloudimg-amd64.img" value={form.url} onChange={(e) => setForm({ ...form, url: e.target.value })} required />
          </label>
          <label style={{ flex: 2 }}>
            <span className="text-sm">Checksum (opcional)</span>
            <input className="form-input" placeholder="sha256:… ou sha512:…" value={form.checksum} onChange={(e) => setForm({ ...form, checksum: e.target.value })} />
          </label>
          <label style={{ flex: 1 }}>
            <span className="text-sm">Nome do arquivo (opcional)</span>
            <input className="form-input" placeholder="derivado da URL" value={form.file_name} onChange={(e) => setForm({ ...form, file_name: e.target.value })} />
          </label>
          <button type="submit" className="btn btn-primary btn-sm" disabled={busy}><Download size={14} /> Baixar no nó</button>
        </form>
      )}
      {images && images.length > 0 && (
        <div className="table-responsive">
          <table className="table">
            <thead><tr><th>Arquivo</th><th>Tamanho</th><th>SHA-256</th><th>Modificado</th><th></th></tr></thead>
            <tbody>
              {images.map((img) => (
                <tr key={img.file_name}>
                  <td>{img.file_name}</td>
                  <td>{fmtBytes(img.size_bytes)}</td>
                  <td className="agents-mono text-sm">{img.sha256 || '-'}</td>
                  <td>{img.modified_unix ? new Date(img.modified_unix * 1000).toLocaleString() : '-'}</td>
                  <td>
                    {canDelete && (
                      <button type="button" className="btn btn-secondary btn-sm px-btn-danger-outline" onClick={() => remove(img.file_name)} title="Apagar">
                        <Trash2 size={14} />
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {images && images.length === 0 && !error && <div className="text-muted text-sm">Cache vazio.</div>}
    </div>
  );
}

export default ImageCachePanel;
