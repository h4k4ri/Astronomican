import React from 'react';

// Plain button tab strip used by the guest modals (buttons keep role=button).
function TabStrip({ items, value, onChange }) {
  return (
    <div className="tabs mb-4">
      {items.map(({ id, label, icon: Icon }) => (
        <button key={id} type="button" className={`tab ${value === id ? 'active' : ''}`} onClick={() => onChange(id)}>
          <Icon size={16} /> {label}
        </button>
      ))}
    </div>
  );
}

export default TabStrip;
