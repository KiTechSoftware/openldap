#!/bin/bash
# ---------------------------------------------------------------------------
# v0.5 Config/Secrets Test
# Verifies production single-node config gates:
#   - image metadata version
#   - config validate accepts file-based secrets and bootstrap dirs
#   - SSHA requires explicit compatibility opt-in
# ---------------------------------------------------------------------------
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

CONTAINER_ENGINE="${CONTAINER_ENGINE:-docker}"
IMAGE_NAME="${IMAGE_NAME:-ldappy:v0.5.0-rc}"
EXPECTED_IMAGE_VERSION="${EXPECTED_IMAGE_VERSION:-0.5.0}"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

info() {
  echo -e "${YELLOW}[v0.5-config-test]${NC} $*"
}

success() {
  echo -e "${GREEN}[v0.5-config-test]${NC} $*"
}

fail() {
  echo -e "${RED}[v0.5-config-test]${NC} $*" >&2
}

ensure_image() {
  if ! "$CONTAINER_ENGINE" image inspect "$IMAGE_NAME" >/dev/null 2>&1; then
    info "Building image: $IMAGE_NAME"
    cd "$PROJECT_DIR"
    "$CONTAINER_ENGINE" build -t "$IMAGE_NAME" -f docker/Dockerfile .
  fi
}

assert_image_metadata() {
  labels="$("$CONTAINER_ENGINE" image inspect "$IMAGE_NAME" --format '{{ json .Config.Labels }}')"
  case "$labels" in
    *'"org.opencontainers.image.version":"'"$EXPECTED_IMAGE_VERSION"'"'*|*'"org.opencontainers.image.version": "'"$EXPECTED_IMAGE_VERSION"'"'*) ;;
    *) fail "image version label is not $EXPECTED_IMAGE_VERSION"; return 1 ;;
  esac
  case "$labels" in
    *'"org.opencontainers.image.title":"openldap"'*|*'"org.opencontainers.image.title": "openldap"'*) ;;
    *) fail "image title label is not openldap"; return 1 ;;
  esac
  case "$labels" in
    *'"org.opencontainers.image.source":"https://github.com/kitechsoftware/openldap"'*|*'"org.opencontainers.image.source": "https://github.com/kitechsoftware/openldap"'*) ;;
    *) fail "image source label does not point to kitechsoftware/openldap"; return 1 ;;
  esac
}

run_ldappy() {
  "$CONTAINER_ENGINE" run --rm \
    -v "$PROJECT_DIR/examples/config:/work/config:ro" \
    -v "$PROJECT_DIR:/work/project:ro" \
    -w /work/project \
    "$@" \
    "$IMAGE_NAME" \
    /usr/local/bin/ldappy
}

STATE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ldappy-v05-config.XXXXXX")"
cleanup() {
  rm -rf "$STATE_DIR"
}
trap cleanup EXIT

mkdir -p "$STATE_DIR/schema.d" "$STATE_DIR/bootstrap.ldif.d" "$STATE_DIR/bootstrap.d" "$STATE_DIR/secrets"
printf 'admin-secret\n' > "$STATE_DIR/secrets/ldap_admin_password"
printf 'api-admin-secret\n' > "$STATE_DIR/secrets/ldappy_api_admin_token"

ensure_image
assert_image_metadata

info "Checking production config validates with file-based secrets and bootstrap dirs"
"$CONTAINER_ENGINE" run --rm \
  -v "$PROJECT_DIR/examples/config/production-single-node.toml:/etc/ldappy/config.toml:ro" \
  -v "$STATE_DIR/secrets:/run/secrets:ro" \
  -v "$STATE_DIR/schema.d:/etc/ldappy/schema.d:ro" \
  -v "$STATE_DIR/bootstrap.ldif.d:/etc/ldappy/bootstrap.ldif.d:ro" \
  -v "$STATE_DIR/bootstrap.d:/etc/ldappy/bootstrap.d" \
  "$IMAGE_NAME" \
  /usr/local/bin/ldappy --json --config /etc/ldappy/config.toml config validate >/tmp/ldappy-v05-config-valid.out
grep '"valid":true' /tmp/ldappy-v05-config-valid.out >/dev/null
success "Production config validates"

info "Checking schema verification command accepts configured empty schema dir"
"$CONTAINER_ENGINE" run --rm \
  -v "$PROJECT_DIR/examples/config/production-single-node.toml:/etc/ldappy/config.toml:ro" \
  -v "$STATE_DIR/secrets:/run/secrets:ro" \
  -v "$STATE_DIR/schema.d:/etc/ldappy/schema.d:ro" \
  -v "$STATE_DIR/bootstrap.ldif.d:/etc/ldappy/bootstrap.ldif.d:ro" \
  -v "$STATE_DIR/bootstrap.d:/etc/ldappy/bootstrap.d" \
  "$IMAGE_NAME" \
  /usr/local/bin/ldappy --json --config /etc/ldappy/config.toml verify schema >/tmp/ldappy-v05-schema.out
grep '"valid":true' /tmp/ldappy-v05-schema.out >/dev/null
success "Schema verification command works"

info "Checking SSHA compatibility fallback is explicit"
cat > "$STATE_DIR/ssha-without-optin.toml" <<'EOF'
version = "v1"

[ldap]
domain = "example.com"
organization = "Example Org"
base_dn = "dc=example,dc=com"
admin_user = "admin"
password_hash = "{SSHA}"

[modules]
tls = false
password_hashing = true
import_ldif = false
pam_integration = false
EOF

if "$CONTAINER_ENGINE" run --rm \
  -v "$STATE_DIR/ssha-without-optin.toml:/etc/ldappy/config.toml:ro" \
  "$IMAGE_NAME" \
  /usr/local/bin/ldappy --config /etc/ldappy/config.toml config validate >/tmp/ldappy-v05-ssha.out 2>&1; then
  fail "config validate accepted {SSHA} without opt-in"
  exit 1
fi
grep 'allow_ssha_fallback' /tmp/ldappy-v05-ssha.out >/dev/null
success "SSHA fallback requires explicit opt-in"

success "v0.5 config/secrets test PASSED"
