#!/bin/bash
set -euo pipefail

# ---------------------------------------------------------------------------
# Configurable Environment Variables
# ---------------------------------------------------------------------------
LDAP_DATA_DIR="${LDAP_DATA_DIR:-/var/lib/ldap}"
LDAP_CONFIG_DIR="${LDAP_CONFIG_DIR:-/etc/ldap/slapd.d}"
LDAP_LOG_DIR="${LDAP_LOG_DIR:-/var/log/ldap}"
LDAPPY_DIR="${LDAPPY_DIR:-/etc/ldappy}"
LDAP_RUN_DIR="${LDAP_RUN_DIR:-/run/slapd}"
LDAP_USER="${LDAP_USER:-openldap}"
LDAP_GROUP="${LDAP_GROUP:-openldap}"
LDAP_PORT="${LDAP_PORT:-389}"
LDAPS_PORT="${LDAPS_PORT:-636}"
LDAP_DEBUG_LEVEL="${LDAP_DEBUG_LEVEL:-0}"

LDAP_CERT_DIR="${LDAP_CERT_DIR:-/etc/ssl/ldap}"
LDAP_CERT_FILE="${LDAP_CERT_FILE:-$LDAP_CERT_DIR/server.crt}"
LDAP_KEY_FILE="${LDAP_KEY_FILE:-$LDAP_CERT_DIR/server.key}"
LDAPPY_INIT_MARKER="${LDAPPY_INIT_MARKER:-$LDAP_DATA_DIR/.ldappy-initialized}"
LDAPPY_FORCE_INIT="${LDAPPY_FORCE_INIT:-false}"
LDAPPY_REPAIR_OWNERSHIP="${LDAPPY_REPAIR_OWNERSHIP:-false}"

echo "[ldappy-entrypoint] 🚀 Starting OpenLDAP initialization..."

# ---------------------------------------------------------------------------
# LDAP User/Group Handling
# ---------------------------------------------------------------------------
# Check if the group exists; if not, create it
if ! getent group "$LDAP_GROUP" > /dev/null 2>&1; then
  echo "[ldappy-entrypoint] Creating group '$LDAP_GROUP'..."
  groupadd --system "$LDAP_GROUP"
fi

# Check if the user exists; if not, create it
if ! id "$LDAP_USER" > /dev/null 2>&1; then
  echo "[ldappy-entrypoint] Creating user '$LDAP_USER'..."
  useradd --system --no-create-home --shell /usr/sbin/nologin \
    --gid "$LDAP_GROUP" "$LDAP_USER"
fi

echo "[ldappy-entrypoint] Using LDAP user/group: $LDAP_USER:$LDAP_GROUP"

# ---------------------------------------------------------------------------
# Ensure directories exist and ownerships are correct
# ---------------------------------------------------------------------------
mkdir -p "$LDAP_DATA_DIR" "$LDAP_CONFIG_DIR" "$LDAP_LOG_DIR" "$LDAPPY_DIR" "$LDAP_CERT_DIR" "$LDAP_RUN_DIR"
chown "$LDAP_USER:$LDAP_GROUP" "$LDAP_DATA_DIR" "$LDAP_CONFIG_DIR" "$LDAP_LOG_DIR" "$LDAPPY_DIR" "$LDAP_CERT_DIR" "$LDAP_RUN_DIR"

repair_ownership() {
  echo "[ldappy-entrypoint] Repairing LDAP ownership..."
  chown -R "$LDAP_USER:$LDAP_GROUP" "$LDAP_DATA_DIR" "$LDAP_CONFIG_DIR" "$LDAP_LOG_DIR" "$LDAPPY_DIR" "$LDAP_CERT_DIR" "$LDAP_RUN_DIR"
}

stop_temp_slapd() {
  if [ -n "${TEMP_SLAPD_PID:-}" ] && kill -0 "$TEMP_SLAPD_PID" >/dev/null 2>&1; then
    echo "[ldappy-entrypoint] Stopping temporary slapd (pid=$TEMP_SLAPD_PID)..."
    kill -TERM "$TEMP_SLAPD_PID" >/dev/null 2>&1 || true
    wait "$TEMP_SLAPD_PID" >/dev/null 2>&1 || true
  fi
}

startup_mode="normal restart"
run_init=false

if [ "$LDAPPY_FORCE_INIT" = "true" ]; then
  startup_mode="forced reinit"
  run_init=true
elif [ ! -f "$LDAPPY_INIT_MARKER" ]; then
  if [ -z "$(find "$LDAP_DATA_DIR" -mindepth 1 ! -name '.ldappy-initialized' -print -quit 2>/dev/null)" ]; then
    startup_mode="first boot"
    run_init=true
  else
    startup_mode="config-only repair"
    echo "[ldappy-entrypoint] Existing LDAP data found without marker; preserving data and repairing runtime config only."
  fi
fi

echo "[ldappy-entrypoint] Startup mode: $startup_mode"

if [ "$startup_mode" = "first boot" ] || [ "$startup_mode" = "forced reinit" ] || [ "$LDAPPY_REPAIR_OWNERSHIP" = "true" ]; then
  repair_ownership
fi

# ---------------------------------------------------------------------------
# Generate self-signed certs if missing (for LDAPS)
# ---------------------------------------------------------------------------
if [ ! -f "$LDAP_CERT_FILE" ] || [ ! -f "$LDAP_KEY_FILE" ]; then
  echo "[ldappy-entrypoint] Generating self-signed TLS certificate for LDAPS..."
  openssl req -x509 -nodes -newkey rsa:2048 \
    -keyout "$LDAP_KEY_FILE" \
    -out "$LDAP_CERT_FILE" \
    -subj "/CN=localhost" \
    -days 365
  chmod 600 "$LDAP_KEY_FILE"
  chown "$LDAP_USER:$LDAP_GROUP" "$LDAP_CERT_FILE" "$LDAP_KEY_FILE"
fi

if [ "$run_init" = "true" ]; then
  # ---------------------------------------------------------------------------
  # Start slapd temporarily for ldappy init
  # ---------------------------------------------------------------------------
  echo "[ldappy-entrypoint] Starting temporary slapd..."
  /usr/sbin/slapd -h "ldap://127.0.0.1:$LDAP_PORT ldapi:///" \
    -u "$LDAP_USER" -g "$LDAP_GROUP" -d 0 &
  TEMP_SLAPD_PID=$!
  trap 'stop_temp_slapd' EXIT

  # ---------------------------------------------------------------------------
  # Wait for slapd readiness
  # ---------------------------------------------------------------------------
  tries=0
  until ldapwhoami -x -H "ldap://127.0.0.1:$LDAP_PORT" >/dev/null 2>&1; do
    tries=$((tries+1))
    if [ "$tries" -gt 15 ]; then
      echo "[ldappy-entrypoint] ❌ slapd failed to start for initialization." >&2
      stop_temp_slapd
      exit 1
    fi
    echo "[ldappy-entrypoint] Waiting for slapd to become ready ($tries/15)..."
    sleep 1
  done
  echo "[ldappy-entrypoint] ✅ slapd is ready."

  # ---------------------------------------------------------------------------
  # Run ldappy initialization
  # ---------------------------------------------------------------------------
  init_args=(--force)

  if ! /usr/local/bin/ldappy init "${init_args[@]}"; then
    echo "[ldappy-entrypoint] ❌ ldappy initialization failed!" >&2
    stop_temp_slapd
    exit 1
  fi

  stop_temp_slapd
  trap - EXIT
  touch "$LDAPPY_INIT_MARKER"
  chown "$LDAP_USER:$LDAP_GROUP" "$LDAPPY_INIT_MARKER"
  repair_ownership
else
  echo "[ldappy-entrypoint] Skipping LDAP initialization; existing state is preserved."
fi

# ---------------------------------------------------------------------------
# Render dynamic Supervisor configuration
# ---------------------------------------------------------------------------
SUPERVISOR_TEMPLATE="/opt/supervisor/supervisord.template"
SUPERVISOR_CONF="/etc/supervisor/conf.d/supervisord.conf"

# If config already exists, skip generation and continue
if [ -f "$SUPERVISOR_CONF" ]; then
  echo "[ldappy-entrypoint] Supervisor config already exists, skipping generation."
else
  # If config does NOT exist, check for template and generate
  if [ -f "$SUPERVISOR_TEMPLATE" ]; then
    echo "[ldappy-entrypoint] Generating Supervisor config for user '$LDAP_USER'..."
    sed "s|__LDAP_USER__|$LDAP_USER|g" "$SUPERVISOR_TEMPLATE" > "$SUPERVISOR_CONF"
  else
    echo "[ldappy-entrypoint] ⚠️ Supervisor config template not found: $SUPERVISOR_TEMPLATE"
  fi
fi

# ---------------------------------------------------------------------------
# Trap for clean shutdown (Docker stop)
# ---------------------------------------------------------------------------
trap 'echo "[ldappy-entrypoint] 🔻 Shutting down services..."; exit 0' SIGTERM SIGINT

# ---------------------------------------------------------------------------
# Tail logs in background so docker logs shows live output
# ---------------------------------------------------------------------------
touch "$LDAP_LOG_DIR/slapd.log"
chown "$LDAP_USER:$LDAP_GROUP" "$LDAP_LOG_DIR/slapd.log"
tail -F "$LDAP_LOG_DIR/slapd.log" &
TAIL_PID=$!

# ---------------------------------------------------------------------------
# Final foreground start (Docker PID 1)
# ---------------------------------------------------------------------------
echo "[ldappy-entrypoint] 🚀 Starting production slapd..."
# Drop to openldap user for Supervisor
# if [ "$(id -u)" = 0 ]; then
#   exec gosu "$LDAP_USER" /usr/bin/supervisord -c /etc/supervisor/conf.d/supervisord.conf
# else
#   exec /usr/bin/supervisord -c /etc/supervisor/conf.d/supervisord.conf
# fi

exec /usr/bin/supervisord -c /etc/supervisor/conf.d/supervisord.conf
