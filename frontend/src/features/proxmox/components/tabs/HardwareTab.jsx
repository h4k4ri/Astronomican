import React from 'react';
import { Cpu, Usb } from 'lucide-react';

function HardwareTab({ pciDevices, usbDevices, loading }) {
  if (loading) {
    return <div className="loading"><div className="spinner"></div></div>;
  }

  return (
    <div>
      <div className="card mb-4">
        <div className="card-header">
          <h3 className="card-title"><Cpu size={16} /> Dispositivos PCI</h3>
          {pciDevices.length > 0 && <span className="badge badge-info ml-2">{pciDevices.length}</span>}
        </div>
        {pciDevices.length > 0 ? (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr>
                  <th>Dispositivo</th>
                  <th>Vendor</th>
                  <th>Classe</th>
                  <th>PCI ID</th>
                </tr>
              </thead>
              <tbody>
                {pciDevices.map((dev, idx) => (
                  <tr key={idx}>
                    <td><code>{dev.device || dev.name || '-'}</code></td>
                    <td>{dev.vendor || '-'}</td>
                    <td><span className="badge badge-secondary">{dev.class_id || '-'}</span></td>
                    <td><code className="text-muted">{dev.pci_id || dev.id || '-'}</code></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="empty-state">
            <Cpu size={48} className="empty-state-icon" />
            <p className="empty-state-text">Nenhum dispositivo PCI encontrado</p>
          </div>
        )}
      </div>

      <div className="card">
        <div className="card-header">
          <h3 className="card-title"><Usb size={16} /> Dispositivos USB</h3>
          {usbDevices.length > 0 && <span className="badge badge-info ml-2">{usbDevices.length}</span>}
        </div>
        {usbDevices.length > 0 ? (
          <div className="table-responsive">
            <table className="table">
              <thead>
                <tr>
                  <th>Dispositivo</th>
                  <th>Vendor</th>
                  <th>Classe</th>
                  <th>USB ID</th>
                </tr>
              </thead>
              <tbody>
                {usbDevices.map((dev, idx) => (
                  <tr key={idx}>
                    <td><code>{dev.device || dev.name || '-'}</code></td>
                    <td>{dev.vendor || '-'}</td>
                    <td><span className="badge badge-secondary">{dev.class_id || '-'}</span></td>
                    <td><code className="text-muted">{dev.usb_id || dev.id || '-'}</code></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="empty-state">
            <Usb size={48} className="empty-state-icon" />
            <p className="empty-state-text">Nenhum dispositivo USB encontrado</p>
          </div>
        )}
      </div>
    </div>
  );
}

export default HardwareTab;
