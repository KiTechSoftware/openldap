#!/bin/bash
# ---------------------------------------------------------------------------
# TLS Configuration Script for OpenLDAP
# Generates and applies TLS configuration to slapd's cn=config
# Usage: configure-tls.sh <cert_file> <key_file> [ca_file]
# ---------------------------------------------------------------------------
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

set +x 2>/dev/null || true

SECRET_ENV_LIB="/usr/local/lib/secret-env.sh"
if [ ! -f "$SECRET_ENV_LIB" ]; then
  SECRET_ENV_LIB="$SCRIPT_DIR/secret-env.sh"
fi
# shellcheck source=secret-env.sh
. "$SECRET_ENV_LIB"

# Arguments
CERT_FILE="${1:-/etc/ssl/ldap/server.crt}"
KEY_FILE="${2:-/etc/ssl/ldap/server.key}"
CA_FILE="${3:-}"

# Configuration
LDAP_HOST="${LDAP_HOST:-127.0.0.1}"
LDAP_PORT="${LDAP_PORT:-389}"
LDAP_URI="ldap://${LDAP_HOST}:${LDAP_PORT}"
LDAP_BASE_DN="${LDAP_BASE_DN:-dc=example,dc=com}"
LDAP_ADMIN_DN="${LDAP_ADMIN_DN:-cn=admin,${LDAP_BASE_DN}}"
export LDAP_ADMIN_PASSWORD="${LDAP_ADMIN_PASSWORD:-}"
resolve_file_secret LDAP_ADMIN_PASSWORD

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

echo_info() {
  echo -e "${YELLOW}[configure-tls]${NC} $*"
}

echo_success() {
  echo -e "${GREEN}[configure-tls]${NC} ✅ $*"
}

echo_error() {
  echo -e "${RED}[configure-tls]${NC} ❌ $*"
}

# Validate certificate files exist
if [ ! -f "$CERT_FILE" ]; then
  echo_error "Certificate file not found: $CERT_FILE"
  exit 1
fi

if [ ! -f "$KEY_FILE" ]; then
  echo_error "Key file not found: $KEY_FILE"
  exit 1
fi

if [ -n "$CA_FILE" ] && [ ! -f "$CA_FILE" ]; then
  echo_error "CA certificate file not found: $CA_FILE"
  exit 1
fi

echo_info "Configuring TLS for slapd"
echo_info "Certificate: $CERT_FILE"
echo_info "Key: $KEY_FILE"
if [ -n "$CA_FILE" ]; then
  echo_info "CA Certificate: $CA_FILE"
fi

# ---------------------------------------------------------------------------
# Generate TLS Configuration LDIF
# ---------------------------------------------------------------------------
# This LDIF modifies the global cn=config to enable TLS
TLS_CONFIG_LDIF=$(cat <<'EOF'
dn: cn=config
changetype: modify
replace: olcTLSCertificateFile
olcTLSCertificateFile: __CERT_FILE__
-
replace: olcTLSCertificateKeyFile
olcTLSCertificateKeyFile: __KEY_FILE__
-
replace: olcTLSCipherSuite
olcTLSCipherSuite: HIGH:!aNULL
-
replace: olcTLSProtocolMin
olcTLSProtocolMin: 3.3
EOF
)

# Add CA certificate if provided
if [ -n "$CA_FILE" ]; then
  TLS_CONFIG_LDIF="$(printf '%s\n-\nreplace: olcTLSCACertificateFile\nolcTLSCACertificateFile: %s' "$TLS_CONFIG_LDIF" "$CA_FILE")"
fi

# Substitute paths
TLS_CONFIG_LDIF="${TLS_CONFIG_LDIF//__CERT_FILE__/$CERT_FILE}"
TLS_CONFIG_LDIF="${TLS_CONFIG_LDIF//__KEY_FILE__/$KEY_FILE}"

# Write to temporary file
TMP_LDIF=$(mktemp)
echo "$TLS_CONFIG_LDIF" > "$TMP_LDIF"
trap "rm -f $TMP_LDIF" EXIT

echo_info "Generated TLS configuration LDIF"

# ---------------------------------------------------------------------------
# Apply TLS Configuration
# ---------------------------------------------------------------------------
echo_info "Applying TLS configuration to slapd..."

if [ -z "$LDAP_ADMIN_PASSWORD" ]; then
  echo_info "Using local ldapi socket (no password required)"
  if ldapmodify -Y EXTERNAL -H "ldapi:///" -f "$TMP_LDIF" >/dev/null 2>&1; then
    echo_success "TLS configuration applied via ldapi"
  else
    echo_error "Failed to apply TLS configuration"
    cat "$TMP_LDIF"
    exit 1
  fi
else
  echo_info "Using remote LDAP connection"
  if ldapmodify -x \
    -H "$LDAP_URI" \
    -D "$LDAP_ADMIN_DN" \
    -w "$LDAP_ADMIN_PASSWORD" \
    -f "$TMP_LDIF" >/dev/null 2>&1; then
    echo_success "TLS configuration applied"
  else
    echo_error "Failed to apply TLS configuration"
    cat "$TMP_LDIF"
    exit 1
  fi
fi

echo_success "TLS configuration complete"
exit 0
