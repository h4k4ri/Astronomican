import React, { createContext, useCallback, useContext, useMemo, useRef, useState } from 'react';
import { AlertTriangle, CheckCircle2, Info, XCircle } from 'lucide-react';
import Modal from './Modal';
import './ui.css';

/*
 * Themed replacements for window.confirm / window.alert.
 *
 *   const confirm = useConfirm();
 *   if (await confirm({ title, message, confirmLabel, danger, typeToConfirm })) …
 *
 *   const toast = useToast();
 *   toast.success('Salvo'); toast.error(err.message);
 */

// Kept on globalThis so a hot reload of this module during development does
// not create new contexts that the already-mounted provider does not serve.
const contexts = (globalThis.__astronomicanFeedback ||= {
  confirm: createContext(null),
  toast: createContext(null),
});
const ConfirmContext = contexts.confirm;
const ToastContext = contexts.toast;

// Without a provider (should not happen) degrade to native dialogs instead of
// crashing the page.
const fallbackConfirm = async (opts) => window.confirm(typeof opts === 'string' ? opts : opts?.message || opts?.title || 'Confirmar?');
const fallbackToast = {
  success: () => {},
  info: () => {},
  warning: (m) => console.warn(m),
  error: (m) => console.error(m),
};

function ConfirmDialog({ request, onAnswer }) {
  const [typed, setTyped] = useState('');
  const { title = 'Confirmar', message, confirmLabel = 'Confirmar', cancelLabel = 'Cancelar', danger = false, typeToConfirm } = request;
  const ok = !typeToConfirm || typed === String(typeToConfirm);
  return (
    <Modal
      size="sm"
      title={title}
      icon={danger ? AlertTriangle : Info}
      onClose={() => onAnswer(false)}
      className={danger ? 'ui-modal--danger' : ''}
      footer={
        <>
          <button type="button" className="btn btn-secondary" onClick={() => onAnswer(false)}>
            {cancelLabel}
          </button>
          <button
            type="button"
            className={`btn ${danger ? 'btn-danger' : 'btn-primary ui-btn-inline'}`}
            disabled={!ok}
            onClick={() => onAnswer(true)}
            data-autofocus={typeToConfirm ? undefined : true}
          >
            {confirmLabel}
          </button>
        </>
      }
    >
      {message && <p className="ui-confirm__message">{message}</p>}
      {typeToConfirm && (
        <label className="ui-confirm__type">
          Digite <code>{typeToConfirm}</code> para confirmar
          <input className="form-input" value={typed} onChange={(e) => setTyped(e.target.value)} data-autofocus />
        </label>
      )}
    </Modal>
  );
}

const TOAST_ICONS = { success: CheckCircle2, error: XCircle, info: Info, warning: AlertTriangle };

export function FeedbackProvider({ children }) {
  const [request, setRequest] = useState(null);
  const resolverRef = useRef(null);
  const [toasts, setToasts] = useState([]);
  const nextId = useRef(1);

  const confirm = useCallback(
    (opts) =>
      new Promise((resolve) => {
        resolverRef.current = resolve;
        setRequest(typeof opts === 'string' ? { message: opts } : opts || {});
      }),
    [],
  );

  const answer = (value) => {
    resolverRef.current?.(value);
    resolverRef.current = null;
    setRequest(null);
  };

  const dismiss = useCallback((id) => setToasts((list) => list.filter((t) => t.id !== id)), []);
  const push = useCallback(
    (kind, message, timeout = kind === 'error' ? 7000 : 4000) => {
      const id = nextId.current++;
      setToasts((list) => [...list.slice(-4), { id, kind, message }]);
      setTimeout(() => dismiss(id), timeout);
    },
    [dismiss],
  );
  const toast = useMemo(
    () => ({
      success: (m) => push('success', m),
      error: (m) => push('error', m),
      info: (m) => push('info', m),
      warning: (m) => push('warning', m),
    }),
    [push],
  );

  return (
    <ConfirmContext.Provider value={confirm}>
      <ToastContext.Provider value={toast}>
        {children}
        {request && <ConfirmDialog request={request} onAnswer={answer} />}
        <div className="ui-toasts" role="status" aria-live="polite">
          {toasts.map((t) => {
            const Icon = TOAST_ICONS[t.kind];
            return (
              <div key={t.id} className={`ui-toast ui-toast--${t.kind}`}>
                <Icon size={16} />
                <span>{t.message}</span>
                <button type="button" className="ui-icon-btn" aria-label="Dispensar" onClick={() => dismiss(t.id)}>
                  ×
                </button>
              </div>
            );
          })}
        </div>
      </ToastContext.Provider>
    </ConfirmContext.Provider>
  );
}

export function useConfirm() {
  return useContext(ConfirmContext) || fallbackConfirm;
}

export function useToast() {
  return useContext(ToastContext) || fallbackToast;
}
