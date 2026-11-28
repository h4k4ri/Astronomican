import React from 'react';
import { Link } from 'react-router-dom';
import { ArrowLeft } from 'lucide-react';
import './ui.css';

/** Page title block: optional back link, icon, title, subtitle and actions. */
export function PageHeader({ icon: Icon, title, subtitle, back, actions, children }) {
  return (
    <header className="ui-page-header">
      <div className="ui-page-header__main">
        {back && (
          <Link to={back.to} className="ui-page-header__back">
            <ArrowLeft size={14} /> {back.label}
          </Link>
        )}
        <div className="ui-page-header__title-row">
          {Icon && (
            <span className="ui-page-header__icon" aria-hidden="true">
              <Icon size={20} />
            </span>
          )}
          <div>
            <h1 className="ui-page-header__title">{title}</h1>
            {subtitle && <p className="ui-page-header__subtitle">{subtitle}</p>}
          </div>
        </div>
        {children}
      </div>
      {actions && <div className="ui-page-header__actions">{actions}</div>}
    </header>
  );
}

/** Card with a titled header and optional actions. */
export function Section({ icon: Icon, title, subtitle, actions, children, className = '', flush = false }) {
  return (
    <section className={`card ui-section ${flush ? 'ui-section--flush' : ''} ${className}`}>
      {(title || actions) && (
        <div className="ui-section__header">
          <div className="ui-section__heading">
            {Icon && <Icon size={16} className="ui-section__icon" aria-hidden="true" />}
            <div>
              {title && <h3 className="ui-section__title">{title}</h3>}
              {subtitle && <p className="ui-section__subtitle">{subtitle}</p>}
            </div>
          </div>
          {actions && <div className="ui-section__actions">{actions}</div>}
        </div>
      )}
      <div className="ui-section__body">{children}</div>
    </section>
  );
}

/** Tab strip. items: [{ id, label, icon?, count? }] */
export function Tabs({ items, value, onChange, className = '' }) {
  return (
    <div className={`tabs ui-tabs ${className}`} role="tablist">
      {items.map(({ id, label, icon: Icon, count }) => (
        <button
          key={id}
          type="button"
          role="tab"
          aria-selected={value === id}
          className={`tab ${value === id ? 'active' : ''}`}
          onClick={() => onChange(id)}
        >
          {Icon && <Icon size={15} aria-hidden="true" />}
          <span>{label}</span>
          {count !== undefined && count !== null && <span className="ui-tabs__count">{count}</span>}
        </button>
      ))}
    </div>
  );
}

export function EmptyState({ icon: Icon, title, description, action }) {
  return (
    <div className="ui-empty">
      {Icon && (
        <span className="ui-empty__icon" aria-hidden="true">
          <Icon size={26} />
        </span>
      )}
      {title && <h3 className="ui-empty__title">{title}</h3>}
      {description && <p className="ui-empty__desc">{description}</p>}
      {action && <div className="ui-empty__action">{action}</div>}
    </div>
  );
}

export function Loading({ label = 'Carregando…' }) {
  return (
    <div className="loading" role="status" aria-label={label}>
      <div className="spinner"></div>
    </div>
  );
}

/** Label/value grid. items: [[label, value], …] */
export function KeyValue({ items }) {
  return (
    <dl className="ui-kv">
      {items.map(([k, v]) => (
        <React.Fragment key={k}>
          <dt>{k}</dt>
          <dd>{v === undefined || v === null || v === '' ? '—' : v}</dd>
        </React.Fragment>
      ))}
    </dl>
  );
}
