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
for cmd in curl python3 tar install systemctl mysql sha256sum; do
  command -v "$cmd" >/dev/null 2>&1 || fail "Required command not found: $cmd"
done

# Sticker image/video conversion uses FFmpeg. Install it when missing so these
# documented entertainment features work immediately after deployment.
if ! command -v ffmpeg >/dev/null 2>&1; then
  command -v apt-get >/dev/null 2>&1 || fail "FFmpeg is missing and this installer cannot install it automatically (apt-get is unavailable)."
  info "Installing FFmpeg for entertainment sticker conversion..."
  apt-get update
  DEBIAN_FRONTEND=noninteractive apt-get install -y ffmpeg
fi
command -v ffmpeg >/dev/null 2>&1 || fail "FFmpeg installation did not complete successfully."
[[ -r /dev/tty && -w /dev/tty ]] || fail "An interactive terminal is required for first-time configuration."

install -d -m 0750 "$INSTALL_DIR"
umask 077
touch "$ENV_FILE"
chmod 0600 "$ENV_FILE"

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
    BOT_TOKEN) [[ "$value" =~ ^[0-9]{5,}:[A-Za-z0-9_-]+$ ]] ;;
    TELEGRAM_API_ID) [[ "$value" =~ ^[1-9][0-9]{0,9}$ ]] && (( value <= 2147483647 )) ;;
    TELEGRAM_API_HASH) [[ "$value" =~ ^[A-Fa-f0-9]{32}$ ]] ;;
    SUPER_OWNER_ID) [[ "$value" =~ ^[1-9][0-9]*$ && "$value" != "123456789" ]] ;;
    APP_ENV) [[ "$value" == "production" || "$value" == "development" ]] ;;
    LOG_LEVEL) [[ "$value" == "debug" || "$value" == "info" || "$value" == "warn" || "$value" == "error" ]] ;;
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
    *) [[ -n "$value" ]] ;;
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
    printf '%s: ' "$label" > /dev/tty
    if [[ "$secret" == "true" ]]; then
      IFS= read -r -s value < /dev/tty
      printf '\n' > /dev/tty
    else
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


configure_mtproto_credentials() {
  local api_id api_hash answer
  api_id="$(read_env_value TELEGRAM_API_ID)"
  api_hash="$(read_env_value TELEGRAM_API_HASH)"
  if [[ -n "$api_id" && -n "$api_hash" ]] && is_valid_value TELEGRAM_API_ID "$api_id" && is_valid_value TELEGRAM_API_HASH "$api_hash"; then
    info "MTProto API credentials already exist in .env; keeping the saved values."
    return 0
  fi

  if [[ -z "$api_id" && -z "$api_hash" ]]; then
    printf 'Enable advanced Telegram participant-list access with MTProto? [y/N]: ' > /dev/tty
  else
    printf 'MTProto credentials are incomplete or invalid. Configure both now? [y/N]: ' > /dev/tty
  fi
  IFS= read -r answer < /dev/tty
  if [[ ! "$answer" =~ ^([Yy]|[Yy][Ee][Ss])$ ]]; then
    write_env_value TELEGRAM_API_ID ""
    write_env_value TELEGRAM_API_HASH ""
    info "MTProto access remains disabled; the Bot API features will continue to work."
    return 0
  fi

  prompt_required TELEGRAM_API_ID "Telegram API ID (from my.telegram.org/apps)" false
  prompt_required TELEGRAM_API_HASH "Telegram API Hash (from my.telegram.org/apps)" true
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

ensure_mysql_database() {
  local dsn user password host port database
  dsn="$(read_env_value MYSQL_DSN)"
  if [[ -n "$dsn" ]]; then
    mapfile -t parsed < <(python3 - "$dsn" <<'PYDSN'
import re, sys
m = re.match(r"^([^:]+):([^@]+)@tcp\(([^):]+):([0-9]+)\)/([^?]+)", sys.argv[1])
if m:
    print("\n".join(m.groups()))
PYDSN
    )
    if [[ "${#parsed[@]}" -eq 5 ]]; then
      user="${parsed[0]}"; password="${parsed[1]}"; host="${parsed[2]}"; port="${parsed[3]}"; database="${parsed[4]}"
      if MYSQL_PWD="$password" mysql --protocol=tcp --host="$host" --port="$port" --user="$user" "$database" -Nse 'SELECT 1' >/dev/null 2>&1; then
        info "MySQL database and credentials already exist in .env; keeping the saved credentials."
        return 0
      fi
    fi
  fi

  info "Creating/verifying the Wolf Security MySQL database and dedicated user automatically..."
  mysql --protocol=socket --user=root -Nse 'SELECT 1' >/dev/null 2>&1 || fail "Cannot access MySQL as local root via socket. Enable local root socket authentication or grant root access before installation. No database password is requested or stored by this installer."

  user="wolf_security"
  password="$(python3 -c 'import secrets; print(secrets.token_hex(32))')"
  database="wolf_security"
  mysql --protocol=socket --user=root <<SQL
CREATE DATABASE IF NOT EXISTS \`${database}\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS '${user}'@'127.0.0.1' IDENTIFIED BY '${password}';
ALTER USER '${user}'@'127.0.0.1' IDENTIFIED BY '${password}';
GRANT ALL PRIVILEGES ON \`${database}\`.* TO '${user}'@'127.0.0.1';
GRANT CREATE ON *.* TO '${user}'@'127.0.0.1';
GRANT ALL PRIVILEGES ON \`wolf\\_group\\_%\`.* TO '${user}'@'127.0.0.1';
FLUSH PRIVILEGES;
SQL
  dsn="${user}:${password}@tcp(127.0.0.1:3306)/${database}?parseTime=true&charset=utf8mb4"
  write_env_value MYSQL_DSN "$dsn"
  unset password dsn
  info "MySQL database, dedicated user, and random 256-bit password are ready; DSN saved in .env."
}

info "First-time configuration (valid saved values will not be requested again)."
prompt_required BOT_TOKEN "Telegram Bot Token (from BotFather)" true
configure_mtproto_credentials
prompt_required SUPER_OWNER_ID "Numeric Telegram ID of the super owner" false
ensure_mysql_database
prompt_with_default APP_ENV "Application environment" "production"
prompt_with_default LOG_LEVEL "Log level (debug/info/warn/error)" "info"
prompt_with_default GROUP_STORAGE_DIR "Group data directory (inside /opt/wolf_security, no spaces)" "${INSTALL_DIR}/storage/groups"
prompt_with_default POLLING_TIMEOUT "Telegram polling timeout" "10s"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
info "Downloading the latest public GitHub Release..."
curl -fsSL --retry 2 -H 'Accept: application/vnd.github+json' -H 'User-Agent: Wolf-Security-Installer' "$API" -o "$TMP/release.json" || fail "Could not read the latest public GitHub Release. Make sure a Release has been published."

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
CHECKSUM_URL="$(python3 - "$TMP/release.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    data = json.load(f)
for asset in data.get("assets", []):
    if asset.get("name") == "checksums.txt":
        print(asset.get("browser_download_url", ""))
        break
PY
)"
[[ -n "$ASSET_URL" && -n "$CHECKSUM_URL" ]] || fail "Latest public Release is missing the binary or checksum asset."
curl -fsSL --retry 2 -H 'User-Agent: Wolf-Security-Installer' "$ASSET_URL" -o "$TMP/release.tar.gz" || fail "Could not download the Release asset."
curl -fsSL --retry 2 -H 'User-Agent: Wolf-Security-Installer' "$CHECKSUM_URL" -o "$TMP/checksums.txt" || fail "Could not download the checksum asset."
(cd "$TMP" && grep 'wolf_security_linux_amd64.tar.gz$' checksums.txt | sha256sum -c -) || fail "Release checksum verification failed."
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
info "Configuration saved at ${ENV_FILE}; future runs reuse valid values and ask only for missing values."
