# Astronomican

<p align="center">
  <img src="frontend/public/favicon.svg" width="96" alt="Astronomican icon" />
</p>

<p align="center"><strong>Operational control for Proxmox environments.</strong><br>
One calm surface for clusters, nodes, guests, actions, sessions and automation.</p>

<p align="center">
  <a href="https://github.com/h4k4ri/astronomican"><img src="https://img.shields.io/badge/repository-astronomican-151a21?style=flat-square&logo=github" alt="Repository" /></a>
  <img src="https://img.shields.io/badge/backend-Go-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/frontend-React%20%2B%20Vite-646CFF?style=flat-square&logo=vite&logoColor=white" alt="React and Vite" />
  <img src="https://img.shields.io/badge/deploy-Docker%20Compose-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker Compose" />
</p>

Astronomican is a self-hosted management plane for Proxmox. It brings inventory,
cluster health, VM and container operations, SSH and console access, cloud-init,
auditing, RBAC, MCP read-only access and node-agent workflows into one focused
interface.

> This repository is an active work in progress. Review the security and
> deployment configuration before using it in production.

## What is inside

- **Cluster operations** — inspect nodes, guests, storage, tasks and health.
- **Guarded actions** — execute Proxmox operations through permission-aware,
  auditable backend workflows.
- **Automation** — cloud-init, robots, node agents and image/deployment helpers.
- **Secure access** — HTTPS, RBAC, CSRF protection, rate limiting, SSH host-key
  pinning and authenticated Proxmox TLS.
- **Read-only MCP** — optional assistant access with a deliberately read-only
  surface.
- **Operator-friendly UI** — React/Vite dashboards, terminal, sessions and audit
  views.

## Architecture

```mermaid
flowchart LR
    Browser[Browser] -->|HTTPS :5173| Frontend[React + Vite]
    Frontend -->|/api/v1| API[Go API :8910]
    API --> DB[(PostgreSQL :55432)]
    API --> PVE[Proxmox clusters]
    Agent[Node agent] -->|gRPC over mTLS| API
    MCP[Optional read-only MCP :8920] --> API
```

The stack is composed with Docker Compose. The frontend and API use HTTPS, the
database is bound to loopback, and MCP is opt-in through its Compose profile.

## Beta release — Docker quickstart

The beta release publishes versioned API, frontend and optional MCP images to
GHCR. The repository is private, so the host must be authenticated before
pulling the images:

```bash
echo "$GHCR_READ_PACKAGES_TOKEN" | docker login ghcr.io -u h4k4ri --password-stdin
```

The token needs `read:packages`. From a checkout of the beta tag:

```bash
export DOMAIN=astronomican.example.com   # or 127.0.0.1 for local use
./install-beta.sh
```

The installer generates a random database password and encryption key in a
mode-600 `.env`, pulls the immutable beta images, and starts the stack. Open
`https://$DOMAIN:5173/login` and change the bootstrap password immediately:

```text
admin@astronomican.local / admin123
```

The beta uses self-signed HTTPS certificates and Linux host networking. For a
different beta version or install location:

```bash
ASTRONOMICAN_VERSION=v0.1.0-beta.1 \
ASTRONOMICAN_HOME=/opt/astronomican \
./install-beta.sh
```

Upgrade and rollback are image-only operations:

```bash
sed -i 's/^IMAGE_TAG=.*/IMAGE_TAG=v0.1.0-beta.2/' .env
docker compose --env-file .env -f docker-compose.beta.yml pull
docker compose --env-file .env -f docker-compose.beta.yml up -d
```

To stop the beta while retaining data, run `docker compose ... down`. Do not
use `down -v` unless deleting the database and TLS volumes is intentional.

### Prerequisites

- Docker 24+ with Docker Compose v2
- A hostname or IP reachable by the browser
- Ports `5173` and `8910` available; `8920` only when enabling MCP

### Configure and run

```bash
cp .env.example .env
openssl rand -hex 32   # use the output as ENCRYPTION_KEY

make build
make up
make ps
```

Edit `.env` with the database credentials, `DOMAIN`, allowed origins and other
deployment values. Never commit `.env`, certificates or private keys.

Open `https://$DOMAIN:5173/login` after the health checks pass. Replace any
bootstrap credentials immediately in a real environment.

## Operations

| Command | Purpose |
| --- | --- |
| `make up` | Start the stack in the background |
| `make down` | Stop the stack |
| `make rebuild` | Rebuild from scratch and start |
| `make logs` | Follow service logs |
| `make ps` | Show service status |
| `make backup-db` | Write a timestamped database backup |
| `make restore-db` | Restore a selected database backup |
| `make proto` | Regenerate node-agent protobuf code |
| `make agent` | Build the Linux amd64 node-agent bundle |

Enable the optional read-only MCP service with:

```bash
docker compose --profile mcp up -d
```

## Project layout

```text
backend/       Go API, modules, migrations, MCP and node agent
frontend/      React/Vite application and static assets
deploy/        Agent installation and service manifests
docker/        Runtime certificates and container helpers
docker-compose.yml
Dockerfile
Makefile
```

## Security notes

- Keep `.env`, TLS material, database backups and generated bundles out of Git.
- Use authenticated Proxmox certificates or pin the expected SHA-256 fingerprint.
- Treat SSH host keys and agent credentials as deployment secrets.
- Keep MCP disabled unless it is explicitly needed; its interface is read-only.
- Review RBAC and audit settings before exposing the service beyond a trusted
  network.

## Development

```bash
cd backend && go test ./...
cd ../frontend && pnpm build
```

Generated directories such as `node_modules/`, `dist/`, `frontend/dist/` and
`coverage/` are intentionally ignored.

## License

See [LICENSE](LICENSE).
