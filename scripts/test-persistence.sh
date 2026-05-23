#!/bin/bash
# ---------------------------------------------------------------------------
# Persistence Test for OpenLDAP Container
# Verifies that LDAP data survives container restart
# ---------------------------------------------------------------------------
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

# Configuration
CONTAINER_NAME="${CONTAINER_NAME:-ldappy-test-persist}"
IMAGE_NAME="${IMAGE_NAME:-ldappy:local}"
CONTAINER_ENGINE="${CONTAINER_ENGINE:-docker}"
TEST_DN="cn=persistence-test,dc=example,dc=com"
TEST_ATTR="description"
TEST_VALUE="persistence-test-$(date +%s)"
LDAP_BASE_DN="dc=example,dc=com"
LDAP_ADMIN_DN="cn=admin,${LDAP_BASE_DN}"
LDAP_ADMIN_PASSWORD="${LDAP_ADMIN_PASSWORD:-admin123}"
STATE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ldappy-persist.XXXXXX")"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo_info() {
  echo -e "${YELLOW}[persistence-test]${NC} $*"
}

echo_success() {
  echo -e "${GREEN}[persistence-test]${NC} ✅ $*"
}

echo_error() {
  echo -e "${RED}[persistence-test]${NC} ❌ $*"
}

# Cleanup function
cleanup() {
  echo_info "Cleaning up test container..."
  "$CONTAINER_ENGINE" rm -f "$CONTAINER_NAME" >/dev/null 2>&1 || true
  if [ "$CONTAINER_ENGINE" = "podman" ]; then
    podman unshare rm -rf "$STATE_DIR" >/dev/null 2>&1 || rm -rf "$STATE_DIR" 2>/dev/null || true
  else
    rm -rf "$STATE_DIR" 2>/dev/null || true
  fi
}

trap cleanup EXIT

# Build image if needed
if ! "$CONTAINER_ENGINE" image inspect "$IMAGE_NAME" >/dev/null 2>&1; then
  echo_info "Building Docker image: $IMAGE_NAME"
  cd "$PROJECT_DIR"
  "$CONTAINER_ENGINE" build -t "$IMAGE_NAME" -f docker/Dockerfile .
fi

# Clean up any existing container
cleanup

# ---------------------------------------------------------------------------
# Phase 1: Start container and create test entry
# ---------------------------------------------------------------------------
echo_info "Phase 1: Starting container and adding test entry..."
mkdir -p "$STATE_DIR/data" "$STATE_DIR/slapd.d" "$STATE_DIR/config" "$STATE_DIR/certs"

"$CONTAINER_ENGINE" run -d \
  --name "$CONTAINER_NAME" \
  -e LDAP_ROOT_PASSWORD="$LDAP_ADMIN_PASSWORD" \
  -e LDAPPY_API_ENABLED=false \
  -v "$STATE_DIR/data:/var/lib/ldap:Z" \
  -v "$STATE_DIR/slapd.d:/etc/ldap/slapd.d:Z" \
  -v "$STATE_DIR/config:/etc/ldappy:Z" \
  -v "$STATE_DIR/certs:/etc/ssl/ldap:Z" \
  "$IMAGE_NAME" >/dev/null

# Wait for LDAP to become ready and accept the configured admin credentials.
echo_info "Waiting for LDAP admin bind to be ready..."
for i in {1..60}; do
  if "$CONTAINER_ENGINE" exec "$CONTAINER_NAME" \
    ldapwhoami -x -H ldap://127.0.0.1:389 \
      -D "$LDAP_ADMIN_DN" \
      -w "$LDAP_ADMIN_PASSWORD" >/dev/null 2>&1; then
    echo_success "LDAP admin bind is ready"
    break
  fi
  if [ $i -eq 60 ]; then
    echo_error "LDAP admin bind failed after 60 seconds"
    exit 1
  fi
  sleep 1
done

# Add test entry
echo_info "Adding test entry: $TEST_DN"
"$CONTAINER_ENGINE" exec -i "$CONTAINER_NAME" ldapadd -x \
  -H ldap://127.0.0.1:389 \
  -D "$LDAP_ADMIN_DN" \
  -w "$LDAP_ADMIN_PASSWORD" \
  <<EOF
dn: $TEST_DN
objectClass: device
cn: persistence-test
$TEST_ATTR: $TEST_VALUE
EOF

# Verify entry exists
echo_info "Verifying entry was created..."
if "$CONTAINER_ENGINE" exec "$CONTAINER_NAME" ldapsearch -x \
  -H ldap://127.0.0.1:389 \
  -D "$LDAP_ADMIN_DN" \
  -w "$LDAP_ADMIN_PASSWORD" \
  -b "$TEST_DN" \
  "($TEST_ATTR=$TEST_VALUE)" >/dev/null 2>&1; then
  echo_success "Entry created and found: $TEST_DN"
else
  echo_error "Failed to create entry"
  exit 1
fi

# Record the entry
echo_info "Exporting initial state..."
"$CONTAINER_ENGINE" exec "$CONTAINER_NAME" ldapsearch -x \
  -H ldap://127.0.0.1:389 \
  -D "$LDAP_ADMIN_DN" \
  -w "$LDAP_ADMIN_PASSWORD" \
  -b "$TEST_DN" > /tmp/ldap-before-restart.ldif

# ---------------------------------------------------------------------------
# Phase 2: Restart container
# ---------------------------------------------------------------------------
echo_info "Phase 2: Restarting container..."
"$CONTAINER_ENGINE" restart "$CONTAINER_NAME" >/dev/null

# Wait for LDAP to become ready after restart
echo_info "Waiting for LDAP admin bind after restart..."
for i in {1..60}; do
  if "$CONTAINER_ENGINE" exec "$CONTAINER_NAME" \
    ldapwhoami -x -H ldap://127.0.0.1:389 \
      -D "$LDAP_ADMIN_DN" \
      -w "$LDAP_ADMIN_PASSWORD" >/dev/null 2>&1; then
    echo_success "LDAP admin bind is ready after restart"
    break
  fi
  if [ $i -eq 60 ]; then
    echo_error "LDAP admin bind failed after restart"
    exit 1
  fi
  sleep 1
done

# ---------------------------------------------------------------------------
# Phase 3: Verify entry still exists
# ---------------------------------------------------------------------------
echo_info "Phase 3: Verifying entry persisted after restart..."

if "$CONTAINER_ENGINE" exec "$CONTAINER_NAME" ldapsearch -x \
  -H ldap://127.0.0.1:389 \
  -D "$LDAP_ADMIN_DN" \
  -w "$LDAP_ADMIN_PASSWORD" \
  -b "$TEST_DN" \
  "($TEST_ATTR=$TEST_VALUE)" >/dev/null 2>&1; then
  echo_success "Entry persisted after restart: $TEST_DN"
else
  echo_error "Entry was lost after restart!"
  exit 1
fi

# Export the state after restart
echo_info "Exporting state after restart..."
"$CONTAINER_ENGINE" exec "$CONTAINER_NAME" ldapsearch -x \
  -H ldap://127.0.0.1:389 \
  -D "$LDAP_ADMIN_DN" \
  -w "$LDAP_ADMIN_PASSWORD" \
  -b "$TEST_DN" > /tmp/ldap-after-restart.ldif

# Compare
if diff -q /tmp/ldap-before-restart.ldif /tmp/ldap-after-restart.ldif >/dev/null 2>&1; then
  echo_success "Entry state is identical before and after restart"
else
  echo_info "Entry state differs (this may be expected due to timestamps)"
  diff /tmp/ldap-before-restart.ldif /tmp/ldap-after-restart.ldif || true
fi

# ---------------------------------------------------------------------------
# Final Summary
# ---------------------------------------------------------------------------
echo ""
echo_success "======================================"
echo_success "Persistence Test PASSED"
echo_success "======================================"
echo_success "- Entry added and verified"
echo_success "- Container restarted successfully"
echo_success "- Entry survived restart"
echo ""
