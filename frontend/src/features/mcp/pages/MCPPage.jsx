import React, { useEffect, useState } from 'react';
import { Bot, Copy, KeyRound, Plug, PlugZap, Trash2 } from 'lucide-react';
import { mcpService } from '../../../shared/services/pveService';
import { useAuth } from '../../auth/context/AuthContext';
import '../../../shared/components/actions/actions.css';
import { useConfirm, useToast } from '../../../shared/components/ui';

function fmt(v) {
  return v ? new Date(v).toLocaleString() : '-';
}

function Tokens() {
  const confirm = useConfirm();
  const toast = useToast();
  const [tokens, setTokens] = useState([]);
  const [name, setName] = useState('');
  const [ttl, setTtl] = useState(30);
  const [created, setCreated] = useState(null);
  const [error, setError] = useState('');

  const load = () => mcpService.listTokens().then(setTokens).catch((e) => setError(e.message));
  useEffect(() => { load(); }, []);

  const create = async (e) => {
    e.preventDefault();
    setError('');
    try {
      const res = await mcpService.createToken(name, Number(ttl));
      setCreated(res);
      setName('');
      load();
    } catch (err) {
      setError(err.message);
    }
  };

  const revoke = async (id) => {
    if (!(await confirm({ title: 'Revogar token', message: 'Clientes que usam este token perdem o acesso imediatamente.', confirmLabel: 'Revogar', danger: true }))) return;
    try {
      await mcpService.revokeToken(id);
      load();
    } catch (err) {
      setError(err.message);
    }
  };

  const mcpUrl = `${window.location.protocol}//${window.location.hostname}:8920/mcp`;

  return (
    <div className="card px-resource">
      <div className="card-header"><h3 className="card-title"><KeyRound size={18} /> Tokens de acesso</h3></div>
      <form className="px-explorer-path" onSubmit={create}>
        <input className="form-input" placeholder="Nome (ex.: notebook)" value={name} onChange={(e) => setName(e.target.value)} required maxLength={120} />
        <input className="form-input" type="number" min={1} max={365} style={{ maxWidth: 120 }} value={ttl} onChange={(e) => setTtl(e.target.value)} title="Validade em dias" />
        <button type="submit" className="btn btn-primary btn-sm">Gerar token</button>
      </form>
      {created && (
        <div className="px-token-reveal mb-3">
          <strong>Copie agora: este token não será exibido de novo.</strong>
          <div className="flex gap-sm mt-2" style={{ alignItems: 'center' }}>
            <code>{created.token}</code>
            <button type="button" className="btn btn-secondary btn-sm" onClick={() => navigator.clipboard?.writeText(created.token)}><Copy size={14} /></button>
          </div>
          <p className="text-sm mt-2">Exemplo no Claude Code:</p>
          <pre className="px-task__log">{`claude mcp add --transport http astronomican ${mcpUrl} \\\n  --header "Authorization: Bearer ${created.token}"`}</pre>
        </div>
      )}
      {error && <div className="error-message">{error}</div>}
      <div className="table-responsive">
        <table className="table">
          <thead><tr><th>Nome</th><th>Usuário</th><th>Criado</th><th>Expira</th><th>Último uso</th><th>Status</th><th></th></tr></thead>
          <tbody>
            {tokens.map((t) => {
              const expired = new Date(t.expires_at) < new Date();
              return (
                <tr key={t.id}>
                  <td>{t.name}</td>
                  <td>{t.email}</td>
                  <td>{fmt(t.created_at)}</td>
                  <td>{fmt(t.expires_at)}</td>
                  <td>{fmt(t.last_used_at)}</td>
                  <td>
                    {t.revoked_at ? <span className="badge badge-danger">revogado</span>
                      : expired ? <span className="badge badge-warning">expirado</span>
                        : <span className="badge badge-success">ativo</span>}
                  </td>
                  <td>
                    {!t.revoked_at && !expired && (
                      <button type="button" className="btn btn-secondary btn-sm px-btn-danger-outline" onClick={() => revoke(t.id)} title="Revogar"><Trash2 size={14} /></button>
                    )}
                  </td>
                </tr>
              );
            })}
            {tokens.length === 0 && <tr><td colSpan={7} className="text-muted">Nenhum token.</td></tr>}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function Connections() {
  const confirm = useConfirm();
  const toast = useToast();
  const [conns, setConns] = useState([]);
  const [editing, setEditing] = useState(null);
  const [tokenId, setTokenId] = useState('mcp@pve!audit');
  const [secret, setSecret] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const load = () => mcpService.listConnections().then(setConns).catch((e) => setError(e.message));
  useEffect(() => { load(); }, []);

  const enable = async (e) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await mcpService.enableConnection(editing, tokenId, secret);
      setEditing(null);
      setSecret('');
      load();
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  const disable = async (id) => {
    if (!(await confirm({ title: 'Remover do MCP', message: 'Assistentes deixam de ver este cluster.', confirmLabel: 'Remover', danger: true }))) return;
    try {
      await mcpService.disableConnection(id);
      load();
    } catch (err) {
      setError(err.message);
    }
  };

  return (
    <div className="card px-resource">
      <div className="card-header"><h3 className="card-title"><Plug size={18} /> Conexões expostas ao MCP</h3></div>
      <p className="text-muted text-sm">
        Cada conexão usa um token próprio do Proxmox com o papel <code>PVEAuditor</code>. O Astronomican verifica no Proxmox que ele só
        tem privilégios de leitura antes de aceitar.
      </p>
      <pre className="px-task__log">{`pveum user add mcp@pve
pveum user token add mcp@pve audit --privsep 1
pveum acl modify / --users mcp@pve --roles PVEAuditor
pveum acl modify / --tokens 'mcp@pve!audit' --roles PVEAuditor`}</pre>
      {error && <div className="error-message">{error}</div>}
      <div className="table-responsive">
        <table className="table">
          <thead><tr><th>Conexão</th><th>API</th><th>Fingerprint</th><th>MCP</th><th>Token PVE</th><th></th></tr></thead>
          <tbody>
            {conns.map((c) => (
              <tr key={c.id}>
                <td>{c.name}</td>
                <td><code className="text-xs">{c.api_url}</code></td>
                <td>{c.has_fingerprint ? <span className="badge badge-success">fixado</span> : <span className="badge badge-warning">ausente</span>}</td>
                <td>{c.mcp_enabled ? <span className="badge badge-success">exposta</span> : <span className="badge badge-secondary">não</span>}</td>
                <td><code className="text-xs">{c.mcp_token_id || '-'}</code></td>
                <td>
                  <div className="px-row-actions">
                    <button type="button" className="btn btn-secondary btn-sm" onClick={() => { setEditing(c.id); setError(''); }}>
                      <PlugZap size={14} /> {c.mcp_enabled ? 'Trocar token' : 'Expor'}
                    </button>
                    {c.mcp_enabled && (
                      <button type="button" className="btn btn-secondary btn-sm px-btn-danger-outline" onClick={() => disable(c.id)}>Remover</button>
                    )}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {editing && (
        <form onSubmit={enable} className="mt-3">
          <div className="form-row">
            <div className="form-group">
              <label className="form-label">Token ID</label>
              <input className="form-input" value={tokenId} onChange={(e) => setTokenId(e.target.value)} required />
            </div>
            <div className="form-group">
              <label className="form-label">Secret</label>
              <input className="form-input" type="password" autoComplete="new-password" value={secret} onChange={(e) => setSecret(e.target.value)} required />
            </div>
          </div>
          <div className="flex gap-sm">
            <button type="button" className="btn btn-secondary btn-sm" onClick={() => setEditing(null)}>Cancelar</button>
            <button type="submit" className="btn btn-primary btn-sm" disabled={busy}>{busy ? 'Verificando no Proxmox…' : 'Verificar e expor'}</button>
          </div>
        </form>
      )}
    </div>
  );
}

function MCPAudit() {
  const [rows, setRows] = useState([]);
  const [error, setError] = useState('');
  useEffect(() => {
    mcpService.audit(100).then((d) => setRows(d?.entries || [])).catch((e) => setError(e.message));
  }, []);
  return (
    <div className="card px-resource">
      <div className="card-header"><h3 className="card-title">Chamadas recentes ao MCP</h3></div>
      {error && <div className="error-message">{error}</div>}
      <div className="table-responsive">
        <table className="table">
          <thead><tr><th>Quando</th><th>Usuário</th><th>Tool</th><th>Resultado</th><th>IP</th><th>ms</th></tr></thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.id} title={r.error || JSON.stringify(r.arguments || {})}>
                <td>{fmt(r.created_at)}</td>
                <td>{r.email || '-'}</td>
                <td><code>{r.tool}</code></td>
                <td><span className={`badge ${r.success ? 'badge-success' : 'badge-danger'}`}>{r.success ? 'ok' : 'falha'}</span></td>
                <td>{r.client_ip || '-'}</td>
                <td>{r.duration_ms}</td>
              </tr>
            ))}
            {rows.length === 0 && <tr><td colSpan={6} className="text-muted">Nenhuma chamada.</td></tr>}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function MCPPage() {
  const { permissions } = useAuth();
  const admin = permissions.includes('mcp.write');
  return (
    <div className="page">
      <h1 className="page-title"><Bot size={22} /> MCP (somente leitura)</h1>
      <p className="text-muted mb-3">
        Acesso de assistentes de IA aos clusters, via HTTPS na porta 8920. Nenhuma ferramenta do MCP consegue criar, alterar,
        ligar, desligar ou apagar algo.
      </p>
      <Tokens />
      {admin && <Connections />}
      {admin && <MCPAudit />}
    </div>
  );
}

export default MCPPage;
