import React from 'react';
import { Scan, FolderTree, Layers, Disc, Database } from 'lucide-react';

function ScanTab({ scanNfs, scanLvm, scanIscsi, scanZfs, loading }) {
  if (loading) {
    return <div className="loading"><div className="spinner"></div></div>;
  }

  const hasAnyScan = scanNfs.length > 0 || scanLvm.length > 0 || scanIscsi.length > 0 || scanZfs.length > 0;

  if (!hasAnyScan) {
    return (
      <div className="card">
        <div className="empty-state">
          <Scan size={48} className="empty-state-icon" />
          <h3 className="empty-state-title">Nenhum resultado de scan encontrado</h3>
          <p className="empty-state-text">Execute um scan para descobrir storage disponível</p>
        </div>
      </div>
    );
  }

  return (
    <div>
      {scanNfs.length > 0 && (
        <div className="card mb-4">
          <div className="card-header">
            <h3 className="card-title"><FolderTree size={16} /> NFS</h3>
          </div>
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr>
                  <th>Servidor</th>
                  <th>Caminho</th>
                  <th>Export</th>
                </tr>
              </thead>
              <tbody>
                {scanNfs.map((nfs, idx) => (
                  <tr key={idx}>
                    <td><code>{nfs.server || '-'}</code></td>
                    <td><code>{nfs.path || nfs.export || '-'}</code></td>
                    <td><code>{nfs.export || '-'}</code></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {scanLvm.length > 0 && (
        <div className="card mb-4">
          <div className="card-header">
            <h3 className="card-title"><Layers size={16} /> LVM</h3>
          </div>
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr>
                  <th>VG</th>
                  <th>PE Size</th>
                  <th>Free PE</th>
                  <th>Total PE</th>
                </tr>
              </thead>
              <tbody>
                {scanLvm.map((lvm, idx) => (
                  <tr key={idx}>
                    <td><code>{lvm.vg || lvm.name || '-'}</code></td>
                    <td>{lvm.pe_size || '-'}</td>
                    <td>{lvm.free_pe || lvm.free || '-'}</td>
                    <td>{lvm.total_pe || lvm.total || '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {scanIscsi.length > 0 && (
        <div className="card mb-4">
          <div className="card-header">
            <h3 className="card-title"><Disc size={16} /> iSCSI</h3>
          </div>
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr>
                  <th>Portal</th>
                  <th>Target</th>
                  <th>IQN</th>
                </tr>
              </thead>
              <tbody>
                {scanIscsi.map((iscsi, idx) => (
                  <tr key={idx}>
                    <td><code>{iscsi.portal || '-'}</code></td>
                    <td><code>{iscsi.target || '-'}</code></td>
                    <td><code className="text-muted">{iscsi.iqn || '-'}</code></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {scanZfs.length > 0 && (
        <div className="card mb-4">
          <div className="card-header">
            <h3 className="card-title"><Database size={16} /> ZFS</h3>
          </div>
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr>
                  <th>Pool</th>
                  <th>Tamanho</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {scanZfs.map((zfs, idx) => (
                  <tr key={idx}>
                    <td><code>{zfs.pool || zfs.name || '-'}</code></td>
                    <td>{zfs.size || '-'}</td>
                    <td><span className={`badge ${zfs.status === 'ONLINE' ? 'badge-success' : 'badge-warning'}`}>{zfs.status || '-'}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}

export default ScanTab;
