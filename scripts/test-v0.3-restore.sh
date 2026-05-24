#!/bin/bash
# ---------------------------------------------------------------------------
# v0.3 Restore Test
# Verifies that the top-level CLI can backup and restore a live single-node
# container using the supervisor-managed slapd service.
# ---------------------------------------------------------------------------
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

CONTAINER_ENGINE="${CONTAINER_ENGINE:-docker}"
IMAGE_NAME="${IMAGE_NAME:-ldappy:v0.3.0-rc}"
CONTAINER_NAME="${CONTAINER_NAME:-ldappy-v03-restore-test}"
LDAP_BASE_DN="${LDAP_BASE_DN:-dc=example,dc=com}"
LDAP_ADMIN_DN="${LDAP_ADMIN_DN:-cn=admin,${LDAP_BASE_DN}}"
LDAP_ADMIN_PASSWORD="${LDAP_ADMIN_PASSWORD:-admin123}"
STATE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ldappy-v03-restore.XXXXXX")"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

info() {
  echo -e "${YELLOW}[v0.3-restore-test]${NC} $*"
}

success() {
  echo -e "${GREEN}[v0.3-restore-test]${NC} $*"
}

fail() {
  echo -e "${RED}[v0.3-restore-test]${NC} $*" >&2
}

cleanup_dir() {
  if [ "$CONTAINER_ENGINE" = "podman" ]; then
    podman unshare rm -rf "$STATE_DIR" >/dev/null 2>&1 || rm -rf "$STATE_DIR" 2>/dev/null || true
  else
    rm -rf "$STATE_DIR" 2>/dev/null || true
  fi
}

cleanup() {
  "$CONTAINER_ENGINE" rm -f "$CONTAINER_NAME" >/dev/null 2>&1 || true
  cleanup_dir
}

trap cleanup EXIT

ensure_image() {
  if ! "$CONTAINER_ENGINE" image inspect "$IMAGE_NAME" >/dev/null 2>&1; then
    info "Building image: $IMAGE_NAME"
    cd "$PROJECT_DIR"
    "$CONTAINER_ENGINE" build -t "$IMAGE_NAME" -f docker/Dockerfile .
  fi
}

prepare_state() {
  mkdir -p "$STATE_DIR/data" "$STATE_DIR/slapd.d" "$STATE_DIR/config" "$STATE_DIR/certs" "$STATE_DIR/logs"
}

wait_for_bind() {
  for i in {1..60}; do
    if "$CONTAINER_ENGINE" exec "$CONTAINER_NAME" \
      ldapwhoami -x -H ldap://127.0.0.1:389 \
        -D "$LDAP_ADMIN_DN" \
        -w "$LDAP_ADMIN_PASSWORD" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

run_container() {
  "$CONTAINER_ENGINE" run -d \
    --name "$CONTAINER_NAME" \
    -e LDAP_ROOT_PASSWORD="$LDAP_ADMIN_PASSWORD" \
    -e LDAPPY_API_ENABLED=false \
    -v "$STATE_DIR/data:/var/lib/ldap:Z" \
    -v "$STATE_DIR/slapd.d:/etc/ldap/slapd.d:Z" \
    -v "$STATE_DIR/config:/etc/ldappy:Z" \
    -v "$STATE_DIR/certs:/etc/ssl/ldap:Z" \
    -v "$STATE_DIR/logs:/var/log/ldap:Z" \
    "$IMAGE_NAME" >/dev/null
}

extract_backup_file() {
  grep -o '"backup_file":"[^"]*"' | head -n1 | cut -d: -f2- | tr -d '"'
}

ensure_image
cleanup
prepare_state

info "Starting single-node container"
run_container
wait_for_bind || {
  fail "container did not accept admin bind"
  exit 1
}

info "Creating data backup"
backup_output="$("$CONTAINER_ENGINE" exec "$CONTAINER_NAME" /usr/local/bin/ldappy --json backup data)"
backup_file="$(printf '%s\n' "$backup_output" | extract_backup_file)"
if [ -z "$backup_file" ]; then
  fail "backup command did not return a backup_file"
  exit 1
fi

cat > "$STATE_DIR/add.ldif" <<EOF
dn: ou=v03restore,${LDAP_BASE_DN}
objectClass: organizationalUnit
ou: v03restore
EOF

info "Adding test entry after backup"
"$CONTAINER_ENGINE" cp "$STATE_DIR/add.ldif" "$CONTAINER_NAME:/tmp/add.ldif"
"$CONTAINER_ENGINE" exec "$CONTAINER_NAME" \
  ldapadd -x -H ldap://127.0.0.1:389 \
    -D "$LDAP_ADMIN_DN" \
    -w "$LDAP_ADMIN_PASSWORD" \
    -f /tmp/add.ldif >/dev/null

"$CONTAINER_ENGINE" exec "$CONTAINER_NAME" \
  ldapsearch -x -H ldap://127.0.0.1:389 \
    -D "$LDAP_ADMIN_DN" \
    -w "$LDAP_ADMIN_PASSWORD" \
    -b "ou=v03restore,${LDAP_BASE_DN}" dn | grep '^dn:' >/dev/null

info "Restoring backup and checking service recovery"
"$CONTAINER_ENGINE" exec "$CONTAINER_NAME" /usr/local/bin/ldappy --yes restore --file "$backup_file" >/dev/null
wait_for_bind || {
  fail "container did not accept admin bind after restore"
  exit 1
}

if "$CONTAINER_ENGINE" exec "$CONTAINER_NAME" \
  ldapsearch -x -H ldap://127.0.0.1:389 \
    -D "$LDAP_ADMIN_DN" \
    -w "$LDAP_ADMIN_PASSWORD" \
    -b "ou=v03restore,${LDAP_BASE_DN}" dn 2>/dev/null | grep '^dn:' >/dev/null; then
  fail "restored directory still contains entry created after backup"
  exit 1
fi

success "v0.3 backup/restore test PASSED"
