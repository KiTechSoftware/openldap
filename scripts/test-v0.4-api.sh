#!/bin/bash
# ---------------------------------------------------------------------------
# v0.4 API Test
# Verifies API hardening release gates that do not require a live LDAP bind:
#   - image metadata
#   - API disabled by default
#   - enabled API refuses to start without auth
#   - role-based bearer auth is covered by Go tests
# ---------------------------------------------------------------------------
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

CONTAINER_ENGINE="${CONTAINER_ENGINE:-docker}"
IMAGE_NAME="${IMAGE_NAME:-ldappy:v0.4.0-rc}"
EXPECTED_IMAGE_VERSION="${EXPECTED_IMAGE_VERSION:-0.4.0}"
STATE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ldappy-v04-api.XXXXXX")"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

info() {
  echo -e "${YELLOW}[v0.4-api-test]${NC} $*"
}

success() {
  echo -e "${GREEN}[v0.4-api-test]${NC} $*"
}

fail() {
  echo -e "${RED}[v0.4-api-test]${NC} $*" >&2
}

cleanup() {
  rm -rf "$STATE_DIR"
}
trap cleanup EXIT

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

run_api() {
  "$CONTAINER_ENGINE" run --rm \
    --entrypoint /usr/local/bin/ldappy_api \
    "$@" \
    "$IMAGE_NAME"
}

ensure_image
assert_image_metadata

info "Checking API disabled by default"
run_api > /tmp/ldappy-v04-api-disabled.out 2>&1
grep 'ldappy API disabled' /tmp/ldappy-v04-api-disabled.out >/dev/null
success "API is disabled by default"

info "Checking enabled API refuses unauthenticated startup"
if run_api -e LDAPPY_API_ENABLED=true > /tmp/ldappy-v04-api-noauth.out 2>&1; then
  fail "API started even though no bearer token was configured"
  exit 1
fi
grep -E 'api.enabled requires|no bearer token configured' /tmp/ldappy-v04-api-noauth.out >/dev/null
success "API refuses enabled startup without auth"

info "Checking enabled API accepts LDAPPY_API_TOKEN_FILE"
mkdir -p "$STATE_DIR/secrets"
printf 'api-secret\n' > "$STATE_DIR/secrets/ldappy_api_token"
set +e
"$CONTAINER_ENGINE" run --rm \
  --entrypoint /usr/bin/timeout \
  -v "$STATE_DIR/secrets:/run/secrets:ro" \
  -e LDAPPY_API_ENABLED=true \
  -e LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token \
  "$IMAGE_NAME" \
  3 /usr/local/bin/ldappy_api >/tmp/ldappy-v04-api-token-file.out 2>&1
api_status=$?
set -e
if [ "$api_status" -ne 124 ]; then
  fail "API did not stay running with LDAPPY_API_TOKEN_FILE"
  cat /tmp/ldappy-v04-api-token-file.out >&2
  exit 1
fi
grep 'Starting API server' /tmp/ldappy-v04-api-token-file.out >/dev/null
if grep 'api-secret' /tmp/ldappy-v04-api-token-file.out >/dev/null; then
  fail "API logs leaked the token value"
  exit 1
fi
success "API starts with token loaded from LDAPPY_API_TOKEN_FILE"

success "v0.4 API test PASSED"
