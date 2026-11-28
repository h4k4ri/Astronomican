#!/bin/sh
set -eu

TLS_HOST="${DOMAIN:-127.0.0.1}"
TLS_PORT="${VITE_PORT:-5173}"
CERT_FILE="${VITE_HTTPS_CERT_FILE:-/data/tls/server.crt}"
KEY_FILE="${VITE_HTTPS_KEY_FILE:-/data/tls/server.key}"

mkdir -p "$(dirname "$CERT_FILE")"

if [ ! -s "$CERT_FILE" ] || [ ! -s "$KEY_FILE" ]; then
  umask 077

  case "$TLS_HOST" in
    *:*)
      SAN="IP:$TLS_HOST"
      ;;
    *[!0-9.]*)
      SAN="DNS:$TLS_HOST"
      ;;
    *)
      SAN="IP:$TLS_HOST"
      ;;
  esac

  openssl req -x509 -nodes -newkey rsa:2048 -sha256 -days 3650 \
    -keyout "$KEY_FILE" \
    -out "$CERT_FILE" \
    -subj "/CN=$TLS_HOST" \
    -addext "subjectAltName=$SAN"
fi

exec pnpm run dev -- --host 0.0.0.0 --port "$TLS_PORT" --strictPort
