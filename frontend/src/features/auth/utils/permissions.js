export function parsePermission(permission) {
  const parts = String(permission || '').split('.').filter(Boolean);

  if (parts.length < 2) {
    return [String(permission || ''), ''];
  }

  const action = parts.pop();
  return [parts.join('.'), action];
}
