#!/usr/bin/env bash
set -Eeuo pipefail

REPO="JavadWolf-af/Wolf_Security"
INSTALL_DIR="/opt/wolf_security"
BIN_PATH="/usr/local/bin/wolf_security"
SERVICE="wolf_security.service"
API="https://api.github.com/repos/${REPO}/releases/latest"

if [[ "${EUID}" -ne 0 ]]; then echo "Run as root: sudo bash install.sh" >&2; exit 1; fi
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
command -v python3 >/dev/null || { echo "python3 is required" >&2; exit 1; }
command -v tar >/dev/null || { echo "tar is required" >&2; exit 1; }

TOKEN="${GITHUB_TOKEN:-}"
AUTH=()
if [[ -n "$TOKEN" ]]; then AUTH=(-H "Authorization: Bearer ${TOKEN}"); fi
JSON="$(curl -fsSL -H 'Accept: application/vnd.github+json' "${AUTH[@]}" "$API")"
ASSET_URL="$(python3 -c 'import json,sys; d=json.load(sys.stdin); print(next((a["browser_download_url"] for a in d.get("assets",[]) if a["name"]=="wolf_security_linux_amd64.tar.gz"), ""))' <<<"$JSON")"
if [[ -z "$ASSET_URL" ]]; then echo "No Linux AMD64 release asset found. Publish a v* tag first." >&2; exit 1; fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
curl -fsSL "${AUTH[@]}" "$ASSET_URL" -o "$TMP/release.tar.gz"
mkdir -p "$INSTALL_DIR"
tar -xzf "$TMP/release.tar.gz" -C "$TMP"
install -m 0755 "$TMP/wolf_security" "$BIN_PATH"
if [[ -f "$TMP/update" ]]; then install -m 0755 "$TMP/update" /usr/local/bin/update; fi
install -d -m 0750 "$INSTALL_DIR/storage/groups"
if ! id wolfsecurity >/dev/null 2>&1; then useradd --system --home "$INSTALL_DIR" --shell /usr/sbin/nologin wolfsecurity; fi
chown -R wolfsecurity:wolfsecurity "$INSTALL_DIR"

if [[ ! -f "$INSTALL_DIR/.env" ]]; then
  if [[ -f "$TMP/.env.example" ]]; then install -m 0600 "$TMP/.env.example" "$INSTALL_DIR/.env"; fi
  echo "Created $INSTALL_DIR/.env. Set BOT_TOKEN, SUPER_OWNER_ID and MYSQL_DSN before starting the service."
fi

cat > "/etc/systemd/system/${SERVICE}" <<UNIT
[Unit]
Description=Wolf Security Telegram Group Management Bot
After=network-online.target mysql.service mariadb.service
Wants=network-online.target

[Service]
Type=simple
User=wolfsecurity
Group=wolfsecurity
WorkingDirectory=${INSTALL_DIR}
EnvironmentFile=${INSTALL_DIR}/.env
ExecStart=${BIN_PATH}
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=full
ReadWritePaths=${INSTALL_DIR}

[Install]
WantedBy=multi-user.target
UNIT

chown -R wolfsecurity:wolfsecurity "$INSTALL_DIR"
chmod 0600 "$INSTALL_DIR/.env"
systemctl daemon-reload
systemctl enable "$SERVICE"
if grep -q '^BOT_TOKEN=123456:' "$INSTALL_DIR/.env" || grep -q '^SUPER_OWNER_ID=123456789$' "$INSTALL_DIR/.env"; then
  echo "Installation complete, but .env still contains placeholders. Configure it, then run: systemctl start ${SERVICE}"
else
  systemctl restart "$SERVICE"
  echo "Wolf Security installed and started."
fi
