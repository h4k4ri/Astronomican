// Helpers for reads that fail: a screen must say so instead of showing an
// empty list, which reads as "there is nothing".

/** True when the API refused the read for lack of permission (HTTP 403). */
export function isDenied(err) {
  return err?.status === 403;
}

/** Message for a read that failed; a permission denial is worded as such. */
export function loadErrorMessage(what, err) {
  if (isDenied(err)) {
    return `Você não tem permissão para ver ${what}`;
  }
  return `Não foi possível carregar ${what}: ${err?.message || 'erro desconhecido'}`;
}

/**
 * Warn about a secondary read that failed (the page still works, a part of
 * it is missing). Every failure is announced, permission denials included:
 * an empty list with no explanation looks like there is nothing to show.
 */
export function notifyLoadError(toast, what, err) {
  if (!toast) return;
  toast.warning(loadErrorMessage(what, err));
}
