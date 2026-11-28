import React from 'react';
import { useAuth } from '../context/AuthContext';
import { parsePermission } from '../utils/permissions';

export function PermissionGuard({ permission, permissions: requiredPermissions, requiresAll = false, children, fallback = null }) {
  const { hasPermission, hasAnyPermission, hasAllPermissions } = useAuth();

  let hasAccess = false;

  if (permission) {
    const [resource, action] = parsePermission(permission);
    hasAccess = hasPermission(resource, action);
  } else if (requiredPermissions) {
    if (requiresAll) {
      hasAccess = hasAllPermissions(requiredPermissions);
    } else {
      hasAccess = hasAnyPermission(requiredPermissions);
    }
  }

  if (!hasAccess) {
    return fallback;
  }

  return children;
}

export function PermissionGate({ permission, children, fallback = null }) {
  return (
    <PermissionGuard permission={permission} fallback={fallback}>
      {children}
    </PermissionGuard>
  );
}
