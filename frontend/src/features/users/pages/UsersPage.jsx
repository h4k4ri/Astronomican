import React, { useState, useEffect } from 'react';
import { Users, Plus, Trash2, Edit, Shield, X, CheckCircle, Mail, LockKeyhole, Search, UserRound } from 'lucide-react';
import { usersService } from '../services/usersService';
import { rolesService } from '../../roles/services/rolesService';
import { PermissionGuard } from '../../auth/components/PermissionGuard';
import './UsersPage.css';
import { useConfirm, useToast } from '../../../shared/components/ui';
import { Modal } from '../../../shared/components/ui';
import { notifyLoadError } from '../../../shared/utils/loadError';

function UsersPage() {
  const confirm = useConfirm();
  const toast = useToast();
  const [users, setUsers] = useState([]);
  const [roles, setRoles] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [userModalOpen, setUserModalOpen] = useState(false);
  const [editingUser, setEditingUser] = useState(null);

  useEffect(() => {
    loadData();
  }, []);

  const loadData = async () => {
    try {
      setLoading(true);
      setError('');
      const [usersData, rolesData] = await Promise.all([
        usersService.getUsers(),
        rolesService.getRoles().catch((err) => { notifyLoadError(toast, 'os papéis', err); return []; }),
      ]);
      setUsers(Array.isArray(usersData) ? usersData : Array.isArray(usersData?.users) ? usersData.users : []);
      setRoles(Array.isArray(rolesData) ? rolesData : Array.isArray(rolesData?.roles) ? rolesData.roles : []);
    } catch (err) {
      setError(err.message || 'Falha ao carregar usuários');
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (id) => {
    if (!(await confirm({ title: 'Excluir usuário', message: 'O usuário perde o acesso imediatamente.', confirmLabel: 'Excluir', danger: true }))) return;
    try {
      await usersService.deleteUser(id);
      loadData();
    } catch (err) {
      setError(err.message || 'Falha ao deletar usuário');
    }
  };

  const openCreateModal = () => {
    setEditingUser(null);
    setUserModalOpen(true);
  };

  const openEditModal = (user) => {
    setEditingUser(user);
    setUserModalOpen(true);
  };

  const formatDate = (dateString) => {
    if (!dateString) return '-';
    return new Date(dateString).toLocaleString('pt-BR');
  };

  return (
    <div className="page">
      <div className="page-header">
        <h1 className="page-title">Usuários</h1>
        <PermissionGuard permission="users.write">
          <button className="btn btn-primary" onClick={openCreateModal}>
            <Plus size={18} /> Novo Usuário
          </button>
        </PermissionGuard>
      </div>

      {userModalOpen && (
        <UserModal
          user={editingUser}
          onClose={() => {
            setUserModalOpen(false);
            setEditingUser(null);
          }}
          onSuccess={() => {
            setUserModalOpen(false);
            setEditingUser(null);
            loadData();
          }}
          availableRoles={roles}
        />
      )}

      {error && <div className="error-message">{error}</div>}

      {loading ? (
        <div className="loading">
          <div className="spinner"></div>
        </div>
      ) : users.length === 0 ? (
        <div className="card">
          <div className="empty-state">
            <div className="empty-state-icon"><UserRound size={28} /></div>
            <h3 className="empty-state-title">Nenhum usuário cadastrado</h3>
            <p>Cadastre seu primeiro usuário.</p>
          </div>
        </div>
      ) : (
        <div className="users-list">
          {users.map((user) => (
            <div key={user.id} className="user-card">
              <div className="user-icon">
                <Users size={24} />
              </div>
              <div className="user-content">
                <div className="user-header">
                  <h3 className="user-name">{user.name}</h3>
                  <p className="user-email">{user.email}</p>
                </div>
                <div className="user-meta">
                  <span className="user-roles">
                    <Shield size={14} />
                    {user.roles && user.roles.length > 0
                      ? user.roles.join(', ')
                      : 'Sem papéis'}
                  </span>
                  <span className="user-date">
                    Criado em {formatDate(user.created_at)}
                  </span>
                </div>
              </div>
              <div className="user-aside">
                <div className="user-status">
                  <span className={`badge ${user.is_active ? 'badge-success' : 'badge-danger'}`}>
                    {user.is_active ? 'Ativo' : 'Inativo'}
                  </span>
                </div>
                <div className="user-actions">
                  <PermissionGuard permission="users.write">
                    <button
                      className="btn btn-secondary btn-sm"
                      onClick={() => openEditModal(user)}
                      title="Editar"
                    >
                      <Edit size={16} />
                    </button>
                  </PermissionGuard>
                  <PermissionGuard permission="users.delete">
                    <button
                      className="btn btn-danger btn-sm"
                      onClick={() => handleDelete(user.id)}
                      title="Deletar"
                    >
                      <Trash2 size={16} />
                    </button>
                  </PermissionGuard>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function UserModal({ user, onClose, onSuccess, availableRoles }) {
  const [formData, setFormData] = useState({
    name: user?.name || '',
    email: user?.email || '',
    password: '',
    is_active: user ? Boolean(user.is_active) : true,
    roles: Array.isArray(user?.roles) ? user.roles : [],
  });
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [roleFilter, setRoleFilter] = useState('');

  const filteredRoles = availableRoles.filter((role) => {
    const label = `${role.name || ''} ${role.description || ''}`.toLowerCase();
    return label.includes(roleFilter.trim().toLowerCase());
  });

  const handleSubmit = async (e) => {
    e.preventDefault();
    setLoading(true);
    setError('');
    try {
      const payload = {
        name: formData.name.trim(),
        email: formData.email.trim(),
        is_active: formData.is_active,
        roles: formData.roles,
      };

      if (user) {
        // An empty password leaves the current one unchanged.
        await usersService.updateUser(user.id, formData.password ? { ...payload, password: formData.password } : payload);
      } else {
        await usersService.createUser({
          ...payload,
          password: formData.password,
        });
      }

      onSuccess();
    } catch (err) {
      setError(err.message || `Falha ao ${user ? 'atualizar' : 'criar'} usuário`);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      size="lg"
      kicker={user ? 'Edição de acesso' : 'Novo acesso'}
      title={user ? 'Editar usuário' : 'Novo usuário'}
      description="Defina identidade, status e papéis em um único fluxo."
      onClose={onClose}
      className="user-modal-content"
    >
        <form className="identity-modal-form" onSubmit={handleSubmit}>
          {error && <div className="error-message">{error}</div>}

          <div className="identity-modal-layout">
            <div className="identity-modal-main">
              <section className="identity-section">
                <div className="identity-section-title">
                  <Users size={16} />
                  <span>Dados do usuário</span>
                </div>
                <div className="identity-form-grid">
                  <label className="identity-field">
                    <span>Nome completo</span>
                    <input
                      type="text"
                      value={formData.name}
                      onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                      placeholder="Ex: Maria Oliveira"
                      required
                    />
                  </label>
                  <label className="identity-field">
                    <span>E-mail</span>
                    <div className="identity-input-icon">
                      <Mail size={15} />
                      <input
                        type="email"
                        value={formData.email}
                        onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                        placeholder="maria@empresa.com"
                        required
                      />
                    </div>
                  </label>
                  {user && (
                    <label className="identity-field identity-field-wide">
                      <span>Nova senha (opcional)</span>
                      <div className="identity-input-icon">
                        <LockKeyhole size={15} />
                        <input
                          type="password"
                          value={formData.password}
                          onChange={(e) => setFormData({ ...formData, password: e.target.value })}
                          placeholder="Deixe em branco para manter a senha atual"
                          minLength={6}
                          autoComplete="new-password"
                        />
                      </div>
                    </label>
                  )}
                  {!user && (
                    <label className="identity-field identity-field-wide">
                      <span>Senha inicial</span>
                      <div className="identity-input-icon">
                        <LockKeyhole size={15} />
                        <input
                          type="password"
                          value={formData.password}
                          onChange={(e) => setFormData({ ...formData, password: e.target.value })}
                          placeholder="Defina a senha de primeiro acesso"
                          required
                        />
                      </div>
                    </label>
                  )}
                </div>
              </section>

              <section className="identity-section">
                <div className="identity-section-title">
                  <Shield size={16} />
                  <span>Papéis</span>
                </div>
                <div className="identity-search">
                  <Search size={15} />
                  <input
                    type="search"
                    value={roleFilter}
                    onChange={(e) => setRoleFilter(e.target.value)}
                    placeholder="Filtrar papéis"
                  />
                </div>
                <div className="chip-selector identity-chip-selector">
                  {availableRoles.length === 0 ? (
                    <div className="chip-empty">Nenhum papel disponível</div>
                  ) : filteredRoles.length === 0 ? (
                    <div className="chip-empty">Nenhum papel encontrado</div>
                  ) : (
                    filteredRoles.map((role) => {
                      const roleName = role.name;
                      const selected = formData.roles.includes(roleName);
                      return (
                        <button
                          key={role.id}
                          type="button"
                          className={`chip-option ${selected ? 'selected' : ''}`}
                          onClick={() =>
                            setFormData((current) => ({
                              ...current,
                              roles: selected
                                ? current.roles.filter((item) => item !== roleName)
                                : [...current.roles, roleName],
                            }))
                          }
                        >
                          {selected && <CheckCircle size={13} />}
                          {roleName}
                        </button>
                      );
                    })
                  )}
                </div>
              </section>
            </div>

            <aside className="identity-modal-aside">
              <div className="identity-summary-card">
                <span>Status</span>
                <label className="identity-toggle">
                  <input
                    type="checkbox"
                    checked={formData.is_active}
                    onChange={(e) => setFormData({ ...formData, is_active: e.target.checked })}
                  />
                  <strong>{formData.is_active ? 'Ativo' : 'Inativo'}</strong>
                </label>
              </div>
              <div className="identity-summary-card">
                <span>Papéis selecionados</span>
                <strong>{formData.roles.length}</strong>
                <p>{formData.roles.length > 0 ? formData.roles.join(', ') : 'Sem papel atribuído'}</p>
              </div>
            </aside>
          </div>

          <div className="modal-actions">
            <button type="button" className="btn btn-secondary" onClick={onClose}>Cancelar</button>
            <button type="submit" className="btn btn-primary" disabled={loading}>{loading ? (user ? 'Salvando...' : 'Criando...') : (user ? 'Salvar' : 'Criar')}</button>
          </div>
        </form>
    </Modal>
  );
}

export default UsersPage;
