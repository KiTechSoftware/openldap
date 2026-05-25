#!/bin/bash
# ---------------------------------------------------------------------------
# Enhanced LDAP Healthcheck
# Provides multiple levels of healthchecks for LDAP readiness
# Usage:
#   healthcheck.sh          - basic check (anonymous)
#   healthcheck.sh auth     - authenticated check (requires LDAP_ADMIN_DN, LDAP_ADMIN_PASSWORD)
# ---------------------------------------------------------------------------
set -euo pipefail

set +x 2>/dev/null || true

SECRET_ENV_LIB="/usr/local/lib/secret-env.sh"
if [ ! -f "$SECRET_ENV_LIB" ]; then
  SECRET_ENV_LIB="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/secret-env.sh"
fi
# shellcheck source=secret-env.sh
. "$SECRET_ENV_LIB"

# Configuration from environment with sensible defaults
LDAP_HOST="${LDAP_HOST:-127.0.0.1}"
LDAP_PORT="${LDAP_PORT:-389}"
LDAP_URI="${LDAP_URI:-ldap://${LDAP_HOST}:${LDAP_PORT}}"
LDAP_BASE_DN="${LDAP_BASE_DN:-dc=example,dc=com}"
LDAP_ADMIN_DN="${LDAP_ADMIN_DN:-cn=admin,${LDAP_BASE_DN}}"
export LDAP_ADMIN_PASSWORD="${LDAP_ADMIN_PASSWORD:-}"
resolve_file_secret LDAP_ADMIN_PASSWORD
HEALTHCHECK_MODE="${1:-basic}"
TIMEOUT="${HEALTHCHECK_TIMEOUT:-5}"

# Color codes (for debugging when run manually)
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Exit codes
SUCCESS=0
FAILURE=1

# Logging helper (only outputs in debug mode or if HEALTHCHECK_DEBUG is set)
debug_log() {
  if [ "${HEALTHCHECK_DEBUG:-}" = "true" ] || [ -n "${DEBUG:-}" ]; then
    echo -e "${YELLOW}[healthcheck]${NC} $*" >&2
  fi
}

error_log() {
  echo -e "${RED}[healthcheck]${NC} ❌ $*" >&2
}

success_log() {
  if [ "${HEALTHCHECK_DEBUG:-}" = "true" ]; then
    echo -e "${GREEN}[healthcheck]${NC} ✅ $*" >&2
  fi
}

# ---------------------------------------------------------------------------
# Basic Healthcheck (Anonymous)
# Checks if LDAP responds to anonymous base DSE query
# ---------------------------------------------------------------------------
healthcheck_basic() {
  debug_log "Running basic healthcheck (anonymous)"
  
  # Query the root DSE
  if ldapsearch -x \
    -H "$LDAP_URI" \
    -w "" \
    -s base \
    -b "" \
    "objectClass=*" >/dev/null 2>&1; then
    success_log "Basic healthcheck passed"
    return $SUCCESS
  else
    error_log "Anonymous LDAP query failed"
    return $FAILURE
  fi
}

# ---------------------------------------------------------------------------
# Authenticated Healthcheck
# Checks if LDAP responds to authenticated queries
# Verifies that the base DN exists and is accessible
# ---------------------------------------------------------------------------
healthcheck_auth() {
  debug_log "Running authenticated healthcheck"
  
  # Check if credentials are provided
  if [ -z "$LDAP_ADMIN_DN" ] || [ -z "$LDAP_ADMIN_PASSWORD" ]; then
    error_log "Authenticated healthcheck requires LDAP_ADMIN_DN and LDAP_ADMIN_PASSWORD"
    return $FAILURE
  fi
  
  # Verify we can bind with admin credentials
  if ldapwhoami \
    -x \
    -H "$LDAP_URI" \
    -D "$LDAP_ADMIN_DN" \
    -w "$LDAP_ADMIN_PASSWORD" >/dev/null 2>&1; then
    success_log "Admin bind successful"
  else
    error_log "Failed to bind with admin credentials"
    return $FAILURE
  fi
  
  # Verify the base DN exists
  if ldapsearch -x \
    -H "$LDAP_URI" \
    -D "$LDAP_ADMIN_DN" \
    -w "$LDAP_ADMIN_PASSWORD" \
    -b "$LDAP_BASE_DN" \
    -s base \
    "objectClass=*" >/dev/null 2>&1; then
    success_log "Base DN is accessible: $LDAP_BASE_DN"
    return $SUCCESS
  else
    error_log "Base DN is not accessible: $LDAP_BASE_DN"
    return $FAILURE
  fi
}

# ---------------------------------------------------------------------------
# Combined Healthcheck
# Runs both basic and authenticated checks
# ---------------------------------------------------------------------------
healthcheck_combined() {
  debug_log "Running combined healthcheck"
  
  healthcheck_basic || return $FAILURE
  
  if [ -n "$LDAP_ADMIN_PASSWORD" ]; then
    healthcheck_auth || return $FAILURE
  fi
  
  success_log "Combined healthcheck passed"
  return $SUCCESS
}

# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------
case "${HEALTHCHECK_MODE}" in
  basic)
    healthcheck_basic
    ;;
  auth)
    healthcheck_auth
    ;;
  combined)
    healthcheck_combined
    ;;
  *)
    error_log "Unknown healthcheck mode: $HEALTHCHECK_MODE"
    error_log "Valid modes: basic, auth, combined"
    exit $FAILURE
    ;;
esac

exit $?
