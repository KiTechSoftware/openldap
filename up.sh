#!/usr/bin/env bash
set -euo pipefail

# Build and run with Podman (single-container replacement for compose)
# Usage: ./up.sh    # optionally export variables or provide a .env file

cd "$(dirname "$0")"

IMAGE_NAME="${IMAGE_NAME:-kitechsoftware/openldap:podman}"
CONTAINER_NAME="${CONTAINER_NAME:-ldappy}"
ENV_FILE=".env"

echo "Building image ${IMAGE_NAME}..."
podman build -t "$IMAGE_NAME" -f Dockerfile .

echo "Removing any existing container named $CONTAINER_NAME..."
if podman container exists "$CONTAINER_NAME"; then
  podman rm -f "$CONTAINER_NAME"
fi

# Use --env-file if present, otherwise pass env vars (defaults to empty if unset)
ENV_ARGS=""
if [ -f "$ENV_FILE" ]; then
  ENV_ARGS="--env-file $ENV_FILE"
fi

echo "Starting container $CONTAINER_NAME..."
podman run -d \
  --name "$CONTAINER_NAME" \
  $ENV_ARGS \
  -e TZ="${TZ:-UTC}" \
  -e LDAP_ORGANISATION="${LDAP_ORGANISATION:-}" \
  -e LDAP_DOMAIN="${LDAP_DOMAIN:-}" \
  -e LDAP_BASE_DN="${LDAP_BASE_DN:-}" \
  -e LDAP_ROOT_USER="${LDAP_ROOT_USER:-}" \
  -e LDAP_ROOT_PASSWORD="${LDAP_ROOT_PASSWORD:-}" \
  -e LDAP_USER="${LDAP_USER:-}" \
  -e LDAP_GROUP="${LDAP_GROUP:-}" \
  -e LDAP_LOG_LEVEL="${LDAP_LOG_LEVEL:-}" \
  -e LDAP_ENABLE_SSL="${LDAP_ENABLE_SSL:-}" \
  -e LDAP_DISABLE_NON_SSL="${LDAP_DISABLE_NON_SSL:-}" \
  -e LDAP_SSL_CRT_FILENAME="${LDAP_SSL_CRT_FILENAME:-}" \
  -e LDAP_SSL_KEY_FILENAME="${LDAP_SSL_KEY_FILENAME:-}" \
  -e LDAP_SSL_CA_CRT_FILENAME="${LDAP_SSL_CA_CRT_FILENAME:-}" \
  -e LDAP_SSL_VERIFY_CLIENT="${LDAP_SSL_VERIFY_CLIENT:-}" \
  -v ./ldappy/config:/etc/ldappy:Z \
  -v ./ldappy/logs:/var/log/ldappy:Z \
  -v ./ldappy/data:/var/lib/ldap:Z \
  -v ./ldappy/ldif:/ldif:Z \
  -v ./ldappy/supervisor:/etc/supervisor/conf.d/:Z \
  -p 8080:5081 \
  -p 389:389 \
  --restart=unless-stopped \
  "$IMAGE_NAME"

echo "Started. Container status:"
podman ps --filter "name=$CONTAINER_NAME" --format "{{.Names}} {{.Status}}"
