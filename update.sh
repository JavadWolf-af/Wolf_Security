#!/usr/bin/env bash
set -Eeuo pipefail

# Installed as /usr/local/bin/update; invoke exactly: update wolf_security
if [[ "${1:-}" != "wolf_security" || $# -ne 1 ]]; then
  echo "Usage: update wolf_security" >&2
  exit 2
fi
if [[ "${EUID}" -ne 0 ]]; then echo "Run as root: sudo update wolf_security" >&2; exit 1; fi

REPO="JavadWolf-af/Wolf_Security"
INSTALL_DIR="/opt/wolf_security"
BIN_PATH="/usr/local/bin/wolf_security"
SERVICE="wolf_security.service"
API="https://api.github.com/repos/${REPO}/releases/latest"

for cmd in curl python3 tar install systemctl sha256sum; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "Required command not found: $cmd" >&2; exit 1; }
done
[[ -f "$INSTALL_DIR/.env" ]] || { echo "Missing configuration: $INSTALL_DIR/.env" >&2; exit 1; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
JSON_FILE="$TMP/release.json"
curl -fsSL --retry 2 -H 'Accept: application/vnd.github+json' -H 'User-Agent: Wolf-Security-Updater' "$API" -o "$JSON_FILE"
ASSET_URL="$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1], encoding="utf-8")); print(next((a.get("browser_download_url", "") for a in d.get("assets", []) if a.get("name")=="wolf_security_linux_amd64.tar.gz"), ""))' "$JSON_FILE")"
CHECKSUM_URL="$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1], encoding="utf-8")); print(next((a.get("browser_download_url", "") for a in d.get("assets", []) if a.get("name")=="checksums.txt"), ""))' "$JSON_FILE")"
if [[ -z "$ASSET_URL" || -z "$CHECKSUM_URL" ]]; then echo "Latest public Release is missing required assets." >&2; exit 1; fi

curl -fsSL --retry 2 -H 'User-Agent: Wolf-Security-Updater' "$ASSET_URL" -o "$TMP/release.tar.gz"
curl -fsSL --retry 2 -H 'User-Agent: Wolf-Security-Updater' "$CHECKSUM_URL" -o "$TMP/checksums.txt"
(cd "$TMP" && grep 'wolf_security_linux_amd64.tar.gz$' checksums.txt | sha256sum -c -)
tar -xzf "$TMP/release.tar.gz" -C "$TMP"
test -s "$TMP/wolf_security"

# Requested deployment policy: stop the service, delete the previous binary,
# install the new one, then restart. .env and group databases are not touched.
systemctl stop "$SERVICE"
rm -f "$BIN_PATH"
install -m 0755 "$TMP/wolf_security" "$BIN_PATH"
systemctl start "$SERVICE"
systemctl --no-pager --full status "$SERVICE"
echo "Wolf Security updated from the latest public GitHub Release."
