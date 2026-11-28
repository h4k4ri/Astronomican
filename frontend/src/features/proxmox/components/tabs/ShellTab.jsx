import React from 'react';
import { Terminal, ScrollText } from 'lucide-react';

function ShellTab({ syslog, loading }) {
  if (loading) {
    return <div className="loading"><div className="spinner"></div></div>;
  }

  if (syslog.length === 0) {
    return (
      <div className="card">
        <div className="empty-state">
          <Terminal size={48} className="empty-state-icon" />
          <h3 className="empty-state-title">Nenhum log encontrado</h3>
        </div>
      </div>
    );
  }

  return (
    <div className="card">
      <div className="card-header">
        <h3 className="card-title"><ScrollText size={16} /> Syslog</h3>
        <span className="badge badge-info ml-2">{syslog.length} entradas</span>
      </div>
      <pre className="log-output" style={{ maxHeight: '600px', overflow: 'auto' }}>
        {syslog.map((line, idx) => (
          <div key={idx} className="log-line">{line}</div>
        ))}
      </pre>
    </div>
  );
}

export default ShellTab;
