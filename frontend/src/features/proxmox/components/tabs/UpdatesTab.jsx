import React, { useCallback, useEffect, useState } from 'react';
import { RefreshCw, Package, CheckCircle, FileText, ListTree, ShieldAlert, Archive } from 'lucide-react';
import { nodesService } from '../../../nodes/services/nodesService';
import { pveService } from '../../../../shared/services/pveService';
import { useActionCatalog } from '../../../../shared/hooks/useActionCatalog';
import ActionButton from '../../../../shared/components/actions/ActionButton';
import { Section, EmptyState, Loading, Modal } from '../../../../shared/components/ui';
import '../guest/guest.css';

const packageName = (pkg) => pkg?.Package || pkg?.package || pkg?.name || '';

/** Security updates come from a *-security origin (Debian-Security, ...). */
export const isSecurityUpdate = (u) => /security/i.test(`${u?.Origin || ''} ${u?.Section || ''}`);
const isHighPriority = (u) => /^(required|important)$/i.test(u?.Priority || '');

function UpdatesTab({ repositories, versions, loading, nodeId, connectionId, onRefresh }) {
  const catalog = useActionCatalog();
  const target = { type: 'node', id: nodeId, connectionId };
  const [changelog, setChangelog] = useState(null); // { name, text, loading }
  const [pending, setPending] = useState(null); // /apt/update: upgradable packages
  const [pendingError, setPendingError] = useState('');
  const [showInstalled, setShowInstalled] = useState(false);

  const loadPending = useCallback(async () => {
    if (!nodeId) return;
    try {
      setPendingError('');
      const data = await pveService.readNode(nodeId, '/apt/update');
      setPending(Array.isArray(data) ? data : []);
    } catch (err) {
      setPending([]);
      setPendingError(err.message || 'Falha ao listar atualizações pendentes');
    }
  }, [nodeId]);

  useEffect(() => {
    loadPending();
  }, [loadPending]);

  const refreshAll = () => {
    loadPending();
    onRefresh?.();
  };

  if (loading || pending === null) return <Loading />;

  const openChangelog = async (pkg) => {
    const name = packageName(pkg);
    setChangelog({ name, text: '', loading: true });
    try {
      const text = await nodesService.getNodeAptChangelog(nodeId, name);
      setChangelog({ name, text: typeof text === 'string' ? text : JSON.stringify(text, null, 2), loading: false });
    } catch (err) {
      setChangelog({ name, text: err.message || 'Erro ao carregar changelog', loading: false });
    }
  };

  const updates = [...pending].sort((a, b) =>
    Number(isSecurityUpdate(b)) - Number(isSecurityUpdate(a))
    || Number(isHighPriority(b)) - Number(isHighPriority(a))
    || packageName(a).localeCompare(packageName(b)));
  const securityCount = updates.filter(isSecurityUpdate).length;
  const installed = Array.isArray(versions) ? versions : [];
  const repos = Array.isArray(repositories) ? repositories : [];

  return (
    <>
      <Section
        icon={Package}
        title="Atualizações disponíveis"
        subtitle={updates.length
          ? `${updates.length} pacote(s)${securityCount ? ` · ${securityCount} de segurança` : ''}`
          : undefined}
        actions={
          <ActionButton catalog={catalog} target={target} actionKey="node.apt.update" icon={RefreshCw} quick onDone={refreshAll} />
        }
      >
        {pendingError && <div className="ui-callout ui-callout--warning"><ShieldAlert size={14} /> {pendingError}</div>}
        {updates.length === 0 ? (
          <EmptyState icon={CheckCircle} title="Sistema atualizado" description="Não há pacotes para atualizar. Atualize o índice de pacotes para verificar de novo." />
        ) : (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr><th>Pacote</th><th>Instalada → Disponível</th><th>Origem</th><th>Prioridade</th><th></th></tr>
              </thead>
              <tbody>
                {updates.map((u) => {
                  const security = isSecurityUpdate(u);
                  return (
                    <tr key={packageName(u)}>
                      <td>
                        <div className="guest-name-cell">
                          <code>{packageName(u) || '—'}</code>
                          {security && <span className="badge badge-danger"><ShieldAlert size={11} /> segurança</span>}
                          {isHighPriority(u) && <span className="badge badge-warning">prioridade {u.Priority}</span>}
                        </div>
                        {u.Title && <div className="text-xs text-muted">{u.Title}</div>}
                      </td>
                      <td>
                        <span className="text-muted">{u.OldVersion || 'não instalado'}</span>
                        {' → '}
                        <span className="text-success">{u.Version || '—'}</span>
                      </td>
                      <td className="text-sm">{u.Origin || '—'}{u.Section ? <span className="text-muted"> · {u.Section}</span> : null}</td>
                      <td className="text-sm">{u.Priority || '—'}</td>
                      <td>
                        <button type="button" className="btn btn-secondary btn-sm" onClick={() => openChangelog(u)}>
                          <FileText size={14} /> Changelog
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Section>

      <Section
        icon={Archive}
        title="Versões instaladas"
        subtitle={`${installed.length} pacote(s) do Proxmox`}
        actions={
          <button type="button" className="btn btn-ghost btn-sm" onClick={() => setShowInstalled((v) => !v)}>
            {showInstalled ? 'Ocultar' : 'Mostrar'}
          </button>
        }
      >
        {!showInstalled ? (
          <p className="text-sm text-muted">Versões atuais dos pacotes principais do Proxmox VE (pveversion -v).</p>
        ) : installed.length === 0 ? (
          <EmptyState icon={Archive} title="Nenhuma versão informada" />
        ) : (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr><th>Pacote</th><th>Versão instalada</th><th>Estado</th></tr>
              </thead>
              <tbody>
                {installed.map((v) => (
                  <tr key={packageName(v)}>
                    <td><code>{packageName(v) || '—'}</code></td>
                    <td>{v.OldVersion || v.Version || '—'}</td>
                    <td className="text-sm text-muted">{v.CurrentState || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Section>

      <Section icon={ListTree} title="Repositórios APT">
        {repos.length === 0 ? (
          <EmptyState icon={ListTree} title="Nenhum repositório encontrado" />
        ) : (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr><th>Tipo</th><th>Arquivo</th><th>Repositório</th><th>Estado</th></tr>
              </thead>
              <tbody>
                {repos.map((repo, idx) => (
                  <tr key={`${repo.file}-${idx}`}>
                    <td><span className="badge badge-info">{repo.handle || 'outros'}</span></td>
                    <td><code>{repo.file || '—'}</code></td>
                    <td>
                      {(Array.isArray(repo.repos) ? repo.repos : []).map((line, i) => (
                        <div key={i}><code>{line}</code></div>
                      ))}
                    </td>
                    <td>
                      <span className={`badge ${repo.enabled === false ? 'badge-secondary' : 'badge-success'}`}>
                        {repo.enabled === false ? 'desabilitado' : 'ativo'}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Section>

      {changelog && (
        <Modal size="lg" icon={FileText} kicker="Changelog" title={changelog.name} onClose={() => setChangelog(null)}>
          {changelog.loading ? <Loading /> : <pre className="log-output">{changelog.text || 'Changelog vazio.'}</pre>}
        </Modal>
      )}
    </>
  );
}

export default UpdatesTab;
