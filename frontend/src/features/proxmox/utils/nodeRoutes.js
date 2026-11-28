export function slugifyNodeName(name) {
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

export function resolveNodeByKey(nodes, nodeKey) {
  if (!Array.isArray(nodes) || !nodeKey) return null;

  const normalizedKey = String(nodeKey).trim();
  return nodes.find((node) => {
    if (!node) return false;
    if (node.id === normalizedKey) return true;
    return slugifyNodeName(node.node_name) === normalizedKey;
  }) || null;
}

export function getNodeRouteKey(node) {
  if (!node) return '';
  return slugifyNodeName(node.node_name);
}
