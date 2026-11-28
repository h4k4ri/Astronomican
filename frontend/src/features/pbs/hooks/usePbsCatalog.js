import { useEffect, useState } from 'react';
import { pbsService } from '../services/pbsService';

// PBS action catalog. `can(key)` is the backend's verdict for the current
// user, so the UI never offers what the API would deny. Same shape as the
// PVE useActionCatalog, so the shared action components accept it.
export function usePbsCatalog() {
  const [state, setState] = useState({ actions: {}, list: [], loading: true, error: '' });

  useEffect(() => {
    let alive = true;
    pbsService
      .catalog()
      .then((list) => {
        if (!alive) return;
        const arr = Array.isArray(list) ? list : [];
        const actions = {};
        arr.forEach((a) => {
          actions[a.key] = a;
        });
        setState({ actions, list: arr, loading: false, error: '' });
      })
      .catch((err) => alive && setState({ actions: {}, list: [], loading: false, error: err.message }));
    return () => {
      alive = false;
    };
  }, []);

  const get = (key) => state.actions[key];
  const can = (key) => Boolean(state.actions[key]?.allowed);
  return { ...state, get, can };
}
