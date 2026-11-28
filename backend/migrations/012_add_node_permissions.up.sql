-- Migration: Add granular node permissions for direct operations
-- These permissions allow fine-grained access control for node direct operations
-- NOTE: Requires migration 013 to fix the permission action constraint first

-- nodes.execute - executar comandos shell via vncshell
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000004', 'nodes.execute', 'nodes', 'execute', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.services.read - listar serviços
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000005', 'nodes.services.read', 'nodes', 'services.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.services.write - start/stop/restart serviços
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000006', 'nodes.services.write', 'nodes', 'services.write', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.tasks.read - listar tarefas e ver status
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000007', 'nodes.tasks.read', 'nodes', 'tasks.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.dns.read - ver configuração DNS
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000008', 'nodes.dns.read', 'nodes', 'dns.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.dns.write - alterar configuração DNS
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000009', 'nodes.dns.write', 'nodes', 'dns.write', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.time.read - ver timezone
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000010', 'nodes.time.read', 'nodes', 'time.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.time.write - alterar timezone
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000011', 'nodes.time.write', 'nodes', 'time.write', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.storage.read - listar storages e conteúdo
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000012', 'nodes.storage.read', 'nodes', 'storage.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.disks.read - info discos
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000013', 'nodes.disks.read', 'nodes', 'disks.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.rrddata.read - métricas RRD
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000014', 'nodes.rrddata.read', 'nodes', 'rrddata.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.network.read - ver interfaces de rede
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000015', 'nodes.network.read', 'nodes', 'network.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.network.write - alterar interfaces de rede
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000016', 'nodes.network.write', 'nodes', 'network.write', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.firewall.read - ver regras firewall
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000017', 'nodes.firewall.read', 'nodes', 'firewall.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- nodes.apt.read - ver atualizações e repositórios
INSERT INTO permissions (id, name, resource, action, created_at) VALUES
    ('20000000-0000-0000-0000-000000000018', 'nodes.apt.read', 'nodes', 'apt.read', NOW())
ON CONFLICT (id) DO NOTHING;

-- Assign new permissions to admin role
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000001', id FROM permissions
WHERE name LIKE 'nodes.%'
ON CONFLICT DO NOTHING;

-- Assign read-only node permissions to operator role (except execute, network.write, dns.write, time.write)
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id FROM permissions
WHERE name LIKE 'nodes.%'
AND name NOT IN ('nodes.execute', 'nodes.services.write', 'nodes.dns.write', 'nodes.time.write', 'nodes.network.write')
ON CONFLICT DO NOTHING;

-- Assign read-only node permissions to viewer role
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000003', id FROM permissions
WHERE name LIKE 'nodes.%'
AND name NOT LIKE '%.write'
ON CONFLICT DO NOTHING;

-- Assign read-only node permissions to operator role (except execute, network.write, dns.write, time.write)
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000002', id FROM permissions
WHERE name LIKE 'nodes.%'
AND name NOT IN ('nodes.execute', 'nodes.services.write', 'nodes.dns.write', 'nodes.time.write', 'nodes.network.write')
ON CONFLICT DO NOTHING;

-- Assign read-only node permissions to viewer role
INSERT INTO role_permissions (role_id, permission_id)
SELECT '00000000-0000-0000-0000-000000000003', id FROM permissions
WHERE name LIKE 'nodes.%'
AND name NOT LIKE '%\.write'
ON CONFLICT DO NOTHING;
