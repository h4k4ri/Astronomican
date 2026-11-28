import { useAuth } from '../context/AuthContext';

export function usePermission(resource, action) {
  const { hasPermission } = useAuth();
  return hasPermission(resource, action);
}