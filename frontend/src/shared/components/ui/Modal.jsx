import React, { useEffect, useId, useRef } from 'react';
import { createPortal } from 'react-dom';
import { X } from 'lucide-react';
import './ui.css';

// Open modals, innermost last: Escape and focus belong to the top one only.
const stack = [];

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

/**
 * The app's single modal.
 *
 * Rendered in a portal on <body>, so nesting (an action dialog over the VM
 * modal) never depends on a parent's positioning. Escape closes the topmost
 * modal, focus moves inside on open and returns to the opener on close, and
 * the page behind does not scroll.
 *
 * props: title, kicker, description, icon, size ('sm'|'md'|'lg'|'xl'),
 *        footer, onClose, closeOnOverlay (default true), children, className
 */
function Modal({ title, kicker, description, icon: Icon, size = 'md', footer, onClose, closeOnOverlay = true, children, className = '' }) {
  const panelRef = useRef(null);
  const titleId = useId();
  const tokenRef = useRef({});
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    const token = tokenRef.current;
    stack.push(token);
    const opener = document.activeElement;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';

    const first = panelRef.current?.querySelector('[data-autofocus]') || panelRef.current?.querySelector(FOCUSABLE);
    (first || panelRef.current)?.focus({ preventScroll: true });

    const onKey = (event) => {
      if (stack[stack.length - 1] !== token) return;
      if (event.key === 'Escape') {
        event.stopPropagation();
        onCloseRef.current?.();
      } else if (event.key === 'Tab' && panelRef.current) {
        const items = [...panelRef.current.querySelectorAll(FOCUSABLE)];
        if (items.length === 0) return;
        const firstItem = items[0];
        const lastItem = items[items.length - 1];
        if (event.shiftKey && document.activeElement === firstItem) {
          event.preventDefault();
          lastItem.focus();
        } else if (!event.shiftKey && document.activeElement === lastItem) {
          event.preventDefault();
          firstItem.focus();
        }
      }
    };
    document.addEventListener('keydown', onKey, true);

    return () => {
      document.removeEventListener('keydown', onKey, true);
      const i = stack.indexOf(token);
      if (i >= 0) stack.splice(i, 1);
      if (stack.length === 0) document.body.style.overflow = previousOverflow;
      if (opener && typeof opener.focus === 'function' && document.contains(opener)) opener.focus({ preventScroll: true });
    };
  }, []);

  return createPortal(
    <div
      className="ui-modal-overlay"
      onMouseDown={(e) => {
        e.stopPropagation();
        if (closeOnOverlay && e.target === e.currentTarget) onClose?.();
      }}
      // React bubbles portal events through the component tree: without this,
      // a click inside a modal opened from a clickable row also "clicks" the row.
      onClick={(e) => e.stopPropagation()}
    >
      <div
        ref={panelRef}
        className={`ui-modal ui-modal--${size} ${className}`}
        role="dialog"
        aria-modal="true"
        aria-labelledby={title ? titleId : undefined}
        tabIndex={-1}
      >
        <header className="ui-modal__header">
          {Icon && (
            <span className="ui-modal__icon" aria-hidden="true">
              <Icon size={18} />
            </span>
          )}
          <div className="ui-modal__heading">
            {kicker && <span className="ui-modal__kicker">{kicker}</span>}
            {title && (
              <h2 id={titleId} className="ui-modal__title">
                {title}
              </h2>
            )}
            {description && <p className="ui-modal__desc">{description}</p>}
          </div>
          <button type="button" className="ui-icon-btn" onClick={onClose} aria-label="Fechar">
            <X size={18} />
          </button>
        </header>
        <div className="ui-modal__body">{children}</div>
        {footer && <footer className="ui-modal__footer">{footer}</footer>}
      </div>
    </div>,
    document.body,
  );
}

export default Modal;
