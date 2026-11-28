import React from 'react';
import { createBrowserRouter, RouterProvider, Navigate, useParams } from 'react-router-dom';
import { AuthProvider } from '../features/auth/context/AuthContext';
import { FeedbackProvider } from '../shared/components/ui';
import RouteError from '../shared/components/ui/RouteError';
import { ProtectedRoute } from '../features/auth/components/ProtectedRoute';
import Layout from '../shared/components/Layout';
import LoginPage from '../features/auth/LoginPage';
import DashboardPage from '../features/dashboard/pages/DashboardPage';
import ConnectionsPage from '../features/proxmox/pages/ConnectionsPage';
import ConnectionFormPage from '../features/proxmox/pages/ConnectionFormPage';
import ConnectionDetailsPage from '../features/proxmox/pages/ConnectionDetailsPage';
import ClusterPage from '../features/proxmox/pages/ClusterPage';
import NodeDetailsPage from '../features/proxmox/pages/NodeDetailsPage';
import NodesPage from '../features/nodes/pages/NodesPage';
import NodeTerminalPage from '../features/nodes/pages/NodeTerminalPage';
import ExecucoesPage from '../features/execucoes/pages/ExecucoesPage';
import RobotsPage from '../features/robots/pages/RobotsPage';
import UsersPage from '../features/users/pages/UsersPage';
import RolesPage from '../features/roles/pages/RolesPage';
import PermissionsPage from '../features/permissions/pages/PermissionsPage';
import CloudInitPage from '../features/cloudinit/pages/CloudInitPage';
import PanelsPage from '../features/panels/pages/PanelsPage';
import IntegrationsPage from '../features/integrations/pages/IntegrationsPage';
import SessionsPage from '../features/sessions/pages/SessionsPage';
import ClusterOperationsPage from '../features/proxmox/pages/ClusterOperationsPage';
import AuditPage from '../features/audit/pages/AuditPage';
import MCPPage from '../features/mcp/pages/MCPPage';
import ContainersPage from '../features/containers/pages/ContainersPage';
import PBSPage from '../features/pbs/pages/PBSPage';
import AgentsPage from '../features/agents/pages/AgentsPage';

// /connections/:key/operations[/:section] moved to /operations/:key[/:section].
function LegacyOperationsRedirect() {
  const { connectionKey, section } = useParams();
  return <Navigate to={`/operations/${connectionKey}${section ? `/${section}` : ''}`} replace />;
}

const router = createBrowserRouter(
  [
    {
      path: '/login',
      element: <LoginPage />,
      errorElement: <RouteError />,
    },
    {
      path: '/',
      element: (
        <ProtectedRoute>
          <Layout />
        </ProtectedRoute>
      ),
      errorElement: <RouteError />,
      children: [
        {
          // Pathless wrapper: a page that throws renders the error inside the
          // layout, so navigation stays available.
          errorElement: <RouteError />,
          children: [
        {
          index: true,
          element: <Navigate to="/dashboard" replace />,
        },
        {
          path: 'dashboard',
          element: (
            <ProtectedRoute requiredPermission="dashboard.read">
              <DashboardPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'connections',
          element: (
            <ProtectedRoute requiredPermission="connections.read">
              <ConnectionsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'connections/new',
          element: (
            <ProtectedRoute requiredPermission="connections.write">
              <ConnectionFormPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'connections/:connectionKey',
          element: (
            <ProtectedRoute requiredPermission="connections.read">
              <ConnectionDetailsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'connections/:connectionKey/cluster',
          element: (
            <ProtectedRoute requiredPermission="connections.read">
              <ClusterPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'connections/:connectionKey/cluster/:section',
          element: (
            <ProtectedRoute requiredPermission="connections.read">
              <ClusterPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'nodes/:nodeKey',
          element: (
            <ProtectedRoute requiredPermission="nodes.read">
              <NodeDetailsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'nodes/:nodeKey/terminal',
          element: (
            <ProtectedRoute requiredPermission="nodes.execute">
              <NodeTerminalPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'nodes/:nodeKey/:section',
          element: (
            <ProtectedRoute requiredPermission="nodes.read">
              <NodeDetailsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'execucoes',
          element: (
            <ProtectedRoute requiredPermission="executions.read">
              <ExecucoesPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'robos',
          element: (
            <ProtectedRoute requiredPermission="executions.read">
              <RobotsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'nodes',
          element: (
            <ProtectedRoute requiredPermission="nodes.read">
              <NodesPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'users',
          element: (
            <ProtectedRoute requiredPermission="users.read">
              <UsersPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'roles',
          element: (
            <ProtectedRoute requiredPermission="roles.read">
              <RolesPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'permissions',
          element: (
            <ProtectedRoute requiredPermission="permissions.read">
              <PermissionsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'cloudinit',
          element: (
            <ProtectedRoute requiredPermission="cloudinit.read">
              <CloudInitPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'containers',
          element: (
            <ProtectedRoute requiredPermission="containers.read">
              <ContainersPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'panels',
          element: (
            <ProtectedRoute requiredPermission="dashboard.read">
              <PanelsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'integrations',
          element: (
            <ProtectedRoute requiredPermission="integrations.read">
              <IntegrationsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'sessions',
          element: (
            <ProtectedRoute requiredPermission="auth.sessions.read">
              <SessionsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'connections/:connectionKey/edit',
          element: (
            <ProtectedRoute requiredPermission="connections.write">
              <ConnectionFormPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'operations',
          element: (
            <ProtectedRoute requiredPermission="connections.read">
              <ClusterOperationsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'operations/:connectionKey',
          element: (
            <ProtectedRoute requiredPermission="connections.read">
              <ClusterOperationsPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'operations/:connectionKey/:section',
          element: (
            <ProtectedRoute requiredPermission="connections.read">
              <ClusterOperationsPage />
            </ProtectedRoute>
          ),
        },
        // Old addresses of the operations page.
        { path: 'connections/:connectionKey/operations', element: <LegacyOperationsRedirect /> },
        { path: 'connections/:connectionKey/operations/:section', element: <LegacyOperationsRedirect /> },
        {
          path: 'audit',
          element: (
            <ProtectedRoute requiredPermission="audit.read">
              <AuditPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'pbs',
          element: (
            <ProtectedRoute requiredPermission="pbs.connections.read">
              <PBSPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'pbs/:connectionId/:section?',
          element: (
            <ProtectedRoute requiredPermission="pbs.connections.read">
              <PBSPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'mcp',
          element: (
            <ProtectedRoute requiredPermission="mcp.read">
              <MCPPage />
            </ProtectedRoute>
          ),
        },
        {
          path: 'agents',
          element: (
            <ProtectedRoute requiredPermission="agents.read">
              <AgentsPage />
            </ProtectedRoute>
          ),
        },
          ],
        },
      ],
    },
  ],
  {
    future: {
      v7_startTransition: true,
      v7_relativeSplatPath: true,
    },
  }
);

function App() {
  return (
    <AuthProvider>
      <FeedbackProvider>
        <RouterProvider router={router} future={{ v7_startTransition: true }} />
      </FeedbackProvider>
    </AuthProvider>
  );
}

export default App;
