export function slugifyConnectionName(name) {
  if (!name) return '';

  return String(name)
    .trim()
    .toLowerCase()
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .replace(/-+/g, '-');
}

export function resolveConnectionByKey(connections, connectionKey) {
  if (!Array.isArray(connections) || !connectionKey) return null;

  const normalizedKey = String(connectionKey).trim();
  return connections.find((connection) => {
    if (!connection) return false;
    if (connection.id === normalizedKey) return true;
    return slugifyConnectionName(connection.name) === normalizedKey;
  }) || null;
}

export function getConnectionRouteKey(connection) {
  if (!connection) return '';
  return slugifyConnectionName(connection.name);
}

