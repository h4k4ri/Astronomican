import React from 'react';
import { Link } from 'react-router-dom';
import { ArrowRight } from 'lucide-react';
import './ResourceCard.css';

export function ResourceCard({
  icon: Icon,
  iconBg = 'var(--gradient-primary)',
  name,
  subtitle,
  meta,
  status,
  statusColor,
  actions = [],
  href,
  horizontal = false,
}) {
  const CardWrapper = href ? Link : 'div';
  const cardProps = href ? { to: href } : {};

  return (
    <CardWrapper {...cardProps} className={`resource-card ${horizontal ? 'resource-card-horizontal' : ''}`}>
      <div className="resource-card-icon" style={{ background: iconBg }}>
        <Icon size={20} />
      </div>

      <div className="resource-card-content">
        <h3 className="resource-card-name">{name}</h3>
        {subtitle && <p className="resource-card-subtitle">{subtitle}</p>}
        {meta && <p className="resource-card-meta">{meta}</p>}
      </div>

      {status && (
        <div className="resource-card-status" style={{ backgroundColor: statusColor }}>
          {status}
        </div>
      )}

      {actions.length > 0 && (
        <div className="resource-card-actions">
          {actions.map((action, idx) => (
            <button
              key={idx}
              onClick={(e) => {
                e.preventDefault();
                e.stopPropagation();
                action.onClick?.();
              }}
              className={`btn btn-sm ${action.variant || 'btn-secondary'}`}
              title={action.label}
            >
              <action.icon size={14} />
            </button>
          ))}
        </div>
      )}

      {href && <ArrowRight size={16} className="resource-card-arrow" />}
    </CardWrapper>
  );
}