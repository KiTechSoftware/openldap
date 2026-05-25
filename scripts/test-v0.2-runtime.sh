#!/bin/bash
# ---------------------------------------------------------------------------
# v0.2 Runtime Test
# Verifies hardened single-node runtime behavior:
#   - image metadata
#   - non-root slapd
#   - generated TLS in cn=config
#   - LDAPS and StartTLS
#   - basic and authenticated healthchecks
#   - mounted certificate/key/CA support
#   - logs visible via container logs
# ---------------------------------------------------------------------------
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

CONTAINER_ENGINE="${CONTAINER_ENGINE:-docker}"
IMAGE_NAME="${IMAGE_NAME:-ldappy:v0.2.0-rc}"
EXPECTED_IMAGE_VERSION="${EXPECTED_IMAGE_VERSION:-0.2.0}"
EXPECTED_IMAGE_SOURCE="${EXPECTED_IMAGE_SOURCE:-https://github.com/kitechsoftware/openldap}"
CONTAINER_NAME="${CONTAINER_NAME:-ldappy-v02-test}"
MOUNTED_CONTAINER_NAME="${MOUNTED_CONTAINER_NAME:-ldappy-v02-mounted-test}"
FILE_SECRET_CONTAINER_NAME="${FILE_SECRET_CONTAINER_NAME:-ldappy-v02-file-secret-test}"
LDAP_BASE_DN="${LDAP_BASE_DN:-dc=example,dc=com}"
LDAP_ADMIN_DN="${LDAP_ADMIN_DN:-cn=admin,${LDAP_BASE_DN}}"
LDAP_ADMIN_PASSWORD="${LDAP_ADMIN_PASSWORD:-admin123}"
STATE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ldappy-v02.XXXXXX")"
MOUNTED_STATE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ldappy-v02-mounted.XXXXXX")"
FILE_SECRET_STATE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ldappy-v02-file-secret.XXXXXX")"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

info() {
  echo -e "${YELLOW}[v0.2-test]${NC} $*"
}

success() {
  echo -e "${GREEN}[v0.2-test]${NC} ✅ $*"
}

fail() {
  echo -e "${RED}[v0.2-test]${NC} ❌ $*" >&2
}

cleanup_dir() {
  dir="$1"
  if [ "$CONTAINER_ENGINE" = "podman" ]; then
    podman unshare rm -rf "$dir" >/dev/null 2>&1 || rm -rf "$dir" 2>/dev/null || true
  else
    rm -rf "$dir" 2>/dev/null || true
  fi
}

cleanup() {
  "$CONTAINER_ENGINE" rm -f "$CONTAINER_NAME" "$MOUNTED_CONTAINER_NAME" "$FILE_SECRET_CONTAINER_NAME" \
    ldappy-v02-secret-conflict ldappy-v02-secret-missing ldappy-v02-secret-empty >/dev/null 2>&1 || true
  cleanup_dir "$STATE_DIR"
  cleanup_dir "$MOUNTED_STATE_DIR"
  cleanup_dir "$FILE_SECRET_STATE_DIR"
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
  dir="$1"
  mkdir -p "$dir/data" "$dir/slapd.d" "$dir/config" "$dir/certs" "$dir/logs" "$dir/secrets"
}

wait_for_bind() {
  name="$1"
  for i in {1..60}; do
    if "$CONTAINER_ENGINE" exec "$name" \
      ldapwhoami -x -H ldap://127.0.0.1:389 \
        -D "$LDAP_ADMIN_DN" \
        -w "$LDAP_ADMIN_PASSWORD" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

wait_for_tls_config() {
  name="$1"
  for i in {1..60}; do
    if "$CONTAINER_ENGINE" exec "$name" ldapsearch -Y EXTERNAL -H ldapi:/// -b cn=config -LLL \
      olcTLSCertificateFile olcTLSCertificateKeyFile olcTLSProtocolMin olcTLSCipherSuite 2>/dev/null | grep 'olcTLSProtocolMin: 3.3' >/dev/null; then
      return 0
    fi
    sleep 1
  done
  return 1
}

wait_for_file_secret_healthcheck() {
  name="$1"
  for i in {1..60}; do
    if "$CONTAINER_ENGINE" exec -e LDAP_ADMIN_PASSWORD_FILE=/run/secrets/openldap-admin-password \
      "$name" /usr/local/bin/healthcheck.sh auth >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

run_container() {
  name="$1"
  dir="$2"
  shift 2

  "$CONTAINER_ENGINE" run -d \
    --name "$name" \
    -e LDAP_ADMIN_PASSWORD="$LDAP_ADMIN_PASSWORD" \
    -e LDAPPY_API_ENABLED=false \
    "$@" \
    -v "$dir/data:/var/lib/ldap:Z" \
    -v "$dir/slapd.d:/etc/ldap/slapd.d:Z" \
    -v "$dir/config:/etc/ldappy:Z" \
    -v "$dir/certs:/etc/ssl/ldap:Z" \
    -v "$dir/logs:/var/log/ldap:Z" \
    -v "$dir/secrets:/run/secrets:ro,Z" \
    "$IMAGE_NAME" >/dev/null
}

run_container_with_file_secret() {
  name="$1"
  dir="$2"

  "$CONTAINER_ENGINE" run -d \
    --name "$name" \
    -e LDAP_ADMIN_PASSWORD_FILE=/run/secrets/openldap-admin-password \
    -e LDAPPY_API_ENABLED=false \
    -v "$dir/data:/var/lib/ldap:Z" \
    -v "$dir/slapd.d:/etc/ldap/slapd.d:Z" \
    -v "$dir/config:/etc/ldappy:Z" \
    -v "$dir/certs:/etc/ssl/ldap:Z" \
    -v "$dir/logs:/var/log/ldap:Z" \
    -v "$dir/secrets:/run/secrets:ro,Z" \
    "$IMAGE_NAME" >/dev/null
}

assert_startup_fails() {
  name="$1"
  expected="$2"
  shift 2

  "$CONTAINER_ENGINE" rm -f "$name" >/dev/null 2>&1 || true
  if "$CONTAINER_ENGINE" run --name "$name" "$@" "$IMAGE_NAME" >/tmp/"$name".out 2>&1; then
    fail "$name started successfully but should have failed"
    return 1
  fi
  grep "$expected" /tmp/"$name".out >/dev/null
}

assert_image_metadata() {
  labels="$("$CONTAINER_ENGINE" image inspect "$IMAGE_NAME" --format '{{ json .Config.Labels }}')"
  case "$labels" in
    *'"org.opencontainers.image.version":"'"$EXPECTED_IMAGE_VERSION"'"'*|*'"org.opencontainers.image.version": "'"$EXPECTED_IMAGE_VERSION"'"'*) ;;
    *) fail "image version label is not $EXPECTED_IMAGE_VERSION"; return 1 ;;
  esac
  case "$labels" in
    *'"org.opencontainers.image.source":"'"$EXPECTED_IMAGE_SOURCE"'"'*|*'"org.opencontainers.image.source": "'"$EXPECTED_IMAGE_SOURCE"'"'*) ;;
    *) fail "image source label does not point to $EXPECTED_IMAGE_SOURCE"; return 1 ;;
  esac
}

assert_generated_runtime() {
  name="$1"

  for tool in ldapadd ldapmodify ldapsearch ldappasswd slappasswd; do
    "$CONTAINER_ENGINE" exec "$name" sh -lc "command -v $tool" >/dev/null
  done
  "$CONTAINER_ENGINE" exec "$name" ps -eo user,comm,args | grep -E '^openldap +slapd ' >/dev/null
  "$CONTAINER_ENGINE" exec "$name" stat -c '%U:%G %a %n' /etc/ssl/ldap/server.key | grep 'openldap:openldap 600' >/dev/null
  wait_for_tls_config "$name"
  for schema in core cosine inetorgperson nis; do
    "$CONTAINER_ENGINE" exec "$name" ldapsearch -Q -Y EXTERNAL -H ldapi:/// -b cn=schema,cn=config -LLL \
      "(cn=*$schema*)" dn | grep '^dn:' >/dev/null
  done
  "$CONTAINER_ENGINE" exec "$name" ldapsearch -Y EXTERNAL -H ldapi:/// -b cn=schema,cn=config -LLL \
    '(olcObjectClasses=*ldapPublicKey*)' olcObjectClasses | grep 'ldapPublicKey' >/dev/null
  for overlay in memberof refint ppolicy; do
    "$CONTAINER_ENGINE" exec "$name" ldapsearch -Q -Y EXTERNAL -H ldapi:/// -b 'olcDatabase={1}mdb,cn=config' -LLL \
      "(olcOverlay=$overlay)" dn | grep '^dn:' >/dev/null
  done

  "$CONTAINER_ENGINE" exec "$name" /usr/local/bin/healthcheck.sh basic >/dev/null
  "$CONTAINER_ENGINE" exec -e LDAP_ADMIN_PASSWORD="$LDAP_ADMIN_PASSWORD" "$name" /usr/local/bin/healthcheck.sh auth >/dev/null
  printf '%s\n' "$LDAP_ADMIN_PASSWORD" > "$STATE_DIR/secrets/ldap_admin_password"
  "$CONTAINER_ENGINE" exec -e LDAP_ADMIN_PASSWORD= -e LDAP_ADMIN_PASSWORD_FILE=/run/secrets/ldap_admin_password \
    "$name" /usr/local/bin/healthcheck.sh auth >/dev/null

  "$CONTAINER_ENGINE" exec -e LDAPTLS_REQCERT=never "$name" \
    ldapsearch -x -H ldaps://127.0.0.1:636 -s base -b "" namingContexts >/dev/null
  "$CONTAINER_ENGINE" exec -e LDAPTLS_REQCERT=never "$name" \
    ldapsearch -x -ZZ -H ldap://127.0.0.1:389 -s base -b "" namingContexts >/dev/null

  "$CONTAINER_ENGINE" logs "$name" | grep 'TLS configured successfully' >/dev/null
}

assert_schema_repair_after_restart() {
  name="$1"

  "$CONTAINER_ENGINE" exec "$name" ldapdelete -Q -Y EXTERNAL -H ldapi:/// \
    'cn=openssh-lpk,cn=schema,cn=config' >/dev/null 2>&1 || true

  if "$CONTAINER_ENGINE" exec "$name" ldapsearch -Q -Y EXTERNAL -H ldapi:/// -b cn=schema,cn=config -LLL \
    '(olcObjectClasses=*ldapPublicKey*)' dn | grep '^dn:' >/dev/null; then
    fail "ldapPublicKey schema should be absent after manual delete"
    return 1
  fi

  "$CONTAINER_ENGINE" restart "$name" >/dev/null
  wait_for_bind "$name" || {
    fail "container did not recover after restart"
    return 1
  }

  "$CONTAINER_ENGINE" exec "$name" ldapsearch -Q -Y EXTERNAL -H ldapi:/// -b cn=schema,cn=config -LLL \
    '(olcObjectClasses=*ldapPublicKey*)' dn | grep '^dn:' >/dev/null
}

assert_mounted_tls() {
  dir="$1"
  name="$2"

  openssl req -x509 -nodes -newkey rsa:2048 \
    -keyout "$dir/certs/server.key" \
    -out "$dir/certs/server.crt" \
    -subj "/CN=localhost" \
    -days 365 >/dev/null 2>&1
  cp "$dir/certs/server.crt" "$dir/certs/ca.crt"

  run_container "$name" "$dir" -e LDAP_CA_FILE=/etc/ssl/ldap/ca.crt
  wait_for_bind "$name" || {
    fail "mounted TLS container did not accept admin bind"
    return 1
  }
  wait_for_tls_config "$name" || {
    fail "mounted TLS container did not expose TLS config over ldapi"
    return 1
  }

  "$CONTAINER_ENGINE" exec "$name" ldapsearch -Y EXTERNAL -H ldapi:/// -b cn=config -LLL \
    olcTLSCACertificateFile olcTLSCertificateFile olcTLSCertificateKeyFile | grep 'olcTLSCACertificateFile: /etc/ssl/ldap/ca.crt' >/dev/null
  "$CONTAINER_ENGINE" exec -e LDAPTLS_REQCERT=never "$name" \
    ldapsearch -x -H ldaps://127.0.0.1:636 -s base -b "" namingContexts >/dev/null
  "$CONTAINER_ENGINE" exec -e LDAPTLS_REQCERT=never "$name" \
    ldapsearch -x -ZZ -H ldap://127.0.0.1:389 -s base -b "" namingContexts >/dev/null
}

ensure_image
assert_image_metadata

cleanup
prepare_state "$STATE_DIR"
prepare_state "$MOUNTED_STATE_DIR"
prepare_state "$FILE_SECRET_STATE_DIR"

info "Starting generated-TLS runtime check with direct LDAP_ADMIN_PASSWORD"
run_container "$CONTAINER_NAME" "$STATE_DIR"
wait_for_bind "$CONTAINER_NAME" || {
  fail "generated TLS container did not accept admin bind"
  exit 1
}
assert_generated_runtime "$CONTAINER_NAME"
assert_schema_repair_after_restart "$CONTAINER_NAME"
success "Generated TLS, healthchecks, non-root slapd, schema auto-repair, and logs verified"

info "Starting fresh runtime check with LDAP_ADMIN_PASSWORD_FILE"
printf '%s\n' "$LDAP_ADMIN_PASSWORD" > "$FILE_SECRET_STATE_DIR/secrets/openldap-admin-password"
run_container_with_file_secret "$FILE_SECRET_CONTAINER_NAME" "$FILE_SECRET_STATE_DIR"
wait_for_bind "$FILE_SECRET_CONTAINER_NAME" || {
  fail "file-secret container did not accept admin bind"
  exit 1
}
wait_for_file_secret_healthcheck "$FILE_SECRET_CONTAINER_NAME"
success "LDAP_ADMIN_PASSWORD_FILE initializes LDAP and supports auth healthcheck"

info "Checking secret conflict and invalid file failures"
assert_startup_fails ldappy-v02-secret-conflict 'both LDAP_ADMIN_PASSWORD and LDAP_ADMIN_PASSWORD_FILE are set' \
  -e LDAP_ADMIN_PASSWORD="$LDAP_ADMIN_PASSWORD" \
  -e LDAP_ADMIN_PASSWORD_FILE=/tmp/admin-pass
assert_startup_fails ldappy-v02-secret-missing 'LDAP_ADMIN_PASSWORD_FILE points to unreadable file' \
  -e LDAP_ADMIN_PASSWORD_FILE=/no/such/file
touch "$FILE_SECRET_STATE_DIR/secrets/empty"
assert_startup_fails ldappy-v02-secret-empty 'LDAP_ADMIN_PASSWORD_FILE points to an empty secret file' \
  -e LDAP_ADMIN_PASSWORD_FILE=/run/secrets/empty \
  -v "$FILE_SECRET_STATE_DIR/secrets:/run/secrets:ro,Z"
success "Secret conflict, missing file, and empty file failures verified"

info "Starting mounted-TLS runtime check"
assert_mounted_tls "$MOUNTED_STATE_DIR" "$MOUNTED_CONTAINER_NAME"
success "Mounted cert/key/CA, LDAPS, and StartTLS verified"

success "v0.2 runtime test PASSED"
