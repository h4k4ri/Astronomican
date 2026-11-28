SHELL := /bin/bash
COMPOSE := docker compose

.PHONY: up down build rebuild logs ps backup-db restore-db help proto agent

help:
	@echo "Targets:"
	@echo "  up          Start all services in background"
	@echo "  down        Stop all services"
	@echo "  build       Build all images"
	@echo "  rebuild     Build all images from scratch and start"
	@echo "  logs        Follow logs of all services"
	@echo "  ps          List running services"
	@echo "  backup-db   Dump postgres to backups/<timestamp>.sql"
	@echo "  restore-db  Restore a backup file (prompts for path)"
	@echo "  proto       Regenerate the agent gRPC code (buf, pinned plugins)"
	@echo "  agent       Build the node agent (static, linux/amd64) into dist/agent/"

up:
	$(COMPOSE) up -d

down:
	$(COMPOSE) down

build:
	$(COMPOSE) build

rebuild:
	$(COMPOSE) build --no-cache
	$(COMPOSE) up -d

logs:
	$(COMPOSE) logs -f

ps:
	$(COMPOSE) ps

backup-db:
	@mkdir -p backups
	@FILE=backups/$$(date +%Y%m%d-%H%M%S).sql; \
	$(COMPOSE) exec -T postgres pg_dump -U $${POSTGRES_USER} $${POSTGRES_DB} > $$FILE; \
	echo "Backup written to $$FILE"

restore-db:
	@read -p "Backup file path: " f; \
	if [ ! -f "$$f" ]; then echo "File not found: $$f"; exit 1; fi; \
	cat $$f | $(COMPOSE) exec -T postgres psql -U $${POSTGRES_USER} $${POSTGRES_DB}

# ---------- node agent ----------
BUF_VERSION   := v1.47.2
AGENT_VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

proto:
	cd backend && go run github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION) generate

agent:
	@mkdir -p dist/agent
	cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
		-ldflags="-s -w -X github.com/h4k4ri/astronomican/backend/internal/agent.Version=$(AGENT_VERSION)" \
		-o ../dist/agent/astronomican-agent-linux-amd64 ./cmd/agent
	cp deploy/agent/install.sh deploy/agent/astronomican-agent.service dist/agent/
	cd dist/agent && sha256sum astronomican-agent-linux-amd64 install.sh astronomican-agent.service > SHA256SUMS
	@cat dist/agent/SHA256SUMS
