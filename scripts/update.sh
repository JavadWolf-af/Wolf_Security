#!/usr/bin/env bash
set -Eeuo pipefail

# Public-repository updater. Usage: sudo update wolf_security
if [[ "${1:-}" != "wolf_security" || $# -ne 1 ]]; then
  echo "Usage: update wolf_security" >&2
  exit 2
fi

if [[ "${EUID}" -ne 0 ]]; then
  echo "Run as root: sudo update wolf_security" >&2
  exit 1
fi

REPO="JavadWolf-af/Wolf_Security"
BIN_PATH="/usr/local/bin/wolf_security"
SERVICE="wolf_security.service"
API="https://api.github.com/repos/${REPO}/releases/latest"
ASSET_NAME="wolf_security_linux_amd64.tar.gz"

for required_cmd in curl python3 tar sha256sum systemctl install; do
  command -v "$required_cmd" >/dev/null 2>&1 || {
    echo "Required command not found: ${required_cmd}" >&2
    exit 1
  }
done

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
JSON_FILE="$TMP/release.json"

# The repository is public, so the GitHub API and release assets need no token.
curl -fsSL --retry 3 \
  -H 'Accept: application/vnd.github+json' \
  -H 'X-GitHub-Api-Version: 2022-11-28' \
  -H 'User-Agent: Wolf-Security-Updater' \
  "$API" -o "$JSON_FILE"

readarray -t RELEASE_INFO < <(python3 - "$JSON_FILE" "$ASSET_NAME" <<'PY'
import json
import sys

path, wanted_asset = sys.argv[1:]
with open(path, encoding="utf-8") as fh:
    release = json.load(fh)

print(release.get("tag_name", "unknown"))
for asset in release.get("assets", []):
    if asset.get("name") == wanted_asset:
        print(asset.get("browser_download_url", ""))
        break
else:
    print("")

for asset in release.get("assets", []):
    if asset.get("name") == "checksums.txt":
        print(asset.get("browser_download_url", ""))
        break
else:
    print("")
PY
)

RELEASE_TAG="${RELEASE_INFO[0]:-unknown}"
ASSET_URL="${RELEASE_INFO[1]:-}"
CHECKSUM_URL="${RELEASE_INFO[2]:-}"

if [[ -z "$ASSET_URL" || -z "$CHECKSUM_URL" ]]; then
  echo "Latest public GitHub Release (${RELEASE_TAG}) is missing ${ASSET_NAME} or checksums.txt." >&2
  exit 1
fi

echo "[Wolf Security] Downloading public release ${RELEASE_TAG}..."
curl -fsSL --retry 3 "$ASSET_URL" -o "$TMP/$ASSET_NAME"
curl -fsSL --retry 3 "$CHECKSUM_URL" -o "$TMP/checksums.txt"

if ! grep -F "  ${ASSET_NAME}" "$TMP/checksums.txt" >/dev/null; then
  echo "Checksum entry for ${ASSET_NAME} was not found." >&2
  exit 1
fi
(
  cd "$TMP"
  grep -F "  ${ASSET_NAME}" checksums.txt | sha256sum -c -
)

tar -xzf "$TMP/$ASSET_NAME" -C "$TMP"
if [[ ! -s "$TMP/wolf_security" ]]; then
  echo "Release archive does not contain a valid wolf_security binary." >&2
  exit 1
fi

# Per requested deployment policy: no backup/rollback; replace and restart.
systemctl stop "$SERVICE"
rm -f "$BIN_PATH"
install -m 0755 "$TMP/wolf_security" "$BIN_PATH"
systemctl start "$SERVICE"
systemctl --no-pager --full status "$SERVICE"

echo "[Wolf Security] Updated successfully to ${RELEASE_TAG}."
