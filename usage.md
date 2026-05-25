# Docker Usage Guide

Complete guide to building, running, and configuring the ldappy OpenLDAP stack container.

---

## Quick Start

### Build the Image

```bash
cd /path/to/openldap
docker build -t docker.io/hlw1/openldap:local -f docker/Dockerfile .
```

### Run with Docker

Basic single-node LDAP server:

```bash
mkdir -p ./ldappy/secrets
openssl rand -base64 24 > ./ldappy/secrets/ldap_admin_password
chmod 600 ./ldappy/secrets/ldap_admin_password

docker run -d \
  --name ldap \
  -e LDAP_ORGANIZATION="My Org" \
  -e LDAP_DOMAIN="example.com" \
  -e LDAP_BASE_DN="dc=example,dc=com" \
  -e LDAP_ROOT_USER="admin" \
  -e LDAP_ADMIN_PASSWORD_FILE="/run/secrets/ldap_admin_password" \
  -v ./ldappy/secrets:/run/secrets:ro \
  -p 389:389 \
  -p 636:636 \
  docker.io/hlw1/openldap:v0.5.0
```

### Run with Docker Compose

Use one of the provided examples:

```bash
# Single-node setup
docker compose -f examples/compose/single-node.yml up -d

# Provider-consumer replication
docker compose -f examples/compose/provider-consumer.yml up -d
```

---

## Building the Image

### Prerequisites

- Docker 20.10+ or Podman 4.0+
- ~2 GB disk space (builder + runtime image)
- Linux kernel support for seccomp (optional, for SELinux labels with `:Z`)

### Multi-Stage Build

The image uses a two-stage Dockerfile:

1. **Builder stage** (Go 1.26): Compiles `ldappy` CLI and `ldappy_api` binaries.
2. **Runtime stage** (Debian Trixie Slim): Copies binaries, installs OpenLDAP (`slapd`), utilities, and scripts.

Final image size: ~500 MB.

### Build Arguments

None are currently exposed. Customization is done via environment variables at runtime.

---

## Running with Docker

### Docker Run

Minimal startup with persistent data:

```bash
# Create host state directories
mkdir -p /var/lib/ldap-data /var/lib/ldap-config /etc/ldappy /etc/ssl/ldap /run/secrets
openssl rand -base64 24 > /run/secrets/ldap_admin_password
chmod 600 /run/secrets/ldap_admin_password

# Run container with persistent volumes
docker run -d \
  --name ldap \
  -e LDAP_ORGANIZATION="Example Org" \
  -e LDAP_DOMAIN="example.com" \
  -e LDAP_BASE_DN="dc=example,dc=com" \
  -e LDAP_ROOT_USER="admin" \
  -e LDAP_ADMIN_PASSWORD_FILE="/run/secrets/ldap_admin_password" \
  -v /var/lib/ldap-data:/var/lib/ldap \
  -v /var/lib/ldap-config:/etc/ldap/slapd.d \
  -v /etc/ldappy:/etc/ldappy \
  -v /etc/ssl/ldap:/etc/ssl/ldap \
  -v /run/secrets:/run/secrets:ro \
  -p 389:389 \
  -p 636:636 \
  docker.io/hlw1/openldap:v0.5.0
```

### Podman & SELinux

If running on an SELinux-enabled system, add the `:Z` label to bind mounts:

```bash
-v /var/lib/ldap-data:/var/lib/ldap:Z \
```

Use `podman compose` or `podman-compose` instead of `docker compose`:

```bash
podman compose -f examples/compose/single-node.yml up -d
```

---

## Running with Docker Compose

### Single-Node Example

File: [examples/compose/single-node.yml](examples/compose/single-node.yml)

```bash
docker compose -f examples/compose/single-node.yml up -d
```

Brings up LDAP on port 389 (LDAPS on 636) with persistent named volumes.

### Provider-Consumer Replication

File: [examples/compose/provider-consumer.yml](examples/compose/provider-consumer.yml)

```bash
docker compose -f examples/compose/provider-consumer.yml up -d
```

Starts two containers:
- `ldap-provider` (replication server ID 1)
- `ldap-consumer` (replication server ID 2)

Both replicate from `ldap://ldap-provider:389`.

### Using Custom .env File

Create a `.env` file in the same directory as your compose file:

```bash
# .env
LDAP_DOMAIN=example.com
LDAP_ORGANIZATION=Example Organization
LDAP_BASE_DN=dc=example,dc=com
LDAP_ROOT_USER=admin
LDAP_ADMIN_PASSWORD_FILE=/run/secrets/ldap_admin_password
LDAPPY_API_ENABLED=true
LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token
```

Then invoke compose without repeating `-e` flags:

```bash
docker compose up -d
```

---

## Persistence & Volumes

### Required Volumes

The container maintains state in multiple directories. **Mount these persistently** for production:

| Path                | Purpose                           | Mount To                    | Type |
|---------------------|-----------------------------------|-----------------------------|----------|
| `/var/lib/ldap`     | LDAP database and indexes         | `/var/lib/ldap-data`        | Read-Write |
| `/etc/ldap/slapd.d` | OpenLDAP cn=config configuration  | `/var/lib/ldap-config`      | Read-Write |
| `/etc/ldappy`       | ldappy CLI & API configuration    | `/etc/ldappy`               | Read-Write |
| `/etc/ssl/ldap`     | TLS certificates and keys         | `/etc/ssl/ldap` or `/certs` | Read-Write |
| `/var/log/ldappy`   | ldappy API & CLI logs             | `/var/log/ldappy` (optional)| Read-Write |

### Optional Volumes (Bootstrap System)

For one-time initialization of LDAP schema and data:

| Path                           | Purpose                              | Type      |
|--------------------------------|--------------------------------------|----------|
| `/etc/ldappy/schema.d`         | Custom LDAP schema definitions       | Read-Only |
| `/etc/ldappy/bootstrap.ldif.d` | Initial LDIF data to load once      | Read-Only |
| `/etc/ldappy/bootstrap.d`      | Markers tracking bootstrap completion| Read-Write|

**Without persistent volumes, LDAP data is lost on container restart.**

### Example Docker Run with Named Volumes

```bash
mkdir -p /run/secrets
openssl rand -base64 24 > /run/secrets/ldap_admin_password
chmod 600 /run/secrets/ldap_admin_password

docker run -d \
  --name ldap \
  -v ldap-data:/var/lib/ldap \
  -v ldap-config:/etc/ldap/slapd.d \
  -v ldappy-config:/etc/ldappy \
  -v ldap-certs:/etc/ssl/ldap \
  -v /run/secrets:/run/secrets:ro \
  -e LDAP_DOMAIN="example.com" \
  -e LDAP_ADMIN_PASSWORD_FILE=/run/secrets/ldap_admin_password \
  docker.io/hlw1/openldap:v0.5.0

# Create named volumes if they don't exist (Docker does this automatically)
docker volume ls | grep ldap
```

### First Boot Initialization

On **first container startup**:

1. The entrypoint detects `/var/lib/ldap/.ldappy-initialized` marker is absent.
2. LDAP database and config are seeded from packaged defaults.
3. Marker file is created.

On **subsequent restarts**, the marker prevents re-initialization.

**To force re-initialization (destructive):**

```bash
docker run -d \
  -e LDAPPY_FORCE_INIT=true \
  docker.io/hlw1/openldap:v0.5.0
```

**Marker file location:**  
`/var/lib/ldap/.ldappy-initialized` (customizable via `LDAPPY_INIT_MARKER`)

---

## Secrets & Security

### File-Based Secrets (Recommended)

Instead of passing passwords as environment variables, use Docker Secrets or file mounts:

#### LDAP Admin Password

```bash
# Create secret file
mkdir -p /run/secrets
echo "YourSecurePassword123" > /run/secrets/ldap_admin_password
chmod 600 /run/secrets/ldap_admin_password

# Run with secret
docker run -d \
  --name ldap \
  -e LDAP_ADMIN_PASSWORD_FILE=/run/secrets/ldap_admin_password \
  -v /run/secrets:/run/secrets:ro \
  docker.io/hlw1/openldap:v0.5.0
```

#### API Token (if enabled)

```bash
# Generate token
openssl rand -base64 32 > /run/secrets/ldappy_api_token
chmod 600 /run/secrets/ldappy_api_token

# Run with token secret
docker run -d \
  --name ldap \
  -e LDAPPY_API_ENABLED=true \
  -e LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token \
  -v /run/secrets:/run/secrets:ro \
  docker.io/hlw1/openldap:v0.5.0
```

### Docker Compose with Secrets

```yaml
services:
  ldap:
    image: docker.io/hlw1/openldap:v0.5.0
    environment:
      LDAP_ADMIN_PASSWORD_FILE: /run/secrets/ldap_admin_password
      LDAPPY_API_TOKEN_FILE: /run/secrets/ldappy_api_token
    secrets:
      - ldap_admin_password
      - ldappy_api_token

secrets:
  ldap_admin_password:
    file: ./secrets/ldap_admin_password
  ldappy_api_token:
    file: ./secrets/ldappy_api_token
```

### Network Security

By default:
- LDAP listens on `0.0.0.0:389` (unencrypted, inside container network)
- LDAPS listens on `0.0.0.0:636` (encrypted, default enabled)
- API binds to `127.0.0.1:8080` (local only, disabled unless `LDAPPY_API_ENABLED=true`)

**To expose LDAP safely:**
- Use `LDAP_ENABLE_TLS=true` (default) for LDAPS.
- Bind to specific host IP: `-p 192.168.1.100:389:389`
- Run behind a reverse proxy or API gateway if exposing to public.

---

## Ports & Network

### Exposed Ports

| Port | Protocol | Purpose                          | Status                  |
|------|----------|----------------------------------|-------------------------|
| 389  | TCP      | LDAP (unencrypted)               | Always listening        |
| 636  | TCP      | LDAPS (encrypted)                | Default enabled (TLS)   |
| 8080 | TCP      | API (ldappy_api HTTP)            | Only if `LDAPPY_API_ENABLED=true` |

### Port Mapping in Docker

Expose only needed ports:

```bash
# LDAP + LDAPS only (no API)
docker run -p 389:389 -p 636:636 docker.io/hlw1/openldap:v0.5.0

# All three ports
openssl rand -base64 32 > /run/secrets/ldappy_api_token
docker run -p 389:389 -p 636:636 -p 8080:8080 \
  -e LDAPPY_API_ENABLED=true \
  -e LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token \
  -v /run/secrets:/run/secrets:ro \
  docker.io/hlw1/openldap:v0.5.0

# Non-standard ports
docker run -p 1389:389 -p 1636:636 -p 8080:8080 docker.io/hlw1/openldap:v0.5.0
```

### Custom Port Configuration

Change listening ports inside the container:

```bash
docker run -d \
  -e LDAP_PORT=1389 \
  -e LDAPS_PORT=1636 \
  -e LDAPPY_API_PORT=8081 \
  -p 1389:1389 \
  -p 1636:1636 \
  -p 8081:8081 \
  docker.io/hlw1/openldap:v0.5.0
```

---

## Healthcheck & Monitoring

### Docker Healthcheck

The container includes a built-in healthcheck:

```
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD /usr/local/bin/healthcheck.sh combined
```

Check status:

```bash
docker inspect --format='{{.State.Health.Status}}' ldap
# Output: healthy, unhealthy, or none
```

### Healthcheck Modes

The healthcheck script supports three modes:

#### 1. Basic (Anonymous)
```bash
docker exec ldap /usr/local/bin/healthcheck.sh basic
```
Checks if LDAP responds to anonymous base DSE query (no credentials required).

#### 2. Authenticated
```bash
docker exec -e LDAP_ADMIN_PASSWORD_FILE=/run/secrets/ldap_admin_password ldap /usr/local/bin/healthcheck.sh auth
```
Verifies LDAP admin bind and base DN accessibility. Use `LDAP_ADMIN_PASSWORD_FILE` or `LDAP_ADMIN_PASSWORD`.

#### 3. Combined (Default)
```bash
docker exec ldap /usr/local/bin/healthcheck.sh combined
```
Runs both basic and authenticated checks in sequence.

### Debug Healthcheck Output

```bash
docker exec -e HEALTHCHECK_DEBUG=true ldap /usr/local/bin/healthcheck.sh basic
```

### Manual LDAP Queries

From the host or another container:

```bash
# Anonymous search
ldapsearch -x -H ldap://localhost:389 -b "" -s base

# Authenticated search
ldapsearch -x -H ldap://localhost:389 -D "cn=admin,dc=example,dc=com" \
  -w "SecurePassword123" -b "dc=example,dc=com"

# Check LDAPS
ldapsearch -x -H ldaps://localhost:636 -b "" -s base
```

### View Container Logs

```bash
# Real-time logs
docker logs -f ldap

# Last 100 lines
docker logs --tail 100 ldap

# Logs with timestamps
docker logs -t ldap
```

Logs include slapd (LDAP server), ldappy_api (if enabled), and entrypoint initialization messages.

---

## Environment Variable Reference

Complete inventory of all environment variables consumed by the container. Only variables listed here are read by runtime code and scripts.

### LDAP Core Configuration

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAP_ORGANIZATION` | `Example Org` | No | Organization name for LDAP `o=` attribute | [entrypoint.sh](docker/entrypoint.sh#L18), [config.go](src/internal/common/config/config.go#L263) |
| `LDAP_DOMAIN` | `example.com` | Yes | Domain for deriving Base DN (e.g., `example.com` → `dc=example,dc=com`) | [entrypoint.sh](docker/entrypoint.sh#L17), [config.go](src/internal/common/config/config.go#L262) |
| `LDAP_BASE_DN` | Derived from `LDAP_DOMAIN` | No | LDAP Base Distinguished Name (e.g., `dc=example,dc=com`). Auto-derived if not set. | [entrypoint.sh](docker/entrypoint.sh#L19), [config.go](src/internal/common/config/config.go#L264) |
| `LDAP_ROOT_USER` | `admin` | No | LDAP admin username (RDN component of `LDAP_ADMIN_DN`) | [entrypoint.sh](docker/entrypoint.sh#L20), [config.go](src/internal/common/config/config.go#L254) |
| `LDAP_ROOT_PASSWORD` | Empty | No | LDAP admin password (plain text, not recommended for production) | [entrypoint.sh](docker/entrypoint.sh#L47), [config.go](src/internal/common/config/config.go#L255) |
| `LDAP_ADMIN_PASSWORD_FILE` | Empty | No | Path to file containing LDAP admin password (preferred over `LDAP_ROOT_PASSWORD`) | [entrypoint.sh](docker/entrypoint.sh#L48), [config.go](src/internal/common/config/config.go#L256) |

### Runtime Paths & Directory Configuration

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAP_DATA_DIR` | `/var/lib/ldap` | No | LDAP database and index directory | [entrypoint.sh](docker/entrypoint.sh#L7) |
| `LDAP_CONFIG_DIR` | `/etc/ldap/slapd.d` | No | OpenLDAP cn=config directory (slapd.d format) | [entrypoint.sh](docker/entrypoint.sh#L8) |
| `LDAP_LOG_DIR` | `/var/log/ldap` | No | LDAP server log directory (optional; logs route to stdout/stderr) | [entrypoint.sh](docker/entrypoint.sh#L9) |
| `LDAPPY_DIR` | `/etc/ldappy` | No | ldappy CLI & API configuration directory | [entrypoint.sh](docker/entrypoint.sh#L10) |
| `LDAP_RUN_DIR` | `/run/slapd` | No | LDAP runtime directory (PID files, sockets) | [entrypoint.sh](docker/entrypoint.sh#L11) |
| `LDAP_USER` | `openldap` | No | UNIX user for running slapd process | [entrypoint.sh](docker/entrypoint.sh#L12) |
| `LDAP_GROUP` | `openldap` | No | UNIX group for running slapd process | [entrypoint.sh](docker/entrypoint.sh#L13) |

### LDAP Server Ports & Debug

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAP_PORT` | `389` | No | Port for unencrypted LDAP traffic | [entrypoint.sh](docker/entrypoint.sh#L14), [service.go](src/internal/cli/lifecycle/service.go#L242) |
| `LDAPS_PORT` | `636` | No | Port for LDAPS (TLS-encrypted LDAP) traffic | [entrypoint.sh](docker/entrypoint.sh#L15), [service.go](src/internal/cli/lifecycle/service.go#L243) |
| `LDAP_DEBUG_LEVEL` | `0` | No | slapd debug level (0 = no debug, higher = more verbose) | [entrypoint.sh](docker/entrypoint.sh#L16) |

### TLS/SSL Configuration

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAP_ENABLE_TLS` | `true` | No | Enable LDAPS listener (TLS on port 636). Set to `false` to disable. | [entrypoint.sh](docker/entrypoint.sh#L26), [service.go](src/internal/cli/lifecycle/service.go#L252) |
| `LDAP_CERT_DIR` | `/etc/ssl/ldap` | No | Directory where TLS certificates and keys are stored | [entrypoint.sh](docker/entrypoint.sh#L22), [service.go](src/internal/cli/lifecycle/service.go#L248) |
| `LDAP_CERT_FILE` | `$LDAP_CERT_DIR/server.crt` | No | Path to TLS certificate file. Auto-generated if missing. | [entrypoint.sh](docker/entrypoint.sh#L23), [service.go](src/internal/cli/lifecycle/service.go#L249) |
| `LDAP_KEY_FILE` | `$LDAP_CERT_DIR/server.key` | No | Path to TLS private key file. Auto-generated if missing. | [entrypoint.sh](docker/entrypoint.sh#L24), [service.go](src/internal/cli/lifecycle/service.go#L250) |
| `LDAP_CA_FILE` | Empty | No | Path to CA certificate file (optional, for client verification) | [entrypoint.sh](docker/entrypoint.sh#L25), [config.go](src/internal/common/config/config.go#L286) |
| `LDAP_TLS_CA_FILE` | Empty | No | Fallback/alternate name for `LDAP_CA_FILE` | [entrypoint.sh](docker/entrypoint.sh#L25), [config.go](src/internal/common/config/config.go#L287) |
| `LDAP_TLS` | `false` | No | Enable TLS module in configuration (separate from `LDAP_ENABLE_TLS`) | [config.go](src/internal/common/config/config.go#L268) |
| `LDAP_TLS_METHOD` | `openssl` | No | TLS certificate generation method: `openssl` (self-signed) or `letsencrypt` (ACME). Default uses OpenSSL. | [config.go](src/internal/common/config/config.go#L271) |
| `LDAP_TLS_CERT_DAYS` | `365` | No | Number of days for self-signed certificate validity (when using `openssl` method) | [config.go](src/internal/common/config/config.go#L273) |
| `LDAP_TLS_DOMAIN` | Value of `LDAP_DOMAIN` | No | Domain name for certificate Common Name (CN) and Subject Alternative Names (SANs). Used by both `openssl` and `letsencrypt` methods. | [config.go](src/internal/common/config/config.go#L275) |
| `LDAP_TLS_CERT_FILE` | Empty | No | Alternate path to TLS certificate. If set, overrides `LDAP_CERT_FILE`. | [config.go](src/internal/common/config/config.go#L277) |
| `LDAP_TLS_KEY_FILE` | Empty | No | Alternate path to TLS private key. If set, overrides `LDAP_KEY_FILE`. | [config.go](src/internal/common/config/config.go#L279) |

### Initialization & Container Lifecycle

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_FORCE_INIT` | `false` | No | Force full re-initialization of LDAP on startup (destructive; deletes existing data) | [entrypoint.sh](docker/entrypoint.sh#L28) |
| `LDAPPY_REPAIR_OWNERSHIP` | `false` | No | Recursively fix file ownership on startup (useful if mounted volumes have wrong ownership) | [entrypoint.sh](docker/entrypoint.sh#L29) |
| `LDAPPY_INIT_MARKER` | `$LDAP_DATA_DIR/.ldappy-initialized` | No | Path to marker file checked to decide whether to re-initialize | [entrypoint.sh](docker/entrypoint.sh#L27) |
| `LDAPPY_DEFAULT_CONFIG_DIR` | `/usr/share/ldappy/defaults/slapd.d` | No | Path to packaged default slapd.d config (used on first boot) | [entrypoint.sh](docker/entrypoint.sh#L30) |
| `LDAPPY_DEFAULT_DATA_DIR` | `/usr/share/ldappy/defaults/ldap` | No | Path to packaged default LDAP data (used on first boot) | [entrypoint.sh](docker/entrypoint.sh#L31) |

### API Server Configuration

#### Basic API Setup

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_API_ENABLED` | `false` | No | Enable REST API server. If `false`, API process sleeps indefinitely. | [supervisord.template](docker/supervisord.template#L36), [config.go](src/internal/common/config/config.go#L296) |
| `LDAPPY_API_HOST` | `127.0.0.1` | No | IP address API binds to (use `0.0.0.0` to accept external connections). Default restricts to localhost. | [config.go](src/internal/common/config/config.go#L298) |
| `LDAPPY_API_PORT` | `8080` | No | TCP port API listens on | [config.go](src/internal/common/config/config.go#L300) |

#### API Authentication (Token-Based)

**Option 1: Single Bearer Token (Simple)**

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_API_TOKEN` | Empty | Yes (if API enabled) | Bearer token for all API requests (plain text; use `LDAPPY_API_TOKEN_FILE` for production). Grants full access. | [config.go](src/internal/common/config/config.go#L301) |
| `LDAPPY_API_TOKEN_FILE` | Empty | Yes (if API enabled) | Path to file containing bearer token (preferred over `LDAPPY_API_TOKEN`). Token should be on first line only. | [config.go](src/internal/common/config/config.go#L302) |

**Option 2: Role-Based Tokens (Granular Access)**

Instead of a single token, use these for fine-grained access control:

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_API_READ_TOKEN` | Empty | Conditional | Bearer token for read-only API operations (search, status) | [config.go](src/internal/common/config/config.go#L358) |
| `LDAPPY_API_READ_TOKEN_FILE` | Empty | Conditional | Path to file containing read-only token | [config.go](src/internal/common/config/config.go#L359) |
| `LDAPPY_API_WRITE_TOKEN` | Empty | Conditional | Bearer token for write operations (add, modify, delete users) | [config.go](src/internal/common/config/config.go#L361) |
| `LDAPPY_API_WRITE_TOKEN_FILE` | Empty | Conditional | Path to file containing write token | [config.go](src/internal/common/config/config.go#L362) |
| `LDAPPY_API_ADMIN_TOKEN` | Empty | Conditional | Bearer token with full administrative access | [config.go](src/internal/common/config/config.go#L364) |
| `LDAPPY_API_ADMIN_TOKEN_FILE` | Empty | Conditional | Path to file containing admin token | [config.go](src/internal/common/config/config.go#L365) |

**Note:** API requires at least ONE token type (either `LDAPPY_API_TOKEN` or one/more of the role-based tokens).

#### API Security (mTLS)

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_API_REQUIRE_MTLS` | `false` | No | Require mutual TLS (mTLS) for all API connections. Set to `true` for production with client certificates. | [config.go](src/internal/common/config/config.go#L352) |
| `LDAPPY_API_TLS_CERT_FILE` | Empty | Conditional | Path to API server TLS certificate file (required if mTLS or TLS enabled) | [config.go](src/internal/common/config/config.go#L346) |
| `LDAPPY_API_TLS_KEY_FILE` | Empty | Conditional | Path to API server TLS private key file (required if mTLS or TLS enabled) | [config.go](src/internal/common/config/config.go#L348) |
| `LDAPPY_API_CLIENT_CA_FILE` | Empty | Conditional | Path to CA certificate for validating client certificates (required if `LDAPPY_API_REQUIRE_MTLS=true`) | [config.go](src/internal/common/config/config.go#L350) |

#### API Request Limits

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_API_REQUEST_TIMEOUT_MS` | `5000` | No | HTTP request timeout in milliseconds | [config.go](src/internal/common/config/config.go#L305) |
| `LDAPPY_API_MAX_BODY_BYTES` | `1048576` (1 MB) | No | Maximum HTTP request body size in bytes | [config.go](src/internal/common/config/config.go#L307) |
| `LDAPPY_API_MAX_SEARCH_RESULTS` | `1000` | No | Maximum number of LDAP search results returned by single API query | [config.go](src/internal/common/config/config.go#L309) |
| `LDAPPY_API_MAX_FILTER_LENGTH` | `1024` | No | Maximum LDAP filter string length accepted by API (prevents DoS attacks) | [config.go](src/internal/common/config/config.go#L311) |

### Bootstrap System Configuration

Enable one-time seeding of LDAP schema and initial data without re-initialization on container restart.

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_SCHEMA_DIR` | Empty | No | Directory containing custom LDAP schema files (.ldif format). Schemas are loaded once on first container startup. | [entrypoint.sh](docker/entrypoint.sh#L26), [config.go](src/internal/common/config/config.go#L350) |
| `LDAPPY_BOOTSTRAP_LDIF_DIR` | Empty | No | Directory containing LDIF files to import on first startup. Each file is imported in sorted order and tracked via marker in `LDAPPY_BOOTSTRAP_MARKER_DIR`. | [entrypoint.sh](docker/entrypoint.sh#L27), [config.go](src/internal/common/config/config.go#L352) |
| `LDAPPY_BOOTSTRAP_MARKER_DIR` | `$LDAPPY_DIR/bootstrap.d` | No | Directory where bootstrap completion markers are stored (one file per imported LDIF, preventing re-import). | [entrypoint.sh](docker/entrypoint.sh#L28), [config.go](src/internal/common/config/config.go#L354) |

**Bootstrap Example:**

```bash
# Mount bootstrap directories
docker run -d \
  -v ./schemas:/etc/ldappy/schema.d:ro \
  -v ./bootstrap:/etc/ldappy/bootstrap.ldif.d:ro \
  -v ldap-bootstrap-markers:/etc/ldappy/bootstrap.d \
  docker.io/hlw1/openldap:v0.5.0

# On first startup:
# 1. Schemas in ./schemas/ are loaded
# 2. LDIF files in ./bootstrap/ are imported in alphabetical order
# 3. Marker files created in bootstrap.d/ to prevent re-import
# On restart: Bootstrap is skipped (markers exist)
```

### Password Hashing Configuration

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_PASSWORD_HASH` | `{CRYPT}` | No | Password hashing algorithm. Valid values: `{CRYPT}`, `{SSHA512}`, `{SHA512}`, `{SSHA}`. Affects how new passwords are stored. | [config.go](src/internal/common/config/config.go#L257) |
| `LDAPPY_ALLOW_SSHA_FALLBACK` | `false` | Conditional | Allow SSHA password hashing as fallback (required if `LDAPPY_PASSWORD_HASH={SSHA}`). Set to `true` only if backward compatibility needed. | [config.go](src/internal/common/config/config.go#L258) |

### Replication Configuration

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_REPLICATION_ENABLED` | `false` | No | Enable LDAP replication (provider-consumer or mirror mode) | [config.go](src/internal/common/config/config.go#L335) |
| `LDAPPY_REPLICATION_MODE` | `provider-consumer` | No | Replication mode: `provider-consumer` or `mirror` | [config.go](src/internal/common/config/config.go#L337) |
| `LDAPPY_REPLICATION_SERVER_ID` | `0` | No | Unique server identifier for replication (must be > 0 if replication enabled) | [config.go](src/internal/common/config/config.go#L339) |
| `LDAPPY_REPLICATION_PROVIDER_URI` | Empty | Conditional | Provider URI for consumer mode (e.g., `ldap://ldap-provider:389`) | [config.go](src/internal/common/config/config.go#L341) |
| `LDAPPY_REPLICATION_BIND_DN` | Empty | No | Admin DN for replication synchronization | [config.go](src/internal/common/config/config.go#L343) |
| `LDAPPY_REPLICATION_BIND_PASSWORD_FILE` | Empty | No | Path to file with password for replication bind | [config.go](src/internal/common/config/config.go#L345) |
| `LDAPPY_REPLICATION_SEARCH_BASE` | Empty | Conditional | Base DN to replicate (required if replication enabled) | [config.go](src/internal/common/config/config.go#L347) |

### Modules Configuration

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAP_PASSWORD_HASHING` | `true` | No | Enable password hashing module (SSHA, etc.) | [config.go](src/internal/common/config/config.go#L269) |
| `LDAP_IMPORT_LDIF` | `false` | No | Enable LDIF import module | [config.go](src/internal/common/config/config.go#L270) |
| `LDAP_PAM_INTEGRATION` | `false` | No | Enable PAM (Pluggable Authentication Modules) integration | [config.go](src/internal/common/config/config.go#L271) |

### Logging & Debug

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAPPY_DEBUG` | Empty | No | Enable verbose debug logging when set (any non-empty value) | [log.go](src/internal/common/ui/log/log.go#L104), [cli/main.go](src/cmd/cli/main.go#L49) |
| `LDAPPY_LOG_DIR` | Auto-detected | No | Directory for ldappy log files (falls back to `/var/log/ldappy` or `~/.ldappy/logs`) | [log.go](src/internal/common/ui/log/log.go#L113) |
| `LDAPPY_API_JSON_LOGS` | `false` | No | Output API logs in JSON format (set to `true` to enable) | [api/main.go](src/cmd/api/main.go#L18) |
| `LDAPPY_JSON_LOGS` | `false` | No | Output CLI logs in JSON format (set to `true` to enable) | [api/main.go](src/cmd/api/main.go#L18) |

### Healthcheck & Script-Specific Variables

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAP_HOST` | `127.0.0.1` | No | LDAP server hostname/IP for healthcheck script (should be `localhost` or `127.0.0.1` when run from container) | [healthcheck.sh](scripts/healthcheck.sh#L14) |
| `LDAP_URI` | `ldap://$LDAP_HOST:$LDAP_PORT` | No | Full LDAP URI (auto-constructed if not set) | [healthcheck.sh](scripts/healthcheck.sh#L15) |
| `LDAP_ADMIN_DN` | `cn=admin,$LDAP_BASE_DN` | No | Admin DN for authenticated healthcheck (auto-constructed if not set) | [healthcheck.sh](scripts/healthcheck.sh#L16) |
| `LDAP_ADMIN_PASSWORD` | Empty | No | Admin password for authenticated healthcheck (used only in healthcheck script, not by runtime) | [healthcheck.sh](scripts/healthcheck.sh#L17) |
| `LDAP_ADMIN_PASSWORD_FILE` | Empty | No | Path to file with admin password for healthcheck (read by script) | [healthcheck.sh](scripts/healthcheck.sh#L18) |
| `HEALTHCHECK_MODE` | `basic` | No | Healthcheck mode: `basic` (anonymous), `auth` (authenticated), or `combined` (both) | [healthcheck.sh](scripts/healthcheck.sh#L44-L55) |
| `HEALTHCHECK_TIMEOUT` | `5` | No | Healthcheck timeout in seconds | [healthcheck.sh](scripts/healthcheck.sh#L19) |
| `HEALTHCHECK_DEBUG` | Empty | No | Enable verbose debug output in healthcheck script (set to `true`) | [healthcheck.sh](scripts/healthcheck.sh#L27) |

### CLI & Advanced Variables

| Variable | Default | Required? | Description | Source |
|----------|---------|-----------|-------------|--------|
| `LDAP_CONFIG` | Empty | No | Override path to LDAP configuration file for CLI operations (used by ldappy CLI; not relevant for container entrypoint) | [core.go](src/internal/common/core/core.go#L56) |
| `LDAPPY_STATE_DIR` | `~/.ldappy` | No | Directory for CLI state file storage (CLI-only; used by ldappy status, plan, apply; not used in container runtime) | [state.go](src/internal/cli/state/state.go#L156) |

---

## Troubleshooting

### Container Won't Start

#### Entrypoint Errors
Check logs:
```bash
docker logs ldap
```

Common issues:
- **"Failed to start temporary slapd"**: Directory permissions. Run with `LDAPPY_REPAIR_OWNERSHIP=true`:
  ```bash
  docker run -e LDAPPY_REPAIR_OWNERSHIP=true docker.io/hlw1/openldap:v0.5.0
  ```
- **"Certificate file not found"**: TLS cert is missing. The entrypoint auto-generates one; if paths are custom, ensure they're writable.

#### Port Already in Use
```bash
# Check what's using port 389
sudo lsof -i :389

# Use different port mapping
docker run -p 1389:389 docker.io/hlw1/openldap:v0.5.0
```

#### Volume Permission Denied
If running with user namespacing or SELinux:

```bash
# Fix permissions on host
sudo chown 1000:1000 /var/lib/ldap-data

# Or let the container repair them
docker run -e LDAPPY_REPAIR_OWNERSHIP=true docker.io/hlw1/openldap:v0.5.0
```

### LDAP Connection Errors

#### "Connection refused"
```bash
# Verify LDAP is listening
docker exec ldap ss -tlnp | grep ldap

# Check healthcheck status
docker exec ldap healthcheck.sh basic
```

#### "Invalid bind"
- Check admin credentials: `LDAP_ROOT_USER`, `LDAP_ADMIN_PASSWORD_FILE`
- Verify base DN: `LDAP_BASE_DN` must match actual LDAP tree

#### "TLS handshake failure" on LDAPS
- Verify `LDAP_ENABLE_TLS=true` (default)
- Check certificate validity: `openssl x509 -in /path/to/cert.crt -text -noout`

### API Issues

#### API not starting
Verify it's enabled and has a token:
```bash
docker logs ldap | grep ldappy_api

# Check if API is listening
docker exec ldap curl -I http://localhost:8080/v1
```

Must have:
- `LDAPPY_API_ENABLED=true`
- `LDAPPY_API_TOKEN` or `LDAPPY_API_TOKEN_FILE` with non-empty token

#### API returns 401 Unauthorized
```bash
# Missing or wrong Bearer token
curl -H "Authorization: Bearer TOKEN" http://localhost:8080/v1/status
```

### Replication Not Syncing

Check replication config:
```bash
docker exec ldap ldappy verify replication
```

Ensure:
- `LDAPPY_REPLICATION_ENABLED=true`
- `LDAPPY_REPLICATION_PROVIDER_URI` points to accessible provider
- `LDAPPY_REPLICATION_SEARCH_BASE` matches provider's base DN
- Admin credentials are correct

### Data Loss / Reinitialization

To **intentionally wipe and reinitialize** LDAP:

```bash
docker run -e LDAPPY_FORCE_INIT=true \
  -v ldap-data:/var/lib/ldap \
  -v ldap-config:/etc/ldap/slapd.d \
  docker.io/hlw1/openldap:v0.5.0
```

**This is destructive.** The marker file `/var/lib/ldap/.ldappy-initialized` will be recreated.

---

## Compatibility Notes

### Legacy Environment Variables

The following variable names appear in repository manifests but are **not** consumed by the current runtime. Documented here for reference only.

| Legacy Name | Current Name | Status | Note |
|-------------|--------------|--------|------|
| `LDAP_ORGANISATION` | `LDAP_ORGANIZATION` | **Deprecated** | British spelling no longer read. Use `LDAP_ORGANIZATION`. |
| `LDAP_ENABLE_SSL` | `LDAP_ENABLE_TLS` | **Deprecated** | Not read by runtime. Use `LDAP_ENABLE_TLS`. |
| `LDAP_DISABLE_NON_SSL` | N/A | **Deprecated** | Not implemented; has no effect. |
| `LDAP_SSL_CRT_FILENAME` | `LDAP_CERT_FILE` | **Deprecated** | Naming convention changed. Use `LDAP_CERT_FILE` with full path. |
| `LDAP_SSL_KEY_FILENAME` | `LDAP_KEY_FILE` | **Deprecated** | Naming convention changed. Use `LDAP_KEY_FILE` with full path. |
| `LDAP_SSL_CA_CRT_FILENAME` | `LDAP_CA_FILE` | **Deprecated** | Naming convention changed. Use `LDAP_CA_FILE` with full path. |
| `LDAP_SSL_VERIFY_CLIENT` | N/A | **Deprecated** | Not implemented; has no effect. |

**Do not use legacy names.** They may be removed in a future release.

### Finding Effective Variables

To verify which variables are read by the runtime:

```bash
# Search Go code for os.Getenv
grep -r "os.Getenv" src/

# Search shell scripts for environment variable usage
grep -r '\$[A-Z_]*' docker/ scripts/ | grep -v Binary
```

---

## Additional Resources

- [OpenLDAP Documentation](https://www.openldap.org/doc/)
- [Quick Start Guide](docs/quickstart.md)
- [Production Deployment](docs/production-single-node.md)
- [Backup & Restore](docs/backup-restore.md)
- [Replication](docs/replication.md)
- [TLS/SSL Configuration](docs/tls.md)

---

## Version

This guide applies to **ldappy v0.5.0** and later.

For version-specific information, see [CHANGELOG.md](CHANGELOG.md) and [VERSION](VERSION) if present.

---

Last updated: May 24, 2026
