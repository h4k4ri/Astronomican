import React, { createContext, useContext, useState, useEffect, useCallback } from 'react';
import { authService } from '../services/authService';
import { parsePermission } from '../utils/permissions';

const AuthContext = createContext(null);

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null);
  const [permissions, setPermissions] = useState([]);
  const [isAuthenticated, setIsAuthenticated] = useState(false);
  const [isLoading, setIsLoading] = useState(true);

  const login = useCallback(async (email, password) => {
    const response = await authService.login(email, password);
    setUser(response.user);
    setPermissions(response.permissions || []);
    setIsAuthenticated(true);
    return response;
  }, []);

  const logout = useCallback(async () => {
    try {
      await authService.logout();
    } catch (error) {
      console.error('Logout error:', error);
    } finally {
      setUser(null);
      setPermissions([]);
      setIsAuthenticated(false);
    }
  }, []);

  const logoutAll = useCallback(async () => {
    try {
      await authService.logoutAll();
    } finally {
      setUser(null);
      setPermissions([]);
      setIsAuthenticated(false);
    }
  }, []);

  const refreshToken = useCallback(async () => {
    try {
      const response = await authService.refresh();
      setUser(response.user);
      setPermissions(response.permissions || []);
      setIsAuthenticated(true);
      return response;
    } catch (error) {
      setUser(null);
      setPermissions([]);
      setIsAuthenticated(false);
      throw error;
    }
  }, []);

  const hasPermission = useCallback((resource, action) => {
    const permissionString = `${resource}.${action}`;
    return permissions.includes(permissionString);
  }, [permissions]);

  const hasAnyPermission = useCallback((requiredPermissions) => {
    return requiredPermissions.some(perm => {
      if (typeof perm === 'string') {
        return permissions.includes(perm);
      }
      const [resource, action] = parsePermission(perm);
      return hasPermission(resource, action);
    });
  }, [permissions, hasPermission]);

  const hasAllPermissions = useCallback((requiredPermissions) => {
    return requiredPermissions.every(perm => {
      if (typeof perm === 'string') {
        return permissions.includes(perm);
      }
      const [resource, action] = parsePermission(perm);
      return hasPermission(resource, action);
    });
  }, [permissions, hasPermission]);

  useEffect(() => {
    const initAuth = async () => {
      try {
        const response = await authService.me();
        setUser(response.user);
        setPermissions(response.permissions || []);
        setIsAuthenticated(true);
      } catch (error) {
        try {
          await refreshToken();
        } catch (refreshError) {
          console.log('No valid session found');
        }
      } finally {
        setIsLoading(false);
      }
    };

    initAuth();
  }, [refreshToken]);

  const value = {
    user,
    permissions,
    isAuthenticated,
    isLoading,
    login,
    logout,
    logoutAll,
    refreshToken,
    hasPermission,
    hasAnyPermission,
    hasAllPermissions,
  };

  return (
    <AuthContext.Provider value={value}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error('useAuth must be used within an AuthProvider');
  }
  return context;
}
