import React, { useState, useEffect } from 'react';
import { Key, KeyRound } from 'lucide-react';
import { permissionsService } from '../services/permissionsService';
import './PermissionsPage.css';

function PermissionsPage() {
  const [permissions, setPermissions] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    loadPermissions();
  }, []);

  const loadPermissions = async () => {
    try {
      setLoading(true);
      setError('');
      const data = await permissionsService.getPermissions();
      setPermissions(Array.isArray(data) ? data : []);
    } catch (err) {
      setError(err.message || 'Falha ao carregar permissões');
    } finally {
      setLoading(false);
    }
  };

  const groupedPermissions = permissions.reduce((acc, perm) => {
    if (!acc[perm.resource]) {
      acc[perm.resource] = [];
    }
    acc[perm.resource].push(perm);
    return acc;
  }, {});

  const actionColors = {
    read: 'var(--color-success)',
    write: 'var(--color-warning)',
    delete: 'var(--color-danger)',
    execute: 'var(--color-primary)',
  };

  return (
    <div className="page">
      <div className="page-header">
        <h1 className="page-title">Permissões</h1>
      </div>

      {error && <div className="error-message">{error}</div>}

      {loading ? (
        <div className="loading">
          <div className="spinner"></div>
        </div>
      ) : Object.keys(groupedPermissions).length === 0 ? (
        <div className="card">
          <div className="empty-state">
            <div className="empty-state-icon"><KeyRound size={28} /></div>
            <h3 className="empty-state-title">Nenhuma permissão cadastrada</h3>
            <p>As permissões aparecerão aqui.</p>
          </div>
        </div>
      ) : (
        <div className="permissions-grid">
          {Object.entries(groupedPermissions).map(([resource, perms]) => (
            <div key={resource} className="permission-group">
              <div className="permission-group-header">
                <Key size={18} />
                <h3 className="permission-group-name">{resource}</h3>
              </div>
              <div className="permission-group-actions">
                {perms.map((perm) => (
                  <div
                    key={perm.id}
                    className="permission-item"
                    style={{ borderLeftColor: actionColors[perm.action] }}
                  >
                    <span className="permission-name">{perm.name}</span>
                    <span
                      className="permission-action"
                      style={{ color: actionColors[perm.action] }}
                    >
                      {perm.action}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export default PermissionsPage;
