import React, { useState, useEffect } from 'react';
import { Shield, Trash2, Lock, Plus, X, Edit, CheckCircle, Search, FileText } from 'lucide-react';
import { rolesService } from '../services/rolesService';
import { permissionsService } from '../../permissions/services/permissionsService';
import { PermissionGuard } from '../../auth/components/PermissionGuard';
import './RolesPage.css';
import { useConfirm, useToast } from '../../../shared/components/ui';
import { Modal } from '../../../shared/components/ui';
import { notifyLoadError } from '../../../shared/utils/loadError';

function RolesPage() {
  const confirm = useConfirm();
  const toast = useToast();
  const [roles, setRoles] = useState([]);
  const [permissions, setPermissions] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [roleModalOpen, setRoleModalOpen] = useState(false);
  const [editingRole, setEditingRole] = useState(null);

  useEffect(() => {
    loadData();
  }, []);

  const loadData = async () => {
    try {
      setLoading(true);
      setError('');
      const [rolesData, permissionsData] = await Promise.all([
        rolesService.getRoles(),
        permissionsService.getPermissions().catch((err) => { notifyLoadError(toast, 'as permissões', err); return []; }),
      ]);
      setRoles(Array.isArray(rolesData) ? rolesData : Array.isArray(rolesData?.roles) ? rolesData.roles : []);
      setPermissions(Array.isArray(permissionsData) ? permissionsData : Array.isArray(permissionsData?.permissions) ? permissionsData.permissions : []);
    } catch (err) {
      setError(err.message || 'Falha ao carregar papéis');
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (id, isSystem) => {
    if (isSystem) {
      toast.warning('Papéis de sistema não podem ser excluídos.');
      return;
    }
    if (!(await confirm({ title: 'Excluir papel', message: 'Usuários com este papel perdem as permissões dele.', confirmLabel: 'Excluir', danger: true }))) return;
    try {
      await rolesService.deleteRole(id);
      loadData();
    } catch (err) {
      setError(err.message || 'Falha ao deletar papel');
    }
  };

  const openCreateModal = () => {
    setEditingRole(null);
    setRoleModalOpen(true);
  };

  const openEditModal = (role) => {
    setEditingRole(role);
    setRoleModalOpen(true);
  };

  return (
    <div className="page">
      <div className="page-header">
        <h1 className="page-title">Papéis</h1>
        <PermissionGuard permission="roles.write">
          <button className="btn btn-primary" onClick={openCreateModal}>
            <Plus size={18} /> Novo Papel
          </button>
        </PermissionGuard>
      </div>

      {roleModalOpen && (
        <RoleModal
          role={editingRole}
          onClose={() => {
            setRoleModalOpen(false);
            setEditingRole(null);
          }}
          onSuccess={() => {
            setRoleModalOpen(false);
            setEditingRole(null);
            loadData();
          }}
          availablePermissions={permissions}
        />
      )}

      {error && <div className="error-message">{error}</div>}

      {loading ? (
        <div className="loading">
          <div className="spinner"></div>
        </div>
      ) : roles.length === 0 ? (
        <div className="card">
          <div className="empty-state">
            <div className="empty-state-icon"><Shield size={28} /></div>
            <h3 className="empty-state-title">Nenhum papel cadastrado</h3>
            <p>Cadastre seu primeiro papel.</p>
          </div>
        </div>
      ) : (
        <div className="roles-list">
          {roles.map((role) => (
            <div key={role.id} className="role-card">
              <div className="role-icon">
                <Shield size={24} />
              </div>
              <div className="role-content">
                <div className="role-header">
                  <div className="role-title-row">
                    <h3 className="role-name">{role.name}</h3>
                    {role.is_system && (
                      <span className="badge badge-info">
                        <Lock size={12} /> Sistema
                      </span>
                    )}
                  </div>
                  {role.description && (
                    <p className="role-description">{role.description}</p>
                  )}
                </div>
                <div className="role-permissions">
                  <span className="permissions-label">Permissões:</span>
                  <div className="permissions-list">
                    {role.permissions && role.permissions.length > 0 ? (
                      role.permissions.map((perm) => (
                        <span key={perm} className="permission-badge">
                          {perm}
                        </span>
                      ))
                    ) : (
                      <span className="no-permissions">Sem permissões</span>
                    )}
                  </div>
                </div>
              </div>
              <div className="role-actions">
                <PermissionGuard permission="roles.write">
                  {!role.is_system && (
                    <button
                      className="btn btn-secondary btn-sm"
                      onClick={() => openEditModal(role)}
                      title="Editar"
                    >
                      <Edit size={16} />
                    </button>
                  )}
                </PermissionGuard>
                <PermissionGuard permission="roles.delete">
                  {!role.is_system && (
                    <button
                      className="btn btn-danger btn-sm"
                      onClick={() => handleDelete(role.id, role.is_system)}
                      title="Deletar"
                    >
                      <Trash2 size={16} />
                    </button>
                  )}
                </PermissionGuard>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function RoleModal({ role, onClose, onSuccess, availablePermissions }) {
  const [formData, setFormData] = useState({
    name: role?.name || '',
    description: role?.description || '',
    permissions: Array.isArray(role?.permissions) ? role.permissions : [],
  });
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [permissionFilter, setPermissionFilter] = useState('');

  const filteredPermissions = availablePermissions.filter((permission) => {
    const label = `${permission.name || ''} ${permission.description || ''} ${permission.resource || ''}`.toLowerCase();
    return label.includes(permissionFilter.trim().toLowerCase());
  });

  const handleSubmit = async (e) => {
    e.preventDefault();
    setLoading(true);
    setError('');
    try {
      const payload = {
        name: formData.name.trim(),
        description: formData.description.trim(),
        permissions: formData.permissions,
      };

      if (role) {
        await rolesService.updateRole(role.id, payload);
      } else {
        await rolesService.createRole(payload);
      }

      onSuccess();
    } catch (err) {
      setError(err.message || `Falha ao ${role ? 'atualizar' : 'criar'} papel`);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      size="lg"
      kicker={role ? 'Edição de papel' : 'Novo conjunto'}
      title={role ? 'Editar papel' : 'Novo papel'}
      description="Monte o papel com uma descrição curta e permissões selecionáveis."
      onClose={onClose}
      className="role-modal-content"
    >
        <form className="identity-modal-form" onSubmit={handleSubmit}>
          {error && <div className="error-message">{error}</div>}

          <div className="identity-modal-layout">
            <div className="identity-modal-main">
              <section className="identity-section">
                <div className="identity-section-title">
                  <FileText size={16} />
                  <span>Identidade do papel</span>
                </div>
                <div className="identity-form-grid">
                  <label className="identity-field identity-field-wide">
                    <span>Nome</span>
                    <input
                      type="text"
                      value={formData.name}
                      onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                      placeholder="Ex: Operador Proxmox"
                      required
                    />
                  </label>
                  <label className="identity-field identity-field-wide">
                    <span>Descrição</span>
                    <textarea
                      value={formData.description}
                      onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                      placeholder="Explique onde esse papel deve ser usado"
                      rows={3}
                    />
                  </label>
                </div>
              </section>

              <section className="identity-section">
                <div className="identity-section-title">
                  <Shield size={16} />
                  <span>Permissões</span>
                </div>
                <div className="identity-search">
                  <Search size={15} />
                  <input
                    type="search"
                    value={permissionFilter}
                    onChange={(e) => setPermissionFilter(e.target.value)}
                    placeholder="Filtrar permissões"
                  />
                </div>
                <div className="chip-selector identity-chip-selector">
                  {availablePermissions.length === 0 ? (
                    <div className="chip-empty">Nenhuma permissão disponível</div>
                  ) : filteredPermissions.length === 0 ? (
                    <div className="chip-empty">Nenhuma permissão encontrada</div>
                  ) : (
                    filteredPermissions.map((perm) => {
                      const permName = perm.name;
                      const selected = formData.permissions.includes(permName);
                      return (
                        <button
                          key={perm.id}
                          type="button"
                          className={`chip-option ${selected ? 'selected' : ''}`}
                          onClick={() =>
                            setFormData((current) => ({
                              ...current,
                              permissions: selected
                                ? current.permissions.filter((item) => item !== permName)
                                : [...current.permissions, permName],
                            }))
                          }
                        >
                          {selected && <CheckCircle size={13} />}
                          {permName}
                        </button>
                      );
                    })
                  )}
                </div>
              </section>
            </div>

            <aside className="identity-modal-aside">
              <div className="identity-summary-card">
                <span>Permissões selecionadas</span>
                <strong>{formData.permissions.length}</strong>
                <p>{formData.permissions.length > 0 ? formData.permissions.join(', ') : 'Sem permissão atribuída'}</p>
              </div>
              <div className="identity-summary-card">
                <span>Tipo</span>
                <strong>{role ? 'Customizado' : 'Novo'}</strong>
                <p>Papéis customizados podem ser editados e removidos depois.</p>
              </div>
            </aside>
          </div>

          <div className="modal-actions">
            <button type="button" className="btn btn-secondary" onClick={onClose}>Cancelar</button>
            <button type="submit" className="btn btn-primary" disabled={loading}>{loading ? (role ? 'Salvando...' : 'Criando...') : (role ? 'Salvar' : 'Criar')}</button>
          </div>
        </form>
    </Modal>
  );
}

export default RolesPage;
