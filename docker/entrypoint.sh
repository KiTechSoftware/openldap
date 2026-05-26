#!/bin/bash
set -euo pipefail

set +x 2>/dev/null || true

SECRET_ENV_LIB="/usr/local/lib/secret-env.sh"
if [ ! -f "$SECRET_ENV_LIB" ]; then
  SECRET_ENV_LIB="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/scripts/secret-env.sh"
fi
# shellcheck source=../scripts/secret-env.sh
. "$SECRET_ENV_LIB"

# LDAP_ROOT_PASSWORD is the legacy name used by earlier releases. Normalize it
# into the canonical variable before any bootstrap logic reads credentials.
export LDAP_ADMIN_PASSWORD="${LDAP_ADMIN_PASSWORD:-${LDAP_ROOT_PASSWORD:-}}"
resolve_file_secret LDAP_ADMIN_PASSWORD
resolve_file_secret LDAPPY_API_TOKEN
resolve_file_secret LDAP_CONFIG_PASSWORD
resolve_file_secret LDAP_READONLY_USER_PASSWORD
export LDAP_ROOT_PASSWORD="$LDAP_ADMIN_PASSWORD"

: "${LDAP_ADMIN_PASSWORD:?LDAP_ADMIN_PASSWORD or LDAP_ADMIN_PASSWORD_FILE is required}"
if [ "${LDAPPY_API_ENABLED:-false}" = "true" ]; then
  : "${LDAPPY_API_TOKEN:?LDAPPY_API_TOKEN or LDAPPY_API_TOKEN_FILE is required when LDAPPY_API_ENABLED=true}"
fi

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
LDAP_DOMAIN="${LDAP_DOMAIN:-example.com}"
LDAP_ORGANIZATION="${LDAP_ORGANIZATION:-Example Org}"
LDAP_BASE_DN="${LDAP_BASE_DN:-dc=example,dc=com}"
LDAP_ROOT_USER="${LDAP_ROOT_USER:-admin}"

LDAP_CERT_DIR="${LDAP_CERT_DIR:-/etc/ssl/ldap}"
LDAP_CERT_FILE="${LDAP_CERT_FILE:-$LDAP_CERT_DIR/server.crt}"
LDAP_KEY_FILE="${LDAP_KEY_FILE:-$LDAP_CERT_DIR/server.key}"
LDAP_CA_FILE="${LDAP_CA_FILE:-${LDAP_TLS_CA_FILE:-}}"
LDAP_ENABLE_TLS="${LDAP_ENABLE_TLS:-true}"
LDAPPY_SCHEMA_DIR="${LDAPPY_SCHEMA_DIR:-}"
LDAPPY_BOOTSTRAP_LDIF_DIR="${LDAPPY_BOOTSTRAP_LDIF_DIR:-}"
LDAPPY_BOOTSTRAP_MARKER_DIR="${LDAPPY_BOOTSTRAP_MARKER_DIR:-$LDAPPY_DIR/bootstrap.d}"
LDAPPY_INIT_MARKER="${LDAPPY_INIT_MARKER:-$LDAP_DATA_DIR/.ldappy-initialized}"
LDAPPY_FORCE_INIT="${LDAPPY_FORCE_INIT:-false}"
LDAPPY_REPAIR_OWNERSHIP="${LDAPPY_REPAIR_OWNERSHIP:-false}"
LDAPPY_DEFAULT_CONFIG_DIR="${LDAPPY_DEFAULT_CONFIG_DIR:-/usr/share/ldappy/defaults/slapd.d}"
LDAPPY_DEFAULT_DATA_DIR="${LDAPPY_DEFAULT_DATA_DIR:-/usr/share/ldappy/defaults/ldap}"

export LDAP_DATA_DIR
export LDAP_CONFIG_DIR
export LDAP_LOG_DIR
export LDAPPY_DIR
export LDAP_RUN_DIR
export LDAP_USER
export LDAP_GROUP
export LDAP_PORT
export LDAPS_PORT
export LDAP_DEBUG_LEVEL
export LDAP_DOMAIN
export LDAP_ORGANIZATION
export LDAP_BASE_DN
export LDAP_ROOT_USER
export LDAP_ADMIN_PASSWORD
export LDAP_ROOT_PASSWORD
export LDAP_CERT_DIR
export LDAP_CERT_FILE
export LDAP_KEY_FILE
export LDAP_CA_FILE
export LDAP_ENABLE_TLS
export LDAPPY_SCHEMA_DIR
export LDAPPY_BOOTSTRAP_LDIF_DIR
export LDAPPY_BOOTSTRAP_MARKER_DIR
export LDAPPY_API_TOKEN="${LDAPPY_API_TOKEN:-}"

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
mkdir -p "$LDAPPY_BOOTSTRAP_MARKER_DIR"
chown "$LDAP_USER:$LDAP_GROUP" "$LDAP_DATA_DIR" "$LDAP_CONFIG_DIR" "$LDAP_LOG_DIR" "$LDAPPY_DIR" "$LDAP_CERT_DIR" "$LDAP_RUN_DIR"
chown "$LDAP_USER:$LDAP_GROUP" "$LDAPPY_BOOTSTRAP_MARKER_DIR"

repair_ownership() {
  echo "[ldappy-entrypoint] Repairing LDAP ownership..."
  chown -R "$LDAP_USER:$LDAP_GROUP" "$LDAP_DATA_DIR" "$LDAP_CONFIG_DIR" "$LDAP_LOG_DIR" "$LDAP_CERT_DIR" "$LDAP_RUN_DIR"
  chown "$LDAP_USER:$LDAP_GROUP" "$LDAPPY_DIR"
  chown -R "$LDAP_USER:$LDAP_GROUP" "$LDAPPY_BOOTSTRAP_MARKER_DIR"
}

seed_if_empty() {
  target="$1"
  source="$2"
  label="$3"

  if [ -z "$(find "$target" -mindepth 1 -print -quit 2>/dev/null)" ] && [ -d "$source" ]; then
    echo "[ldappy-entrypoint] Seeding empty $label from packaged defaults..."
    cp -a "$source"/. "$target"/
    chown -R "$LDAP_USER:$LDAP_GROUP" "$target"
  fi
}

start_temp_slapd() {
  echo "[ldappy-entrypoint] Starting temporary slapd..."
  /usr/sbin/slapd -h "ldap://127.0.0.1:$LDAP_PORT ldapi:///" \
    -u "$LDAP_USER" -g "$LDAP_GROUP" -d 0 &
  TEMP_SLAPD_PID=$!
}

wait_temp_slapd_ready() {
  max_tries="${1:-15}"
  tries=0
  until ldapwhoami -x -H "ldap://127.0.0.1:$LDAP_PORT" >/dev/null 2>&1; do
    tries=$((tries+1))
    if [ "$tries" -gt "$max_tries" ]; then
      echo "[ldappy-entrypoint] ❌ slapd failed to start." >&2
      return 1
    fi
    echo "[ldappy-entrypoint] Waiting for slapd to become ready ($tries/$max_tries)..."
    sleep 1
  done
  echo "[ldappy-entrypoint] ✅ slapd is ready."
}

stop_temp_slapd() {
  if [ -n "${TEMP_SLAPD_PID:-}" ] && kill -0 "$TEMP_SLAPD_PID" >/dev/null 2>&1; then
    echo "[ldappy-entrypoint] Stopping temporary slapd (pid=$TEMP_SLAPD_PID)..."
    kill -TERM "$TEMP_SLAPD_PID" >/dev/null 2>&1 || true
    wait "$TEMP_SLAPD_PID" >/dev/null 2>&1 || true
  fi
}

reconcile_schema_dir() {
  schema_dir="$1"
  label="$2"

  if [ -z "$schema_dir" ] || [ ! -d "$schema_dir" ]; then
    return 0
  fi

  applied=0
  skipped=0

  for schema_file in "$schema_dir"/*.ldif; do
    if [ ! -f "$schema_file" ]; then
      continue
    fi

    if ldapadd -Q -Y EXTERNAL -H ldapi:/// -f "$schema_file" >/dev/null 2>&1; then
      echo "[ldappy-entrypoint] Applied missing $label schema: $(basename "$schema_file")"
      applied=$((applied+1))
    else
      skipped=$((skipped+1))
    fi
  done

  echo "[ldappy-entrypoint] $label schema reconciliation complete (applied=$applied skipped_or_failed=$skipped)."
}

reconcile_schema() {
  reconcile_schema_dir "/usr/share/ldappy/schema.d" "built-in"
  reconcile_schema_dir "$LDAPPY_SCHEMA_DIR" "custom"
}

stop_pidfile_slapd() {
  pid_file="$LDAP_RUN_DIR/slapd.pid"
  if [ -f "$pid_file" ]; then
    slapd_pid="$(cat "$pid_file" 2>/dev/null || true)"
    if [ -n "$slapd_pid" ] && kill -0 "$slapd_pid" >/dev/null 2>&1; then
      echo "[ldappy-entrypoint] Stopping initialization slapd (pid=$slapd_pid)..."
      kill -TERM "$slapd_pid" >/dev/null 2>&1 || true
      wait "$slapd_pid" >/dev/null 2>&1 || true
    fi
    rm -f "$pid_file"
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
  seed_if_empty "$LDAP_CONFIG_DIR" "$LDAPPY_DEFAULT_CONFIG_DIR" "LDAP config"
  seed_if_empty "$LDAP_DATA_DIR" "$LDAPPY_DEFAULT_DATA_DIR" "LDAP data"
  repair_ownership
elif [ "$startup_mode" = "config-only repair" ]; then
  seed_if_empty "$LDAP_CONFIG_DIR" "$LDAPPY_DEFAULT_CONFIG_DIR" "LDAP config"
  chown "$LDAP_USER:$LDAP_GROUP" "$LDAP_CONFIG_DIR"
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

if [ -n "$LDAP_CA_FILE" ]; then
  if [ ! -f "$LDAP_CA_FILE" ]; then
    echo "[ldappy-entrypoint] ❌ LDAP_CA_FILE is set but does not exist: $LDAP_CA_FILE" >&2
    exit 1
  fi
  chown "$LDAP_USER:$LDAP_GROUP" "$LDAP_CA_FILE" 2>/dev/null || true
fi

if [ "$run_init" = "true" ]; then
  # ---------------------------------------------------------------------------
  # Start slapd temporarily for ldappy init
  # ---------------------------------------------------------------------------
  start_temp_slapd
  trap 'stop_temp_slapd' EXIT

  # ---------------------------------------------------------------------------
  # Wait for slapd readiness
  # ---------------------------------------------------------------------------
  if ! wait_temp_slapd_ready 15; then
    stop_temp_slapd
    exit 1
  fi

  # ---------------------------------------------------------------------------
  # Run ldappy initialization
  # ---------------------------------------------------------------------------
  init_args=(--force)

  if ! /usr/local/bin/ldappy init "${init_args[@]}"; then
    echo "[ldappy-entrypoint] ❌ ldappy initialization failed!" >&2
    stop_temp_slapd
    exit 1
  fi

  # ---------------------------------------------------------------------------
  # Configure TLS in cn=config
  # ---------------------------------------------------------------------------
  echo "[ldappy-entrypoint] Configuring TLS in cn=config..."
  if [ -f /usr/local/bin/configure-tls.sh ]; then
    tls_args=("$LDAP_CERT_FILE" "$LDAP_KEY_FILE")
    if [ -n "$LDAP_CA_FILE" ]; then
      tls_args+=("$LDAP_CA_FILE")
    fi
    if LDAP_HOST="127.0.0.1" \
       LDAP_PORT="$LDAP_PORT" \
       LDAP_BASE_DN="$LDAP_BASE_DN" \
       LDAP_ADMIN_PASSWORD="" \
       /usr/local/bin/configure-tls.sh "${tls_args[@]}" 2>/dev/null; then
      echo "[ldappy-entrypoint] ✅ TLS configured successfully"
    else
      echo "[ldappy-entrypoint] ⚠️ TLS configuration failed (non-fatal)"
    fi
  fi

  stop_temp_slapd
  trap - EXIT
  touch "$LDAPPY_INIT_MARKER"
  chown "$LDAP_USER:$LDAP_GROUP" "$LDAPPY_INIT_MARKER"
  repair_ownership
  stop_pidfile_slapd
else
  echo "[ldappy-entrypoint] Skipping LDAP initialization; existing state is preserved."
  # Keep built-in schema definitions up to date across upgrades without forcing reinit.
  start_temp_slapd
  trap 'stop_temp_slapd' EXIT
  if wait_temp_slapd_ready 15; then
    reconcile_schema
  else
    echo "[ldappy-entrypoint] ⚠️ Could not start temporary slapd for schema reconciliation; continuing startup."
  fi
  stop_temp_slapd
  trap - EXIT
  stop_pidfile_slapd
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
# Export environment for child processes (supervisord will inherit these)
# ---------------------------------------------------------------------------
export LDAP_DATA_DIR
export LDAP_CONFIG_DIR
export LDAP_LOG_DIR
export LDAPPY_DIR
export LDAP_RUN_DIR
export LDAP_USER
export LDAP_GROUP
export LDAP_PORT
export LDAPS_PORT
export LDAP_DEBUG_LEVEL
export LDAP_CERT_DIR
export LDAP_CERT_FILE
export LDAP_KEY_FILE
export LDAP_CA_FILE
export LDAP_ENABLE_TLS
export LDAPPY_SCHEMA_DIR
export LDAPPY_BOOTSTRAP_LDIF_DIR
export LDAPPY_BOOTSTRAP_MARKER_DIR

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
