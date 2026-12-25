#!/usr/bin/env bash
set -Eeuo pipefail

# Safe source upgrade for the existing Wolf Security systemd installation.
# It never deletes /opt/wolf_security, .env, group storage, or MySQL databases.

REPO_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
INSTALL_DIR="/opt/wolf_security"
ENV_FILE="${INSTALL_DIR}/.env"
BIN_PATH="/usr/local/bin/wolf_security"
SERVICE="wolf_security.service"

fail() { echo "[ERROR] $*" >&2; exit 1; }
info() { echo "[Wolf Security] $*"; }

[[ "${EUID}" -eq 0 ]] || fail "Run with sudo/root: sudo ./deploy/upgrade_from_source.sh"
command -v go >/dev/null 2>&1 || fail "Go is not installed. Install Go 1.23.3 or newer first."
command -v systemctl >/dev/null 2>&1 || fail "systemctl is unavailable."
command -v install >/dev/null 2>&1 || fail "install command is unavailable."
command -v sha256sum >/dev/null 2>&1 || fail "sha256sum is unavailable."
command -v sort >/dev/null 2>&1 || fail "sort is unavailable."

[[ -f "${REPO_ROOT}/go.mod" ]] || fail "go.mod not found. Run this script from the extracted source archive."
[[ -f "${ENV_FILE}" ]] || fail "Existing configuration ${ENV_FILE} was not found. No changes were made."
[[ -f "${BIN_PATH}" ]] || fail "Existing executable ${BIN_PATH} was not found. No changes were made."
systemctl cat "${SERVICE}" >/dev/null 2>&1 || fail "Existing ${SERVICE} unit was not found. No changes were made."
systemctl is-active --quiet "${SERVICE}" || fail "${SERVICE} is not active. Start or diagnose the existing service before upgrading. No files were changed."

GO_VERSION="$(go env GOVERSION)"
GO_VERSION="${GO_VERSION#go}"
if [[ "$(printf '%s\n' '1.23.3' "${GO_VERSION}" | sort -V | head -n1)" != "1.23.3" ]]; then
  fail "Go ${GO_VERSION} is too old. This project requires Go 1.23.3 or newer. No server files were changed."
fi

ENV_SHA_BEFORE="$(sha256sum "${ENV_FILE}" | awk '{print $1}')"
cd "${REPO_ROOT}"
info "Resolving and verifying Go dependencies..."
go mod tidy
go mod verify
info "Running go vet..."
go vet ./...
info "Running all tests..."
go test -count=1 ./...

TMP_DIR="$(mktemp -d /tmp/wolf-security-source-upgrade.XXXXXX)"
trap 'rm -rf "${TMP_DIR}"' EXIT
NEW_BINARY="${TMP_DIR}/wolf_security"
info "Building Linux AMD64 executable..."
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o "${NEW_BINARY}" ./cmd/wolf_security
[[ -s "${NEW_BINARY}" ]] || fail "Build did not create an executable. Existing service remains unchanged."

ENV_SHA_AFTER="$(sha256sum "${ENV_FILE}" | awk '{print $1}')"
[[ "${ENV_SHA_BEFORE}" == "${ENV_SHA_AFTER}" ]] || fail "The existing .env changed during verification. Refusing to install."

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
BACKUP_DIR="${INSTALL_DIR}/backups/refactor-${STAMP}"
install -d -m 0700 "${BACKUP_DIR}"
cp -a "${BIN_PATH}" "${BACKUP_DIR}/wolf_security.previous"
cp -a "${ENV_FILE}" "${BACKUP_DIR}/env.snapshot"
printf '%s  %s\n' "$(sha256sum "${BIN_PATH}" | awk '{print $1}')" "wolf_security.previous" > "${BACKUP_DIR}/SHA256SUMS"
chmod 0600 "${BACKUP_DIR}/env.snapshot" "${BACKUP_DIR}/SHA256SUMS"

info "All source checks passed. Backing up the current executable to ${BACKUP_DIR}."
systemctl stop "${SERVICE}"
if ! install -m 0755 "${NEW_BINARY}" "${BIN_PATH}.new"; then
  systemctl start "${SERVICE}" || true
  fail "Could not stage the new executable. The previous binary was not replaced."
fi
if ! mv -f "${BIN_PATH}.new" "${BIN_PATH}"; then
  rm -f "${BIN_PATH}.new"
  systemctl start "${SERVICE}" || true
  fail "Could not atomically replace the executable. The previous binary remains in place."
fi

if ! systemctl start "${SERVICE}"; then
  info "New service start failed; restoring the previous executable..."
  install -m 0755 "${BACKUP_DIR}/wolf_security.previous" "${BIN_PATH}"
  systemctl start "${SERVICE}" || true
  journalctl -u "${SERVICE}" -n 40 --no-pager || true
  fail "Upgrade rolled back. Previous executable restored. Backup: ${BACKUP_DIR}"
fi

ACTIVE=false
for _ in $(seq 1 20); do
  if systemctl is-active --quiet "${SERVICE}"; then ACTIVE=true; break; fi
  sleep 1
done
if [[ "${ACTIVE}" != true ]]; then
  info "Service did not become active; restoring the previous executable..."
  systemctl stop "${SERVICE}" || true
  install -m 0755 "${BACKUP_DIR}/wolf_security.previous" "${BIN_PATH}"
  systemctl start "${SERVICE}" || true
  journalctl -u "${SERVICE}" -n 40 --no-pager || true
  fail "Upgrade rolled back. Previous executable restored. Backup: ${BACKUP_DIR}"
fi

ENV_SHA_FINAL="$(sha256sum "${ENV_FILE}" | awk '{print $1}')"
[[ "${ENV_SHA_BEFORE}" == "${ENV_SHA_FINAL}" ]] || {
  info "Unexpected .env change detected; restoring the saved configuration snapshot..."
  systemctl stop "${SERVICE}" || true
  install -m 0755 "${BACKUP_DIR}/wolf_security.previous" "${BIN_PATH}"
  install -m 0600 "${BACKUP_DIR}/env.snapshot" "${ENV_FILE}"
  systemctl start "${SERVICE}" || true
  fail "Configuration and previous executable restored. Check the system before further changes."
}

info "Upgrade completed; ${SERVICE} is active."
info "The .env file, group storage, and MySQL databases were not deleted or migrated."
info "Previous executable and protected .env snapshot: ${BACKUP_DIR}"
systemctl --no-pager --full status "${SERVICE}" || true
