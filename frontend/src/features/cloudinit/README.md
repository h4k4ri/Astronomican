# Cloud Init - Provisionamento API-Only de VMs a partir de QCOW2

## Visão Geral

Este módulo documenta a interface de frontend para provisionar VMs no Proxmox VE a partir de imagens `QCOW2` já disponíveis em storage acessível pelo Proxmox e também criar templates via SSH no node.

O fluxo da V1 é:

```txt
QCOW2 existente no storage Proxmox
→ criar VM vazia
→ importar/anexar disco
→ adicionar Cloud-Init Drive
→ configurar CPU, RAM, rede e boot
→ resize opcional
→ iniciar VM
```

No fluxo de templates, o backend usa o SSH do node para:

```txt
baixar a imagem por URL
→ criar a VM temporária
→ importar o disco
→ converter a VM em template
```

O frontend deve operar sobre esses fluxos, exibindo imagens cadastradas, templates criados, deployments e ações de lifecycle.

---

## Objetivo da Tela

A tela de `CloudInit` serve como ponto de entrada para:

- listar imagens QCOW2 cadastradas;
- cadastrar referências para imagens já existentes no storage;
- abrir o formulário de deploy;
- abrir o formulário de template;
- acompanhar deployments e seus estados;
- disparar start, stop e delete quando permitido.

---

## Escopo da V1

### Suportado

- listagem de imagens QCOW2;
- cadastro de referência para imagem existente;
- listagem de deployments;
- listagem de templates;
- criação de deployment assíncrono;
- criação de template assíncrono;
- exibição de status de job;
- start, stop e delete de VM;
- validações básicas de formulário;
- integração com permissões.

### Fora do escopo da V1

- download automático de imagens;
- criação de templates Proxmox;
- clone de templates;
- múltiplos usuários cloud-init customizados;
- `packages`, `runcmd`, `write_files`;
- snippets cloud-init;
- geração de ISO NoCloud;
- execução manual de `qm` pelo usuário;

---

## Estrutura Esperada

Diretório sugerido:

```txt
frontend/src/features/cloudinit/
├── README.md
├── pages/CloudInitPage.jsx
├── components/ImageFormModal.jsx
├── components/DeployFormModal.jsx
├── components/ImageList.jsx
├── components/DeploymentList.jsx
├── services/cloudinitService.js
└── utils/cloudInitUtils.js
```

### Responsabilidade dos arquivos

| Arquivo | Responsabilidade |
| --- | --- |
| `pages/CloudInitPage.jsx` | Página principal com navegação entre imagens e deployments |
| `components/ImageFormModal.jsx` | Cadastro de referência para imagem QCOW2 |
| `components/DeployFormModal.jsx` | Formulário de criação da VM |
| `components/TemplateFormModal.jsx` | Formulário para criar template via SSH |
| `components/ImageList.jsx` | Lista imagens cadastradas |
| `components/DeploymentList.jsx` | Lista deployments e ações |
| `services/cloudinitService.js` | Chamadas HTTP ao backend |
| `utils/cloudInitUtils.js` | Helpers de validação e formatação |

---

## Dados de Domínio

### Imagem

Representa uma referência para uma imagem `QCOW2` já disponível em storage visível pelo Proxmox.

Campos principais:

- `name`
- `os_type`
- `os_version`
- `connection_id`
- `node_name`
- `source_storage_id`
- `source_volume_id`
- `default_username`
- `checksum_sha256`

### Deployment

Representa a VM criada a partir da imagem.

Campos principais:

- `image_id`
- `name`
- `vmid`
- `connection_id`
- `node_name`
- `target_storage_id`
- `cpu_cores`
- `memory_mb`
- `disk_gb`
- `username`
- `ssh_keys`
- `password_secret_id`
- `ip_config`
- `status`
- `proxmox_task_upid`

### Template

Representa o template Proxmox criado no node via SSH.

Campos principais:

- `name`
- `connection_id`
- `node_id`
- `node_name`
- `source_url`
- `download_path`
- `target_storage_id`
- `bridge`
- `vmid`
- `cpu_cores`
- `memory_mb`
- `status`
- `proxmox_task_upid`

---

## Fluxo de UX

1. O usuário abre a página `CloudInit`.
2. A tela carrega a lista de imagens e deployments.
3. O usuário cadastra uma imagem QCOW2 existente, informando `volid` e contexto do node.
4. O usuário abre o modal de deploy.
5. O formulário coleta imagem, conexão, node, storage, CPU, RAM, disco e dados de cloud-init.
6. O frontend envia o request de criação e recebe `202 Accepted` com `job_id`.
7. A lista acompanha o job e atualiza o status do deployment.
8. Quando o deployment estiver pronto, o usuário pode iniciar, parar ou remover a VM.
9. O usuário pode criar um template informando URL, caminho local, storage e node.
10. A lista acompanha o job até o template ficar ativo.

---

## Endpoints Consumidos

### Imagens

| Método | Endpoint |
| --- | --- |
| GET | `/api/v1/cloudinit/images` |
| POST | `/api/v1/cloudinit/images` |
| GET | `/api/v1/cloudinit/images/{id}` |
| DELETE | `/api/v1/cloudinit/images/{id}` |

### Deployments

| Método | Endpoint |
| --- | --- |
| GET | `/api/v1/cloudinit/deployments` |
| POST | `/api/v1/cloudinit/deployments` |
| GET | `/api/v1/cloudinit/deployments/{id}` |
| DELETE | `/api/v1/cloudinit/deployments/{id}` |
| POST | `/api/v1/cloudinit/deployments/{id}/start` |
| POST | `/api/v1/cloudinit/deployments/{id}/stop` |

### Templates

| Método | Endpoint |
| --- | --- |
| GET | `/api/v1/cloudinit/templates` |
| POST | `/api/v1/cloudinit/templates` |
| GET | `/api/v1/cloudinit/templates/{id}` |
| DELETE | `/api/v1/cloudinit/templates/{id}` |

### Jobs

| Método | Endpoint |
| --- | --- |
| GET | `/api/v1/jobs/{id}` |
| GET | `/api/v1/jobs/{id}/events` |

---

## Formulário de Deploy

### Campos principais

| Campo | Tipo | Obrigatório | Observação |
| --- | --- | ---: | --- |
| VM Name | text | Sim | Nome e hostname da VM |
| Image | select | Sim | Imagem QCOW2 cadastrada |
| Connection | select | Sim | Conexão Proxmox |
| Node | select | Sim | Node destino |
| Target Storage | select | Sim | Storage de destino para o disco |
| VMID | number | Sim | Identificador da VM no Proxmox |
| CPU Cores | number | Sim | Mínimo 1 |
| Memory MB | number | Sim | Mínimo 512 |
| Disk GB | number | Sim | Tamanho final do disco |
| Username | text | Sim | Usuário principal do cloud-init |
| SSH Key | textarea | Não | Chave pública SSH |
| Password | password | Não | Senha opcional |
| Network | select | Sim | Na V1, DHCP |

### Regras mínimas de UI

- `vmid` deve ser validado como inteiro positivo.
- `cpu_cores` deve ser maior ou igual a 1.
- `memory_mb` deve ser maior ou igual a 512.
- `disk_gb` deve respeitar o mínimo definido pela imagem/base.
- `ssh_keys` devem aceitar múltiplas chaves, se o backend suportar.
- `ip_config` na V1 deve ser tratado como `ip=dhcp`.

---

## Estados de Deployment

| Status | Uso |
| --- | --- |
| `pending` | Deployment criado, aguardando job |
| `creating` | VM vazia sendo criada |
| `importing_disk` | Disco QCOW2 sendo importado/anexado |
| `configuring` | VM sendo configurada |
| `resizing` | Disco sendo redimensionado |
| `starting` | VM sendo iniciada |
| `running` | VM em execução |
| `stopped` | VM parada |
| `error` | Falha no provisionamento |
| `deleting` | VM sendo removida |
| `deleted` | VM removida |

---

## Permissões

| Permissão | Descrição |
| --- | --- |
| `cloudinit.read` | Visualizar imagens e deployments |
| `cloudinit.write` | Cadastrar imagens e criar deployments |
| `cloudinit.delete` | Remover imagens, deployments e templates |
| `cloudinit.execute` | Iniciar e parar VMs |

---

## Integração com Jobs

Operações longas devem ser refletidas na UI como jobs assíncronos.

Comportamento esperado:

1. mostrar estado inicial `pending`;
2. acompanhar progresso quando disponível;
3. atualizar o deployment quando o job finalizar;
4. exibir mensagem de erro quando a operação falhar;
5. evitar bloqueio da interface durante chamadas longas.

---

## Limitações Conhecidas

A V1 do frontend acompanha apenas o cloud-init nativo do Proxmox exposto pela API.

Não há suporte, nesta fase, para:

- `packages`;
- `runcmd`;
- `write_files`;
- `users` múltiplos com modelo customizado;
- snippets gerados dinamicamente;
- ISO NoCloud customizada.

---

## Status Atual da Implementação

### Frontend

- [x] Página `CloudInitPage`
- [x] Aba de imagens
- [x] Aba de deployments
- [x] Aba de templates
- [x] Aba de logs
- [x] Modal de cadastro de imagem
- [x] Modal de deploy
- [x] Modal de template
- [x] Validações de formulário
- [x] Ações de start/stop/delete
- [x] Exibição de status de job
- [x] Integração com permissões
