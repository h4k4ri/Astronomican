# syntax=docker/dockerfile:1.7

ARG GO_VERSION=1.26

# ---------- frontend ----------
FROM node:22-alpine AS frontend
WORKDIR /src/frontend
RUN corepack enable && apk add --no-cache openssl
COPY pnpm-workspace.yaml /src/pnpm-workspace.yaml
COPY frontend/package.json ./
RUN pnpm install --no-frozen-lockfile
COPY frontend/ .
EXPOSE 5173
ENTRYPOINT ["/bin/sh", "./scripts/dev-https.sh"]

# ---------- backend build ----------
FROM golang:${GO_VERSION}-alpine AS backend-build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/mcp ./cmd/mcp
# Node agent (static linux/amd64), served to nodes by the API at /api/v1/agent-dist/.
ARG AGENT_VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
    -ldflags="-s -w -X github.com/h4k4ri/astronomican/backend/internal/agent.Version=${AGENT_VERSION}" \
    -o /out/agent/astronomican-agent-linux-amd64 ./cmd/agent

# ---------- api runtime ----------
FROM alpine:3.21 AS api
RUN apk add --no-cache ca-certificates tzdata wget
COPY --from=backend-build /out/api /usr/local/bin/api
COPY backend/migrations /app/backend/migrations
COPY --from=backend-build /out/agent/astronomican-agent-linux-amd64 /app/agent/
COPY deploy/agent/install.sh deploy/agent/astronomican-agent.service /app/agent/
WORKDIR /app/backend
EXPOSE 8910 8911
HEALTHCHECK --interval=10s --timeout=3s --retries=10 \
  CMD wget -qO- --no-check-certificate https://127.0.0.1:8910/health >/dev/null 2>&1 || exit 1
ENTRYPOINT ["/usr/local/bin/api"]

# ---------- mcp runtime (read-only) ----------
FROM alpine:3.21 AS mcp
RUN apk add --no-cache ca-certificates tzdata wget
COPY --from=backend-build /out/mcp /usr/local/bin/mcp
EXPOSE 8920
HEALTHCHECK --interval=10s --timeout=3s --retries=10 \
  CMD wget -qO- --no-check-certificate https://127.0.0.1:8920/health >/dev/null 2>&1 || exit 1
ENTRYPOINT ["/usr/local/bin/mcp"]
