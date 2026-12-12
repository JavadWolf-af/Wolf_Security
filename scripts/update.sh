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

read_env_value() {
  local key="$1"
  python3 - "$INSTALL_DIR/.env" "$key" <<'PY'
import sys
path, wanted = sys.argv[1:]
try:
    lines = open(path, encoding='utf-8').read().splitlines()
except FileNotFoundError:
    raise SystemExit(0)
for line in lines:
    s = line.strip()
    if not s or s.startswith('#') or '=' not in s:
        continue
    k, v = s.split('=', 1)
    if k.strip() == wanted:
        v = v.strip()
        if len(v) >= 2 and v[0] == v[-1] and v[0] in "'\"": v = v[1:-1]
        print(v)
        break
PY
}

TOKEN="${GITHUB_TOKEN:-$(read_env_value GITHUB_TOKEN)}"
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
command -v python3 >/dev/null || { echo "python3 is required" >&2; exit 1; }
if [[ -z "$TOKEN" ]]; then echo "GITHUB_TOKEN is required for this private repository." >&2; exit 1; fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
AUTH_CONFIG="$TMP/github-auth.conf"
printf 'header = "Authorization: Bearer %s"\n' "$TOKEN" > "$AUTH_CONFIG"
chmod 0600 "$AUTH_CONFIG"
unset TOKEN

JSON_FILE="$TMP/release.json"
curl --config "$AUTH_CONFIG" -fsSL -H 'Accept: application/vnd.github+json' "$API" -o "$JSON_FILE"
ASSET_URL="$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(next((a["browser_download_url"] for a in d.get("assets",[]) if a["name"]=="wolf_security_linux_amd64.tar.gz"), ""))' "$JSON_FILE")"
CHECKSUM_URL="$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(next((a["browser_download_url"] for a in d.get("assets",[]) if a["name"]=="checksums.txt"), ""))' "$JSON_FILE")"
if [[ -z "$ASSET_URL" || -z "$CHECKSUM_URL" ]]; then echo "Latest release is missing required assets." >&2; exit 1; fi

curl --config "$AUTH_CONFIG" -fsSL "$ASSET_URL" -o "$TMP/release.tar.gz"
curl --config "$AUTH_CONFIG" -fsSL "$CHECKSUM_URL" -o "$TMP/checksums.txt"
(cd "$TMP" && grep 'wolf_security_linux_amd64.tar.gz$' checksums.txt | sha256sum -c -)
tar -xzf "$TMP/release.tar.gz" -C "$TMP"
test -s "$TMP/wolf_security"

# Requested deployment policy: stop, remove the old binary, install the new one, restart.
# No rollback copy is made. Configuration and group data remain untouched.
systemctl stop "$SERVICE"
rm -f "$BIN_PATH"
install -m 0755 "$TMP/wolf_security" "$BIN_PATH"
systemctl start "$SERVICE"
systemctl --no-pager --full status "$SERVICE"
echo "Wolf Security updated from the latest GitHub Release."
