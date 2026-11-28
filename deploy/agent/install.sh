#!/bin/sh
# Installs the Astronomican node agent on a Proxmox VE node.
#
#   sh install.sh --binary ./astronomican-agent-linux-amd64 \
#       --server astronomican.example.com:8911 --token pxa_... \
#       --ca-fingerprint sha256:...
#
# What it does:
#   1. installs the binary as /usr/local/bin/astronomican-agent
#   2. creates the PVE user astronomican-agent@pve (role PVEAdmin on /) and an
#      API token; the secret goes to /etc/astronomican-agent/pve-token.secret (0600)
#   3. enrolls with Astronomican (key generated here, CA pinned by fingerprint);
#      the agent's own token goes to /etc/astronomican-agent/agent-token.secret (0600)
#   4. installs and starts the systemd unit astronomican-agent.service
# Re-running it re-enrolls the node (the previous agent is revoked).
set -eu

BINARY=""
SERVER=""
TOKEN=""
FINGERPRINT=""
NODE_NAME=""
PVE_USER="astronomican-agent@pve"
PVE_TOKEN_NAME="agent"
CONF_DIR=/etc/astronomican-agent
STATE_DIR=/var/lib/astronomican-agent

die() { echo "install.sh: $*" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --binary) BINARY="$2"; shift 2 ;;
    --server) SERVER="$2"; shift 2 ;;
    --token) TOKEN="$2"; shift 2 ;;
    --ca-fingerprint) FINGERPRINT="$2"; shift 2 ;;
    --node-name) NODE_NAME="$2"; shift 2 ;;
    -h|--help) sed -n '2,16p' "$0"; exit 0 ;;
    *) die "unknown option: $1" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "run as root"
[ -n "$SERVER" ] && [ -n "$TOKEN" ] && [ -n "$FINGERPRINT" ] || die "--server, --token and --ca-fingerprint are required"
command -v pveum >/dev/null 2>&1 || die "pveum not found: is this a Proxmox VE node?"
command -v qm >/dev/null 2>&1 || die "qm not found: is this a Proxmox VE node?"
case "$FINGERPRINT" in sha256:*) ;; *) die "--ca-fingerprint must start with sha256:" ;; esac

if [ -z "$BINARY" ]; then
  for c in ./astronomican-agent-linux-amd64 ./astronomican-agent /tmp/astronomican-agent; do
    [ -f "$c" ] && BINARY="$c" && break
  done
fi
[ -n "$BINARY" ] && [ -f "$BINARY" ] || die "agent binary not found (use --binary)"

echo "==> installing binary"
install -m 0755 -o root -g root "$BINARY" /usr/local/bin/astronomican-agent
/usr/local/bin/astronomican-agent version

install -d -m 0700 -o root -g root "$CONF_DIR" "$STATE_DIR"

echo "==> creating PVE user $PVE_USER and API token"
if ! pveum user list --output-format json | grep -q "\"userid\":\"$PVE_USER\""; then
  pveum user add "$PVE_USER" --comment "Astronomican agent (managed by install.sh)"
fi
pveum acl modify / --users "$PVE_USER" --roles PVEAdmin
pveum user token remove "$PVE_USER" "$PVE_TOKEN_NAME" >/dev/null 2>&1 || true
TOKEN_JSON=$(pveum user token add "$PVE_USER" "$PVE_TOKEN_NAME" --privsep 0 --comment "astronomican-agent" --output-format json)
SECRET=$(printf '%s' "$TOKEN_JSON" | sed -n 's/.*"value"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
[ -n "$SECRET" ] || die "could not read the PVE token secret"
umask 077
printf '%s\n' "$SECRET" > "$CONF_DIR/pve-token.secret"
chmod 0600 "$CONF_DIR/pve-token.secret"

echo "==> enrolling with $SERVER"
set -- enroll --server "$SERVER" --token "$TOKEN" --ca-fingerprint "$FINGERPRINT" \
  --pve-token-id "$PVE_USER!$PVE_TOKEN_NAME" --config "$CONF_DIR/config.json"
[ -n "$NODE_NAME" ] && set -- "$@" --node-name "$NODE_NAME"
/usr/local/bin/astronomican-agent "$@"

echo "==> installing systemd unit"
cat > /etc/systemd/system/astronomican-agent.service <<'UNIT'
[Unit]
Description=Astronomican node agent
After=network-online.target pve-cluster.service pveproxy.service
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/astronomican-agent run --config /etc/astronomican-agent/config.json
Restart=on-failure
RestartSec=5s
RestartPreventExitStatus=3
User=root
UMask=0077
NoNewPrivileges=yes
ProtectHome=yes
StateDirectory=astronomican-agent
StateDirectoryMode=0700

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable astronomican-agent.service >/dev/null
systemctl restart astronomican-agent.service
echo "==> done: systemctl status astronomican-agent / journalctl -u astronomican-agent -f"
echo "    agent token: $CONF_DIR/agent-token.secret (0600; rotate it in Astronomican > Agents)"
