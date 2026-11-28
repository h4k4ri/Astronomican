import React from 'react';
import { List } from 'lucide-react';
import { formatTaskStarttime } from './utils';

function TasksTab({ tasks, loading }) {
  if (loading) {
    return <div className="loading"><div className="spinner"></div></div>;
  }

  if (tasks.length === 0) {
    return (
      <div className="card">
        <div className="empty-state">
          <List size={48} className="empty-state-icon" />
          <h3 className="empty-state-title">Nenhuma tarefa encontrada</h3>
        </div>
      </div>
    );
  }

  return (
    <div className="card">
      <div className="table-header">
        <h3 className="table-title"><List size={18} style={{ marginRight: 8 }} />Tarefas</h3>
        <span className="badge badge-info">{tasks.length}</span>
      </div>
      <table className="table">
        <thead>
          <tr>
            <th>UPID</th>
            <th>Tipo</th>
            <th>Status</th>
            <th>Início</th>
          </tr>
        </thead>
        <tbody>
          {tasks.map((task, idx) => {
            const start = formatTaskStarttime(task.starttime);
            return (
              <tr key={idx}>
                <td className="font-medium text-sm">{task.upid || '-'}</td>
                <td>{task.type || '-'}</td>
                <td>
                  <span className={`badge ${task.status === 'running' ? 'badge-warning' : 'badge-success'}`}>
                    {task.status || 'unknown'}
                  </span>
                </td>
                <td className="text-sm text-muted" title={start.absolute || undefined}>
                  {start.relative}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export default TasksTab;
