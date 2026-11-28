import React, { useState } from 'react';
import ActionDialog from './ActionDialog';

/**
 * Button bound to one backend action. Hidden when the user may not run it
 * (the catalog's `allowed` comes from the backend, the source of truth).
 *
 * props: catalog (from useActionCatalog), actionKey, target, path,
 * initialParams, confirmText, label, icon, className, quick (run without a
 * form when nothing must be asked), onDone, onAfterClose (called when the
 * dialog is closed after a successful run), title, description
 */
function ActionButton({
  catalog, actionKey, target, path, initialParams, confirmText, label, icon: Icon,
  className = 'btn btn-secondary btn-sm', quick = false, onDone, onAfterClose, title, description, stopPropagation = true,
}) {
  const [open, setOpen] = useState(false);
  const [succeeded, setSucceeded] = useState(false);
  const action = catalog?.get(actionKey);
  if (!action || !action.allowed) return null;

  return (
    <>
      <button
        type="button"
        className={`${className} ${action.destructive ? 'px-btn-danger-outline' : ''}`}
        title={title || action.label}
        onClick={(e) => {
          if (stopPropagation) e.stopPropagation();
          setOpen(true);
        }}
      >
        {Icon && <Icon size={14} />}
        {label !== null && <span>{label || action.label}</span>}
      </button>
      {open && (
        <ActionDialog
          action={action}
          target={target}
          path={path}
          initialParams={initialParams}
          confirmText={confirmText}
          title={title}
          description={description}
          autoRun={quick}
          onClose={() => {
            setOpen(false);
            if (succeeded) {
              setSucceeded(false);
              onAfterClose?.();
            }
          }}
          onDone={(res) => {
            setSucceeded(true);
            onDone?.(res);
          }}
        />
      )}
    </>
  );
}

export default ActionButton;
