#!/usr/bin/env bash
set -Eeuo pipefail

REPO="JavadWolf-af/Wolf_Security"
INSTALL_DIR="/opt/wolf_security"
BIN_PATH="/usr/local/bin/wolf_security"
SERVICE="wolf_security.service"
ENV_FILE="${INSTALL_DIR}/.env"
API="https://api.github.com/repos/${REPO}/releases/latest"

fail() { echo "[ERROR] $*" >&2; exit 1; }
info() { echo "[Wolf Security] $*"; }

[[ "${EUID}" -eq 0 ]] || fail "Run with sudo/root."
for cmd in curl python3 tar install systemctl; do
  command -v "$cmd" >/dev/null 2>&1 || fail "Required command not found: $cmd"
done
[[ -r /dev/tty && -w /dev/tty ]] || fail "An interactive terminal is required for the first-time configuration."

install -d -m 0750 "$INSTALL_DIR"
umask 077
touch "$ENV_FILE"
chmod 0600 "$ENV_FILE"

# Read a single key from .env without sourcing/evaluating the file.
read_env_value() {
  python3 - "$ENV_FILE" "$1" <<'PY'
import json, sys
path, wanted = sys.argv[1:]
try:
    lines = open(path, encoding="utf-8").read().splitlines()
except FileNotFoundError:
    raise SystemExit(0)
for line in reversed(lines):
    s = line.strip()
    if not s or s.startswith("#"):
        continue
    if s.startswith("export "):
        s = s[7:].lstrip()
    if "=" not in s:
        continue
    key, value = s.split("=", 1)
    if key.strip() != wanted:
        continue
    value = value.strip()
    if value.startswith('"'):
        try:
            value = json.loads(value)
        except Exception:
            value = value[1:-1] if value.endswith('"') else value[1:]
    elif value.startswith("'"):
        value = value[1:-1] if value.endswith("'") else value[1:]
    print(value)
    break
PY
}

# Update one .env key atomically. Values are JSON-quoted, which is compatible
# with systemd EnvironmentFile and the Go dotenv loader used by this project.
write_env_value() {
  local key="$1" value="$2"
  ENV_KEY="$key" ENV_VALUE="$value" python3 - "$ENV_FILE" <<'PY'
import json, os, re, sys, tempfile
path = sys.argv[1]
key = os.environ.pop("ENV_KEY")
value = os.environ.pop("ENV_VALUE")
if "\n" in value or "\r" in value:
    raise SystemExit("newlines are not allowed in .env values")
try:
    with open(path, encoding="utf-8") as f:
        lines = f.read().splitlines()
except FileNotFoundError:
    lines = []
pattern = re.compile(r"^\s*(?:export\s+)?" + re.escape(key) + r"\s*=")
replacement = key + "=" + json.dumps(value, ensure_ascii=False)
result, replaced = [], False
for line in lines:
    if pattern.match(line):
        if not replaced:
            result.append(replacement)
            replaced = True
    else:
        result.append(line)
if not replaced:
    if result and result[-1] != "":
        result.append("")
    result.append(replacement)
directory = os.path.dirname(path)
fd, tmp = tempfile.mkstemp(prefix=".env.", dir=directory, text=True)
try:
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        f.write("\n".join(result) + "\n")
        f.flush()
        os.fsync(f.fileno())
    os.chmod(tmp, 0o600)
    os.replace(tmp, path)
finally:
    if os.path.exists(tmp):
        os.unlink(tmp)
PY
}

is_valid_value() {
  local key="$1" value="$2"
  case "$key" in
    BOT_TOKEN)
      [[ "$value" =~ ^[0-9]{5,}:[A-Za-z0-9_-]+$ ]]
      ;;
    SUPER_OWNER_ID)
      [[ "$value" =~ ^[1-9][0-9]*$ && "$value" != "123456789" ]]
      ;;
    MYSQL_DSN)
      [[ -n "$value" && "$value" != *"replace_me"* && "$value" == *"@"* && "$value" == *"/"* ]]
      ;;
    GITHUB_TOKEN)
      [[ -n "$value" ]]
      ;;
    APP_ENV)
      [[ "$value" == "production" || "$value" == "development" ]]
      ;;
    LOG_LEVEL)
      [[ "$value" == "debug" || "$value" == "info" || "$value" == "warn" || "$value" == "error" ]]
      ;;
    GROUP_STORAGE_DIR)
      [[ "$value" == /* && "$value" != *[[:space:]]* ]] || return 1
      python3 - "$value" "$INSTALL_DIR" <<'PYDIR'
import os, sys
path = os.path.realpath(sys.argv[1])
base = os.path.realpath(sys.argv[2])
try:
    safe = os.path.commonpath((path, base)) == base and path != base
except ValueError:
    safe = False
raise SystemExit(0 if safe else 1)
PYDIR
      ;;
    POLLING_TIMEOUT)
      python3 - "$value" <<'PYDURATION'
import re, sys
value = sys.argv[1]
parts = re.findall(r"([0-9]+(?:\.[0-9]+)?)(ns|us|µs|ms|s|m|h)", value)
valid = "".join(number + unit for number, unit in parts) == value and bool(parts)
positive = any(float(number) > 0 for number, _ in parts)
raise SystemExit(0 if valid and positive else 1)
PYDURATION
      ;;
    *)
      [[ -n "$value" ]]
      ;;
  esac
}

prompt_required() {
  local key="$1" label="$2" secret="${3:-false}" current value
  current="$(read_env_value "$key")"
  if [[ -n "$current" ]] && is_valid_value "$key" "$current"; then
    info "$label already exists in .env; keeping the saved value."
    return 0
  fi

  while true; do
    if [[ "$secret" == "true" ]]; then
      printf '%s: ' "$label" > /dev/tty
      IFS= read -r -s value < /dev/tty
      printf '\n' > /dev/tty
    else
      printf '%s: ' "$label" > /dev/tty
      IFS= read -r value < /dev/tty
    fi
    if is_valid_value "$key" "$value"; then
      write_env_value "$key" "$value"
      info "$key saved in ${ENV_FILE}."
      return 0
    fi
    echo "Invalid or empty value. Please try again." > /dev/tty
  done
}

prompt_with_default() {
  local key="$1" label="$2" default="$3" current value
  current="$(read_env_value "$key")"
  if [[ -n "$current" ]] && is_valid_value "$key" "$current"; then
    info "$label already exists in .env; keeping the saved value."
    return 0
  fi
  while true; do
    printf '%s [%s]: ' "$label" "$default" > /dev/tty
    IFS= read -r value < /dev/tty
    [[ -n "$value" ]] || value="$default"
    if is_valid_value "$key" "$value"; then
      write_env_value "$key" "$value"
      info "$key saved in ${ENV_FILE}."
      return 0
    fi
    echo "Invalid value. Please try again." > /dev/tty
  done
}

info "First-time configuration (saved values will not be requested again)."
prompt_required BOT_TOKEN "Telegram Bot Token (from BotFather)" true
prompt_required SUPER_OWNER_ID "Numeric Telegram ID of the super owner" false
prompt_required MYSQL_DSN "MySQL DSN (database wolf_security must exist)" true
prompt_with_default APP_ENV "Application environment" "production"
prompt_with_default LOG_LEVEL "Log level (debug/info/warn/error)" "info"
prompt_with_default GROUP_STORAGE_DIR "Group data directory (inside /opt/wolf_security, no spaces)" "${INSTALL_DIR}/storage/groups"
prompt_with_default POLLING_TIMEOUT "Telegram polling timeout" "10s"
# This repository is private; the token is needed to read Releases.
if [[ -n "${GITHUB_TOKEN:-}" ]]; then
  write_env_value GITHUB_TOKEN "$GITHUB_TOKEN"
fi
prompt_required GITHUB_TOKEN "GitHub token with Contents: Read access" true

TOKEN="$(read_env_value GITHUB_TOKEN)"
[[ -n "$TOKEN" ]] || fail "GITHUB_TOKEN is required to download from this private repository."
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
AUTH_CONFIG="$TMP/github-auth.conf"
printf 'header = "Authorization: Bearer %s"\n' "$TOKEN" > "$AUTH_CONFIG"
chmod 0600 "$AUTH_CONFIG"
unset TOKEN

info "Downloading the latest GitHub Release..."
if ! curl --config "$AUTH_CONFIG" -fsSL --retry 2 -H 'Accept: application/vnd.github+json' -H 'User-Agent: Wolf-Security-Installer' "$API" -o "$TMP/release.json"; then
  fail "Could not read the latest Release. Check that the GitHub token has access to this private repository."
fi
ASSET_URL="$(python3 - "$TMP/release.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    data = json.load(f)
for asset in data.get("assets", []):
    if asset.get("name") == "wolf_security_linux_amd64.tar.gz":
        print(asset.get("browser_download_url", ""))
        break
PY
)"
[[ -n "$ASSET_URL" ]] || fail "Latest Release does not contain wolf_security_linux_amd64.tar.gz."

curl --config "$AUTH_CONFIG" -fsSL --retry 2 -H 'User-Agent: Wolf-Security-Installer' "$ASSET_URL" -o "$TMP/release.tar.gz" || fail "Could not download the Release asset."
tar -xzf "$TMP/release.tar.gz" -C "$TMP"
[[ -s "$TMP/wolf_security" ]] || fail "Release archive does not contain the wolf_security executable."

GROUP_STORAGE_DIR="$(read_env_value GROUP_STORAGE_DIR)"
install -d -m 0750 "$GROUP_STORAGE_DIR"
if ! id wolfsecurity >/dev/null 2>&1; then
  useradd --system --home "$INSTALL_DIR" --shell /usr/sbin/nologin wolfsecurity
fi
install -m 0755 "$TMP/wolf_security" "$BIN_PATH"
if [[ -f "$TMP/update" ]]; then install -m 0755 "$TMP/update" /usr/local/bin/update; fi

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
EnvironmentFile=${ENV_FILE}
ExecStart=${BIN_PATH}
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=full
ReadWritePaths=${INSTALL_DIR} ${GROUP_STORAGE_DIR}

[Install]
WantedBy=multi-user.target
UNIT

chown -R wolfsecurity:wolfsecurity "$INSTALL_DIR" "$GROUP_STORAGE_DIR"
chmod 0600 "$ENV_FILE"
systemctl daemon-reload
systemctl enable "$SERVICE" >/dev/null
if ! systemctl restart "$SERVICE"; then
  echo "Service failed to start. Recent logs:" >&2
  journalctl -u "$SERVICE" -n 30 --no-pager >&2 || true
  fail "Installation files are in place, but the service did not start. Check MySQL and .env."
fi
info "Installation completed and Wolf Security is running."
info "Configuration saved at ${ENV_FILE}; future runs reuse it and ask only for missing values."
