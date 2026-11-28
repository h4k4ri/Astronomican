import { useEffect, useState } from 'react';
import { pveService } from '../services/pveService';
import { useToast } from '../components/ui';
import { notifyLoadError } from '../utils/loadError';

// One catalog request is shared by every component on screen (each action
// bar and table uses this hook). The answer is reused briefly, then fetched
// again so permission changes show up without a page reload.
const CATALOG_TTL_MS = 30000;
let shared = null; // { promise, at }
let announcedFailure = null; // the failed request already reported to the user

function loadCatalog() {
  if (shared && Date.now() - shared.at < CATALOG_TTL_MS) return shared.promise;
  const promise = pveService.catalog();
  const entry = { promise, at: Date.now() };
  shared = entry;
  promise.catch(() => {
    // Do not keep a failure: the next mount tries again.
    if (shared === entry) shared = null;
  });
  return promise;
}

// Loads the action catalog. `can(key)` is the backend's own verdict for the
// current user, so the UI never offers what the API would deny.
export function useActionCatalog() {
  const [state, setState] = useState({ actions: {}, loading: true, error: '' });
  const toast = useToast();

  useEffect(() => {
    let alive = true;
    const request = loadCatalog();
    request
      .then((list) => {
        if (!alive) return;
        const actions = {};
        (Array.isArray(list) ? list : []).forEach((a) => {
          actions[a.key] = a;
        });
        setState({ actions, loading: false, error: '' });
      })
      .catch((err) => {
        // Without the catalog every action button is hidden: say why, once
        // per failed request no matter how many components were waiting on it.
        if (announcedFailure !== request) {
          announcedFailure = request;
          notifyLoadError(toast, 'as ações disponíveis (os botões de operação ficam ocultos)', err);
        }
        if (alive) setState({ actions: {}, loading: false, error: err.message });
      });
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const get = (key) => state.actions[key];
  const can = (key) => Boolean(state.actions[key]?.allowed);
  return { ...state, get, can };
}
