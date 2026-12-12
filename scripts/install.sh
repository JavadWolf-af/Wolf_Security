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
