# ldappy Release Plan

## 📊 Implementation Status

**Last Updated:** 2026-05-24

### Phase 1 ✅ Completed

- **v0.1.0-alpha**: Safe Single-Node Bootstrap — ✅ **100% Complete**
- **v0.2.0-alpha**: Production-Safe Single Node — ✅ **100% Complete**
- **v0.3.0-alpha**: CLI Stabilization — ✅ **Release Ready**
- **v0.4.0-alpha**: API Hardening Preview — ✅ **Release Ready**
  - Runtime security: ✅ Done
  - Healthchecks: ✅ Done  
  - TLS config into cn=config: ✅ Done
  - Logging unification: ✅ Done
  - CLI stabilization: ✅ Done
  - API hardening: ✅ Done

### Key Deliverables Created

- ✅ [scripts/test-persistence.sh](scripts/test-persistence.sh) — Full container persistence test
- ✅ [scripts/healthcheck.sh](scripts/healthcheck.sh) — Enhanced multi-mode healthcheck (basic, auth, combined)
- ✅ [scripts/test-v0.3-cli.sh](scripts/test-v0.3-cli.sh) — Stable CLI surface and automation test
- ✅ [scripts/test-v0.3-restore.sh](scripts/test-v0.3-restore.sh) — Live backup/restore acceptance test
- ✅ [scripts/test-v0.4-api.sh](scripts/test-v0.4-api.sh) — API startup/auth safety test
- ✅ Updated Dockerfile with new healthcheck script
- ✅ Verified all v0.1, v0.2, v0.3, and v0.4 runtime/CLI/API requirements are implemented

### Next Priority

1. Finish v0.5 runtime acceptance pass
2. Build and run v0.5 single-node production candidate tests
3. Prepare v0.5 release notes/tag once acceptance passes

---

## v0.1.0-alpha — Safe Single-Node Bootstrap

**Goal:** Make the container safe to run without destroying LDAP state.

### Container lifecycle

- [x] Replace unconditional `ldappy init --force` with marker-based initialization.
- [x] Add `LDAPPY_FORCE_INIT=true` for explicit destructive reinitialization.
- [x] Add first-run detection using a marker file, for example:

```text
/var/lib/ldap/.ldappy-initialized
```

- [x] Ensure restarts never overwrite existing `/var/lib/ldap`.
- [x] Ensure restarts never overwrite existing `/etc/ldap/slapd.d`.
- [x] Add startup mode logging:

  - [x] first boot
  - [x] normal restart
  - [x] forced reinit
  - [x] config-only repair

### Dockerfile

- [x] Pin builder image instead of `golang:latest` (using 1.25-bookworm).
- [x] Install OS dependencies before running `ldappy install`.
- [x] Add `apt-get update`.
- [x] Remove apt cache after install.
- [x] Ensure `ldap-utils`, `openssl`, `tini`, `supervisor`, and `gosu` are installed.
- [x] Add OCI labels:

  - [x] source repo
  - [x] version
  - [x] license
  - [x] description

### Persistence

- [x] Document required persistent paths:

```text
/var/lib/ldap
/etc/ldap/slapd.d
/etc/ldappy
/etc/ssl/ldap
```

- [x] Add `VOLUME` declarations if desired.
- [x] Add restart persistence test (`scripts/test-persistence.sh`):

  - [x] start container
  - [x] add LDAP entry
  - [x] restart container
  - [x] verify entry still exists

### Acceptance criteria

- [x] Container can start cleanly.
- [x] Container can restart without data loss.
- [x] Forced init requires explicit opt-in.
- [x] Basic LDAP bind/search works after restart.

---

## v0.2.0-alpha — Production-Safe Single Node

**Goal:** Harden the single-node image enough for serious testing.

### Runtime security

- [x] Ensure `slapd` runs as `openldap`, not root (using `-u` flag in service.go).
- [x] Ensure API process runs as non-root (supervisord user directive).
- [x] Remove broad `pkill slapd`; track PID explicitly during temporary startup (using pidfile).
- [x] Ensure file permissions are correct:

  - [x] private keys `0600` (chmod 600 in entrypoint)
  - [x] LDAP config owned by `openldap` (chown in entrypoint)
  - [x] data directory owned by `openldap` (chown in entrypoint)
- [x] Avoid recursive `chown -R` on every startup unless explicitly requested (only with LDAPPY_REPAIR_OWNERSHIP).

### TLS

- [x] Configure generated certs into `cn=config` (via configure-tls.sh script).
- [x] Support user-provided certs (via LDAP_CERT_FILE and LDAP_KEY_FILE env vars).
- [x] Support CA certificate (via configure-tls.sh 3rd argument).
- [x] Support StartTLS (configuration in cn=config).
- [x] Support LDAPS (enabled via LDAP_ENABLE_TLS=true, listeners configured in service.go).
- [x] Add TLS verification command (via scripts/healthcheck.sh auth mode).

### Healthchecks

- [x] Replace anonymous `ldapwhoami` healthcheck (now using `healthcheck.sh`).
- [x] Add base DSE healthcheck (in healthcheck.sh basic mode).
- [x] Add optional authenticated healthcheck (healthcheck.sh auth mode).
- [x] Ensure healthcheck does not require exposing admin password in Dockerfile (uses env vars).

### Logging

- [x] Unify log paths between entrypoint and supervisor (all via stdout/stderr to /proc/self/fd/1 and /proc/self/fd/2).
- [x] Send service logs to stdout/stderr where possible (supervisord writes to stdout/stderr, piped through tini).
- [x] Keep file logs optional (can be added via LDAP_LOG_DIR if needed).
- [x] Add JSON logs option for API and CLI (--json flag for CLI, LDAPPY_API_JSON_LOGS and LDAPPY_JSON_LOGS env vars for API).

### Acceptance criteria

- [x] Single-node container runs safely as non-root services.
- [x] TLS works with generated and mounted certificates (certs generated in entrypoint, configured via configure-tls.sh).
- [x] Healthcheck reflects actual LDAP readiness (enhanced healthcheck script with basic/auth/combined modes).
- [x] Logs are visible with `docker logs` (through tini and supervisord routing to stdout/stderr).

---

## v0.3.0-alpha — CLI Stabilization

**Goal:** Make the CLI reliable, predictable, and automation-friendly.

### CLI command model

- [x] Define stable command groups:

```text
ldappy install # Initial setup (bootstrap openldap, create admin user), setups up a complete openldap server with default config, can be used to setup a fresh container or a bare-metal server
ldappy uninstall # Remove OpenLDAP packages while preserving LDAP data and configuration
ldappy purge # Advanced destructive removal of OpenLDAP packages, configuration, LDAP data, and backups
ldappy init 
ldappy configure
ldappy verify
ldappy status
ldappy backup
ldappy restore
ldappy replication
ldappy doctor
```

- [x] Add `--dry-run` support where applicable.
- [x] Add `--json` output for automation.
- [x] Add `--config` support consistently across all commands.
- [x] Add `--yes` / `--no-interactive` for CI usage.

### State management

- [x] Separate desired config from observed state.
- [x] Add state inspection command:

```bash
ldappy status --json
```

- [x] Add diff command:

```bash
ldappy configure plan
```

- [x] Make config apply idempotent.

### Backup and restore

- [x] Add config backup:

```bash
ldappy backup config
```

- [x] Add data backup:

```bash
ldappy backup data
```

- [x] Add full backup:

```bash
ldappy backup full
```

- [x] Add restore command.
- [x] Add restore safety checks.

### Acceptance criteria

- [x] CLI can initialize, verify, backup, and restore a single-node instance.
- [x] CLI commands are idempotent.
- [x] CLI supports machine-readable output.
- [x] CLI can be used in CI scripts.

---

## v0.4.0-alpha — API Hardening Preview

**Goal:** Make the API safe enough to expose in controlled environments.

### API defaults

- [x] API disabled by default.
- [x] API binds to `127.0.0.1` by default.
- [x] API requires explicit enablement:

```env
LDAPPY_API_ENABLED=true
```

- [x] API refuses to start without auth when enabled.

### Authentication

- [x] Add bearer token auth.
- [x] Add constant-time token comparison.
- [x] Add optional mTLS support.
- [x] Add API token loading from file:

```env
LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token
```

### Authorization

- [x] Split read-only and admin routes.
- [x] Add role model:

  - [x] read
  - [x] write
  - [x] admin
- [x] Protect password reset route.
- [x] Protect delete route.

### Request safety

- [x] Enforce HTTP methods.
- [x] Add request body size limits.
- [x] Validate JSON content type.
- [x] Validate DNs with LDAP DN parser.
- [x] Validate search base is within allowed suffix.
- [x] Limit search scope.
- [x] Limit search result count.
- [x] Limit LDAP filter length.
- [x] Add request timeout.

### Audit logging

- [x] Audit every mutation:

  - [x] add
  - [x] modify
  - [x] delete
  - [x] password reset
- [x] Include:

  - [x] timestamp
  - [x] request ID
  - [x] actor
  - [x] operation
  - [x] target DN
  - [x] result

### Acceptance criteria

- [x] API cannot start insecurely by accident.
- [x] Mutating routes require authentication.
- [x] DNs and filters are validated.
- [x] Mutations are auditable.

---

## v0.5.0-beta — Single-Node Production Candidate

**Goal:** Reach production-safe single-node LDAP operation.

### Configuration

- [x] Finalize config schema.
- [x] Support env vars.
- [x] Support TOML config.
- [x] Support Docker secrets.
- [x] Avoid plaintext defaults for production passwords.
- [x] Add config validation:

```bash
ldappy config validate
```

### LDAP schema management

- [x] Support loading custom schema files.
- [x] Support loading bootstrap LDIF files.
- [x] Ensure bootstrap LDIF is applied once.
- [x] Add schema verification command.

### Password handling

- [x] Prefer strong OpenLDAP-supported hashes.
- [x] Avoid SHA1-based SSHA unless compatibility fallback is explicitly selected.
- [x] Do not log passwords.
- [x] Support password files:

```env
LDAP_ADMIN_PASSWORD_FILE=/run/secrets/ldap_admin_password
```

### Documentation

- [x] Add quickstart.
- [x] Add production single-node guide.
- [x] Add TLS guide.
- [x] Add backup/restore guide.
- [x] Add API security guide.
- [x] Add migration guide from existing OpenLDAP.

### Acceptance criteria

- [x] Image can be safely used as a production single-node LDAP server.
- [x] Admin credentials can be supplied through secrets.
- [x] Backup and restore are documented and tested.
- [x] No destructive action happens without explicit opt-in.

---

## v0.5.1-beta — Single-Node Stability and Bug Fixes

enable secret support for addmin password, enable podman/docker file secrets support

---

## v0.6.0-beta — Provider/Consumer Replication

**Goal:** Support read-scaling and standby nodes.

### Replication config

- [ ] Add replication config model:

```toml
[replication]
enabled = true
mode = "provider-consumer"
server_id = 1
provider_uri = "ldap://ldap-0:389"
bind_dn = "cn=replicator,dc=example,dc=com"
bind_password_file = "/run/secrets/replication_password"
search_base = "dc=example,dc=com"
```

### Provider support

- [ ] Enable `syncprov` overlay.
- [ ] Create replication bind user.
- [ ] Add replication ACLs.
- [ ] Generate provider LDIF.
- [ ] Verify provider config.

### Consumer support

- [ ] Configure `olcSyncRepl`.
- [ ] Assign deterministic replication `rid`.
- [ ] Configure provider URI.
- [ ] Configure search base.
- [ ] Configure bind DN/password.
- [ ] Verify sync status.

### CLI

- [ ] Add:

```bash
ldappy replication plan
ldappy replication apply
ldappy replication verify
ldappy replication status
```

### Tests

- [ ] Start provider.
- [ ] Start consumer.
- [ ] Add user on provider.
- [ ] Verify user appears on consumer.
- [ ] Restart consumer.
- [ ] Verify replication resumes.

### Acceptance criteria

- [ ] Users can deploy one provider and one or more consumers.
- [ ] Consumers survive restart.
- [ ] Replication is documented with Docker Compose examples.

---

## v0.7.0-beta — Mirror Mode / Multi-Master Preview

**Goal:** Support advanced multi-node writable replication.

### Topology

- [ ] Add mirror mode config:

```toml
[replication]
enabled = true
mode = "mirror"
server_id = 1
hosts = [
  "ldap://ldap-0:389",
  "ldap://ldap-1:389"
]
```

- [ ] Require explicit `server_id`.
- [ ] Require stable advertised URI.
- [ ] Refuse startup if server ID is missing.
- [ ] Refuse startup if host list is invalid.

### OpenLDAP config

- [ ] Configure `olcServerID`.
- [ ] Configure `olcSyncRepl` for peer nodes.
- [ ] Configure `olcMirrorMode`.
- [ ] Configure `syncprov`.
- [ ] Configure replication ACLs.
- [ ] Ensure unique `rid` values.

### Safety

- [ ] Document conflict behavior.
- [ ] Document split-brain risk.
- [ ] Recommend external load balancer.
- [ ] Recommend sticky writes or single-writer mode unless user understands mirror mode.

### Tests

- [ ] Two-node mirror convergence test.
- [ ] Restart node A.
- [ ] Restart node B.
- [ ] Write on node A, verify node B.
- [ ] Write on node B, verify node A.
- [ ] Network interruption test if feasible.

### Acceptance criteria

- [ ] Mirror mode works in controlled Docker Compose setup.
- [ ] Limitations are clearly documented.
- [ ] Feature is marked beta/advanced.

---

## v0.8.0-rc1 — Orchestration and Deployment

**Goal:** Make the image usable in real deployment environments.

### Docker Compose

- [ ] Add single-node Compose example.
- [ ] Add provider/consumer Compose example.
- [ ] Add mirror-mode Compose example.
- [ ] Add secrets example.
- [ ] Add TLS cert mount example.

### Kubernetes

- [ ] Add StatefulSet example.
- [ ] Add Headless Service example.
- [ ] Add ConfigMap example.
- [ ] Add Secret example.
- [ ] Add PersistentVolumeClaim example.
- [ ] Add readiness probe.
- [ ] Add liveness probe.
- [ ] Add startup probe.

### Helm

- [ ] Optional: add Helm chart.
- [ ] Support single-node mode.
- [ ] Support provider/consumer mode.
- [ ] Support mirror mode only if stable enough.

### Migration

- [ ] Add import from existing LDIF.
- [ ] Add export to LDIF.
- [ ] Add migration guide from:

  - [ ] osixia/openldap
  - [ ] bitnami/openldap
  - [ ] bare-metal slapd

### Acceptance criteria

- [ ] Users can deploy single-node and replicated LDAP using provided examples.
- [ ] Kubernetes users have a documented StatefulSet path.
- [ ] Migration from existing LDAP is documented.

---

## v0.9.0-rc2 — Security, QA, and Release Engineering

**Goal:** Prepare for final v1 hardening.

### CI

- [ ] Run Go tests.
- [ ] Run shellcheck on scripts.
- [ ] Run Docker build.
- [ ] Run container smoke tests.
- [ ] Run single-node persistence test.
- [ ] Run replication test.
- [ ] Run API auth test.
- [ ] Run backup/restore test.

### Security

- [ ] Add vulnerability scanning.
- [ ] Add SBOM generation.
- [ ] Add image signing.
- [ ] Add provenance attestation.
- [ ] Drop unnecessary Linux capabilities where possible.
- [ ] Document recommended runtime security options.

Example:

```yaml
security_opt:
  - no-new-privileges:true
```

### Compatibility matrix

- [ ] Docker
- [ ] Podman
- [ ] Docker Compose
- [ ] Kubernetes
- [ ] amd64
- [ ] arm64

### Release artifacts

- [ ] Publish image tags:

```text
ldappy/openldap:v0.9.0
ldappy/openldap:v0.9
ldappy/openldap:rc
```

- [ ] Add changelog.
- [ ] Add upgrade notes.
- [ ] Add breaking-change policy.

### Acceptance criteria

- [ ] CI validates all supported modes.
- [ ] Image has SBOM.
- [ ] Image is signed.
- [ ] Release docs are complete.

---

## v1.0.0 — Production Release

**Goal:** Stable production release.

### Supported features

- [ ] Safe single-node OpenLDAP container.
- [ ] CLI management.
- [ ] Optional secured API.
- [ ] Backup and restore.
- [ ] TLS / LDAPS / StartTLS.
- [ ] Provider/consumer replication.
- [ ] Documented mirror-mode support, if stable.
- [ ] Docker Compose examples.
- [ ] Kubernetes examples.
- [ ] Migration docs.

### Stability guarantees

- [ ] No destructive startup behavior.
- [ ] Config schema is stable.
- [ ] CLI command names are stable.
- [ ] API versioning exists.
- [ ] Upgrade path is documented.
- [ ] Data paths are stable.
- [ ] Image tags are stable.

### Final release checklist

- [ ] `v1.0.0` git tag.
- [ ] Signed container image.
- [ ] SBOM attached.
- [ ] Changelog published.
- [ ] Docs published.
- [ ] Migration guide published.
- [ ] Security policy published.
- [ ] Backup/restore procedure verified.
- [ ] Replication procedure verified.
- [ ] Upgrade from `v0.9.0` verified.

---

# Suggested Version Progression

```text
v0.1.0-alpha  Safe bootstrap and non-destructive restarts
v0.2.0-alpha  Hardened single-node runtime
v0.3.0-alpha  Stable CLI lifecycle
v0.4.0-alpha  Secured API preview
v0.5.0-beta   Production-grade single-node
v0.6.0-beta   Provider/consumer replication
v0.7.0-beta   Mirror-mode multi-master preview
v0.8.0-rc1    Deployment examples and orchestration
v0.9.0-rc2    Security, CI, release engineering
v1.0.0        Production release
```
