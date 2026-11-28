import React, { useState, useEffect } from 'react';
import { Outlet, NavLink } from 'react-router-dom';
import { ChevronLeft, ChevronRight, Menu, Server, Link2, LayoutDashboard, Shield, Users, Play, Bell, FileCode, Share2, KeyRound, ScrollText, Bot, PanelsTopLeft, History, KeySquare, Check, X, SlidersHorizontal } from 'lucide-react';
import { Container } from 'lucide-react';
import { HardDriveDownload } from 'lucide-react';
import { Cpu } from 'lucide-react';
import { useAuth } from '../../features/auth/context/AuthContext';
import { api } from '../../shared/services/api';
import { parsePermission } from '../../features/auth/utils/permissions';
import AstronomicanIcon from './AstronomicanIcon';
import { useToast } from './ui';
import { notifyLoadError } from '../utils/loadError';

// Grouped like the Astronomican navigation: infrastructure first.
const navSections = [
  {
    title: null,
    items: [
      { id: 'dashboard', label: 'Visão geral', icon: LayoutDashboard, permission: 'dashboard.read' },
      { id: 'panels', label: 'Painéis', icon: PanelsTopLeft, permission: 'dashboard.read' },
    ],
  },
  {
    title: 'Infraestrutura',
    items: [
      { id: 'connections', label: 'Clusters', icon: Link2, permission: 'connections.read' },
      { id: 'nodes', label: 'Nós', icon: Server, permission: 'nodes.read' },
      { id: 'operations', label: 'Operações', icon: SlidersHorizontal, permission: 'connections.read' },
      { id: 'pbs', label: 'Backup Server', icon: HardDriveDownload, permission: 'pbs.connections.read' },
      { id: 'agents', label: 'Agents', icon: Cpu, permission: 'agents.read' },
    ],
  },
  {
    title: 'Automação',
    items: [
      { id: 'cloudinit', label: 'Cloud-init', icon: FileCode, permission: 'cloudinit.read' },
      { id: 'containers', label: 'Containers', icon: Container, permission: 'containers.read' },
      { id: 'robos', label: 'Robôs', icon: Play, permission: 'executions.read' },
      { id: 'execucoes', label: 'Execuções', icon: History, permission: 'executions.read' },
    ],
  },
  {
    title: 'Observabilidade',
    items: [
      { id: 'audit', label: 'Auditoria', icon: ScrollText, permission: 'audit.read' },
      { id: 'integrations', label: 'Integrações', icon: Share2, permission: 'integrations.read' },
      { id: 'mcp', label: 'MCP', icon: Bot, permission: 'mcp.read' },
    ],
  },
  {
    title: 'Sistema',
    items: [
      { id: 'users', label: 'Usuários', icon: Users, permission: 'users.read' },
      { id: 'roles', label: 'Papéis', icon: Shield, permission: 'roles.read' },
      { id: 'permissions', label: 'Permissões', icon: KeySquare, permission: 'permissions.read' },
      { id: 'sessions', label: 'Sessões', icon: KeyRound, permission: 'auth.sessions.read' },
    ],
  },
];

function Layout() {
  const [isSidebarExpanded, setIsSidebarExpanded] = useState(true);
  const [isMobile, setIsMobile] = useState(false);
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);
  const [notifications, setNotifications] = useState([]);
  const [unreadCount, setUnreadCount] = useState(0);
  const [showNotifications, setShowNotifications] = useState(false);

  const { user, permissions, hasPermission, logout } = useAuth();
  const toast = useToast();

  useEffect(() => {
    const updateViewport = () => {
      const mobile = window.innerWidth <= 768;
      setIsMobile(mobile);
      if (mobile) {
        setIsMobileMenuOpen(false);
      }
    };

    updateViewport();
    window.addEventListener('resize', updateViewport);

    return () => {
      window.removeEventListener('resize', updateViewport);
    };
  }, []);

  useEffect(() => {
    fetchNotifications();
  }, []);

  const fetchNotifications = async () => {
    try {
      const data = await api.get('/notifications');
      setNotifications(Array.isArray(data) ? data : Array.isArray(data?.notifications) ? data.notifications : []);
      const unread = await api.get('/notifications/unread-count').catch(() => null);
      setUnreadCount(unread?.unread_count || 0);
    } catch (err) {
      notifyLoadError(toast, 'as notificações', err);
    }
  };

  const toggleSidebar = () => {
    if (isMobile) {
      setIsMobileMenuOpen(prev => !prev);
      return;
    }

    setIsSidebarExpanded(prev => !prev);
  };

  const closeMobileSidebar = () => {
    if (isMobile) {
      setIsMobileMenuOpen(false);
    }
  };

  const handleLogout = () => {
    logout();
  };

  const markAsRead = async (id) => {
    try {
      await api.put(`/notifications/${id}/read`);
      fetchNotifications();
    } catch (err) {
      toast.error(`Não foi possível marcar como lida: ${err.message || 'erro desconhecido'}`);
    }
  };

  const markAllAsRead = async () => {
    try {
      await api.post('/notifications/read-all');
      fetchNotifications();
    } catch (err) {
      toast.error(`Não foi possível marcar todas como lidas: ${err.message || 'erro desconhecido'}`);
    }
  };

  const deleteNotification = async (id) => {
    try {
      await api.delete(`/notifications/${id}`);
      fetchNotifications();
    } catch (err) {
      toast.error(`Não foi possível excluir a notificação: ${err.message || 'erro desconhecido'}`);
    }
  };

  const canSee = (item) => {
    if (!item.permission) return true;
    const [resource, action] = parsePermission(item.permission);
    return hasPermission(resource, action);
  };
  const visibleSections = navSections
    .map((section) => ({ ...section, items: section.items.filter(canSee) }))
    .filter((section) => section.items.length > 0);
  const showLabels = isSidebarExpanded || isMobile;

  return (
    <div className="layout" data-mobile-menu-open={isMobileMenuOpen ? 'true' : 'false'}>
      {isMobile && isMobileMenuOpen && (
        <button
          type="button"
          className="sidebar-backdrop"
          aria-label="Fechar menu"
          onClick={closeMobileSidebar}
        />
      )}

      <aside
        className={`sidebar ${isSidebarExpanded ? 'expanded' : 'collapsed'} ${isMobile ? 'mobile' : ''} ${isMobileMenuOpen ? 'mobile-open' : 'mobile-closed'}`}
        style={{
          width: isMobile ? 280 : (isSidebarExpanded ? 260 : 72),
        }}
      >
        <div className={`sidebar-header ${!isSidebarExpanded && !isMobile ? 'collapsed' : ''}`}>
          <div className="sidebar-logo" style={{ justifyContent: isSidebarExpanded || isMobile ? 'flex-start' : 'center' }}>
            {isSidebarExpanded || isMobile ? (
              <div className="brand-lockup">
                <AstronomicanIcon size={34} />
                <div className="sidebar-brand-mark">
                  <span>Astronomican</span>
                  <strong>Proxmox Console</strong>
                </div>
              </div>
            ) : null}
          </div>
        </div>

        <nav className="sidebar-nav">
          {visibleSections.map((section, i) => (
            <div className="nav-group" key={section.title || i}>
              {section.title && (showLabels ? (
                <div className="nav-group-title">{section.title}</div>
              ) : (
                <div className="nav-group-divider" aria-hidden="true" />
              ))}
              {section.items.map((item) => (
                <NavLink
                  key={item.id}
                  to={`/${item.id}`}
                  className={({ isActive }) => `nav-item ${isActive ? 'active' : ''}`}
                  onClick={closeMobileSidebar}
                  title={showLabels ? undefined : item.label}
                  aria-label={showLabels ? undefined : item.label}
                >
                  <item.icon className="nav-item-icon" size={20} />
                  {showLabels && <span className="nav-item-text">{item.label}</span>}
                </NavLink>
              ))}
            </div>
          ))}
        </nav>

        <div className="sidebar-toggle-area">
          <button
            className="sidebar-toggle-btn"
            onClick={toggleSidebar}
          >
            {isSidebarExpanded ? <ChevronLeft size={20} /> : <ChevronRight size={20} />}
          </button>
        </div>
      </aside>

      <div className="main-wrapper" style={{ marginLeft: isMobile ? 0 : (isSidebarExpanded ? 260 : 72), transition: 'margin-left 0.3s ease-in-out' }}>
        <header className="topbar">
          <div className="topbar-left">
            <button
              type="button"
              className="topbar-menu-btn"
              onClick={toggleSidebar}
              aria-label={isMobileMenuOpen ? 'Fechar menu' : 'Abrir menu'}
            >
              <Menu size={18} />
            </button>
            {!isSidebarExpanded && !isMobile && (
              <div className="brand-lockup">
                <AstronomicanIcon size={28} />
                <div className="topbar-brand-mark">
                  <span>Astronomican</span>
                  <strong>Proxmox Console</strong>
                </div>
              </div>
            )}
          </div>
          <div className="topbar-right">
            {user && (
              <span className="topbar-user">{user.name || user.email}</span>
            )}
            <div className="notification-wrapper">
              <button
                className="topbar-btn-icon"
                onClick={() => setShowNotifications(!showNotifications)}
                title="Notificações"
              >
                <Bell size={18} />
                {unreadCount > 0 && (
                  <span className="notification-badge">{unreadCount > 9 ? '9+' : unreadCount}</span>
                )}
              </button>
              {showNotifications && (
                <div className="notification-dropdown">
                  <div className="notification-header">
                    <span>Notificações</span>
                    {unreadCount > 0 && (
                      <button className="mark-all-read" onClick={markAllAsRead}>
                        Marcar todas como lidas
                      </button>
                    )}
                  </div>
                  <div className="notification-list">
                    {notifications.length === 0 ? (
                      <div className="notification-empty">Nenhuma notificação</div>
                    ) : (
                      notifications.map((notif) => (
                        <div
                          key={notif.id}
                          className={`notification-item ${notif.is_read ? 'read' : 'unread'}`}
                        >
                          <div className="notification-content">
                            <div className="notification-title">{notif.title}</div>
                            {notif.message && (
                              <div className="notification-message">{notif.message}</div>
                            )}
                            <div className="notification-time">
                              {new Date(notif.created_at).toLocaleString('pt-BR')}
                            </div>
                          </div>
                          <div className="notification-actions">
                            {!notif.is_read && (
                              <button
                                className="notif-btn"
                                onClick={() => markAsRead(notif.id)}
                                title="Marcar como lida"
                                aria-label="Marcar como lida"
                              >
                                <Check size={14} />
                              </button>
                            )}
                            <button
                              className="notif-btn delete"
                              onClick={() => deleteNotification(notif.id)}
                              title="Excluir"
                              aria-label="Excluir notificação"
                            >
                              <X size={14} />
                            </button>
                          </div>
                        </div>
                      ))
                    )}
                  </div>
                </div>
              )}
            </div>
            <button className="topbar-btn logout-btn" onClick={handleLogout}>
              <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/>
                <polyline points="16 17 21 12 16 7"/>
                <line x1="21" y1="12" x2="9" y2="12"/>
              </svg>
              <span className="topbar-btn-text">Sair</span>
            </button>
          </div>
        </header>
        <main className="main-content">
          <Outlet />
        </main>
      </div>
    </div>
  );
}

export default Layout;
