#!/usr/bin/env bash
set -euo pipefail

# Build and run the v1 ldappy container with Podman.
# Usage: ./up.sh    # optionally export variables or provide a .env file

cd "$(dirname "$0")"

IMAGE_NAME="${IMAGE_NAME:-docker.io/hlw1/openldap:v0.5.0}"
BUILD_IMAGE="${BUILD_IMAGE:-false}"
CONTAINER_NAME="${CONTAINER_NAME:-ldappy}"
ENV_FILE=".env"
STATE_DIR="${STATE_DIR:-./ldappy}"
SECRETS_DIR="$STATE_DIR/secrets"
LDAP_ADMIN_PASSWORD_FILE_HOST="$SECRETS_DIR/ldap_admin_password"
LDAPPY_API_TOKEN_FILE_HOST="$SECRETS_DIR/ldappy_api_token"
LDAP_CA_FILE_HOST="${LDAP_CA_FILE_HOST:-$STATE_DIR/certs/ca.crt}"
API_ENABLED="${LDAPPY_API_ENABLED:-true}"
API_PORT="${LDAPPY_API_PORT:-8080}"
LDAP_PORT_HOST="${LDAP_PORT_HOST:-1389}"
LDAPS_PORT_HOST="${LDAPS_PORT_HOST:-1636}"

if [ "$BUILD_IMAGE" = "true" ]; then
  echo "Building image ${IMAGE_NAME}..."
  podman build -t "$IMAGE_NAME" -f docker/Dockerfile .
else
  echo "Using image ${IMAGE_NAME} (set BUILD_IMAGE=true to build locally)."
fi

mkdir -p \
  "$STATE_DIR/config" \
  "$STATE_DIR/slapd.d" \
  "$STATE_DIR/data" \
  "$STATE_DIR/certs" \
  "$STATE_DIR/logs" \
  "$STATE_DIR/ldif" \
  "$STATE_DIR/schema.d" \
  "$STATE_DIR/bootstrap.ldif.d" \
  "$STATE_DIR/bootstrap-markers" \
  "$SECRETS_DIR"

if [ ! -f "$LDAP_ADMIN_PASSWORD_FILE_HOST" ]; then
  umask 077
  printf '%s\n' "${LDAP_ADMIN_PASSWORD:-$(openssl rand -base64 24)}" > "$LDAP_ADMIN_PASSWORD_FILE_HOST"
  echo "Generated LDAP admin password at $LDAP_ADMIN_PASSWORD_FILE_HOST"
fi
chmod 0600 "$LDAP_ADMIN_PASSWORD_FILE_HOST"

if [ ! -f "$LDAPPY_API_TOKEN_FILE_HOST" ]; then
  umask 077
  printf '%s\n' "${LDAPPY_API_TOKEN:-$(openssl rand -base64 32)}" > "$LDAPPY_API_TOKEN_FILE_HOST"
  echo "Generated ldappy API token at $LDAPPY_API_TOKEN_FILE_HOST"
fi
chmod 0600 "$LDAPPY_API_TOKEN_FILE_HOST"

echo "Removing any existing container named $CONTAINER_NAME..."
if podman container exists "$CONTAINER_NAME"; then
  podman rm -f "$CONTAINER_NAME"
fi

# Use --env-file if present, otherwise pass env vars (defaults to empty if unset)
ENV_ARGS=()
if [ -f "$ENV_FILE" ]; then
  ENV_ARGS=(--env-file "$ENV_FILE")
fi

TLS_CA_ARGS=()
if [ -f "$LDAP_CA_FILE_HOST" ]; then
  TLS_CA_ARGS=(-e LDAP_CA_FILE="/etc/ssl/ldap/$(basename "$LDAP_CA_FILE_HOST")")
  echo "Using CA certificate: $LDAP_CA_FILE_HOST"
fi

echo "Starting container $CONTAINER_NAME..."
podman run --detach \
  --name "$CONTAINER_NAME" \
  "${ENV_ARGS[@]}" \
  -e TZ="${TZ:-UTC}" \
  -e LDAP_ORGANIZATION="${LDAP_ORGANIZATION:-Example Org}" \
  -e LDAP_DOMAIN="${LDAP_DOMAIN:-example.com}" \
  -e LDAP_BASE_DN="${LDAP_BASE_DN:-dc=example,dc=com}" \
  -e LDAP_ROOT_USER="${LDAP_ROOT_USER:-admin}" \
  -e LDAP_ADMIN_PASSWORD_FILE="/run/secrets/ldap_admin_password" \
  -e LDAP_USER="${LDAP_USER:-openldap}" \
  -e LDAP_GROUP="${LDAP_GROUP:-openldap}" \
  -e LDAP_ENABLE_TLS="${LDAP_ENABLE_TLS:-true}" \
  -e LDAP_CERT_DIR="/etc/ssl/ldap" \
  "${TLS_CA_ARGS[@]}" \
  -e LDAPPY_SCHEMA_DIR="/etc/ldappy/schema.d" \
  -e LDAPPY_BOOTSTRAP_LDIF_DIR="/etc/ldappy/bootstrap.ldif.d" \
  -e LDAPPY_BOOTSTRAP_MARKER_DIR="/etc/ldappy/bootstrap.d" \
  -e LDAPPY_API_ENABLED="$API_ENABLED" \
  -e LDAPPY_API_HOST="${LDAPPY_API_HOST:-0.0.0.0}" \
  -e LDAPPY_API_PORT="8080" \
  -e LDAPPY_API_TOKEN_FILE="/run/secrets/ldappy_api_token" \
  -e LDAPPY_FORCE_INIT="${LDAPPY_FORCE_INIT:-false}" \
  -e LDAPPY_REPAIR_OWNERSHIP="${LDAPPY_REPAIR_OWNERSHIP:-false}" \
  -v "$STATE_DIR/config:/etc/ldappy:Z" \
  -v "$STATE_DIR/slapd.d:/etc/ldap/slapd.d:Z" \
  -v "$STATE_DIR/data:/var/lib/ldap:Z" \
  -v "$STATE_DIR/certs:/etc/ssl/ldap:Z" \
  -v "$STATE_DIR/logs:/var/log/ldappy:Z" \
  -v "$STATE_DIR/ldif:/ldif:Z" \
  -v "$STATE_DIR/schema.d:/etc/ldappy/schema.d:ro,Z" \
  -v "$STATE_DIR/bootstrap.ldif.d:/etc/ldappy/bootstrap.ldif.d:ro,Z" \
  -v "$STATE_DIR/bootstrap-markers:/etc/ldappy/bootstrap.d:Z" \
  -v "$SECRETS_DIR:/run/secrets:ro,Z" \
  -p "$API_PORT:8080" \
  -p "$LDAP_PORT_HOST:389" \
  -p "$LDAPS_PORT_HOST:636" \
  "$IMAGE_NAME"

echo "Started. Container status:"
podman ps --filter "name=$CONTAINER_NAME" --format "{{.Names}} {{.Status}}"
echo "API: http://127.0.0.1:$API_PORT/v1/ping"
echo "LDAP: ldap://127.0.0.1:$LDAP_PORT_HOST"
echo "LDAPS: ldaps://127.0.0.1:$LDAPS_PORT_HOST"
echo "API token file: $LDAPPY_API_TOKEN_FILE_HOST"
echo "LDAP admin password file: $LDAP_ADMIN_PASSWORD_FILE_HOST"
echo "Logs: podman logs -f $CONTAINER_NAME"
