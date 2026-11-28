#!/bin/sh
set -eu

VERSION="${ASTRONOMICAN_VERSION:-v0.1.0-beta.1}"
INSTALL_DIR="${ASTRONOMICAN_HOME:-$PWD/astronomican-beta}"
DOMAIN_VALUE="${DOMAIN:-127.0.0.1}"
IMAGE_PREFIX_VALUE="${ASTRONOMICAN_IMAGE_PREFIX:-ghcr.io/h4k4ri}"
RELEASE_BASE="https://raw.githubusercontent.com/h4k4ri/Astronomican/${VERSION}"

command -v docker >/dev/null 2>&1 || { echo "Docker is required." >&2; exit 1; }
docker compose version >/dev/null 2>&1 || { echo "Docker Compose v2 is required." >&2; exit 1; }
command -v openssl >/dev/null 2>&1 || { echo "openssl is required." >&2; exit 1; }
command -v awk >/dev/null 2>&1 || { echo "awk is required." >&2; exit 1; }
command -v curl >/dev/null 2>&1 || { echo "curl is required when the release files are not local." >&2; exit 1; }

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)

mkdir -p "$INSTALL_DIR"
cd "$INSTALL_DIR"

if [ -s "$SCRIPT_DIR/docker-compose.beta.yml" ]; then
  cp "$SCRIPT_DIR/docker-compose.beta.yml" docker-compose.beta.yml
elif [ ! -s docker-compose.beta.yml ]; then
  curl -fsSL "$RELEASE_BASE/docker-compose.beta.yml" -o docker-compose.beta.yml
fi
if [ -s "$SCRIPT_DIR/.env.beta.example" ]; then
  cp "$SCRIPT_DIR/.env.beta.example" .env.beta.example
elif [ ! -s .env.beta.example ]; then
  curl -fsSL "$RELEASE_BASE/.env.beta.example" -o .env.beta.example
fi

if [ ! -s .env ]; then
  POSTGRES_PASSWORD_VALUE="${POSTGRES_PASSWORD:-$(openssl rand -hex 24)}"
  ENCRYPTION_KEY_VALUE="${ENCRYPTION_KEY:-$(openssl rand -hex 32)}"
  awk -v domain="$DOMAIN_VALUE" \
      -v db_password="$POSTGRES_PASSWORD_VALUE" \
      -v encryption_key="$ENCRYPTION_KEY_VALUE" \
      -v image_prefix="$IMAGE_PREFIX_VALUE" \
      'BEGIN { FS="="; OFS="=" }
       /^DOMAIN=/ { $2=domain }
       /^POSTGRES_PASSWORD=/ { $2=db_password }
       /^ENCRYPTION_KEY=/ { $2=encryption_key }
       /^ASTRONOMICAN_IMAGE_PREFIX=/ { $2=image_prefix }
       { print }' .env.beta.example > .env
  chmod 600 .env
fi

echo "Pulling Astronomican ${VERSION} images..."
docker compose --env-file .env -f docker-compose.beta.yml pull
docker compose --env-file .env -f docker-compose.beta.yml up -d

echo
echo "Astronomican beta is starting."
echo "Open: https://${DOMAIN_VALUE}:5173/login"
echo "Initial login: admin@astronomican.local / admin123"
echo "Change the password immediately after the first login."
echo
docker compose --env-file .env -f docker-compose.beta.yml ps
