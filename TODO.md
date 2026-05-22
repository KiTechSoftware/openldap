# ldappy Release Plan

## v0.1.0-alpha — Safe Single-Node Bootstrap

**Goal:** Make the container safe to run without destroying LDAP state.

### Container lifecycle

* [ ] Replace unconditional `ldappy init --force` with marker-based initialization.
* [ ] Add `LDAPPY_FORCE_INIT=true` for explicit destructive reinitialization.
* [ ] Add first-run detection using a marker file, for example:

```text
/var/lib/ldap/.ldappy-initialized
```

* [ ] Ensure restarts never overwrite existing `/var/lib/ldap`.
* [ ] Ensure restarts never overwrite existing `/etc/ldap/slapd.d`.
* [ ] Add startup mode logging:

  * [ ] first boot
  * [ ] normal restart
  * [ ] forced reinit
  * [ ] config-only repair

### Dockerfile

* [ ] Pin builder image instead of `golang:latest`.
* [ ] Install OS dependencies before running `ldappy install`.
* [ ] Add `apt-get update`.
* [ ] Remove apt cache after install.
* [ ] Ensure `ldap-utils`, `openssl`, `tini`, `supervisor`, and `gosu` are installed.
* [ ] Add OCI labels:

  * [ ] source repo
  * [ ] version
  * [ ] license
  * [ ] description

### Persistence

* [ ] Document required persistent paths:

```text
/var/lib/ldap
/etc/ldap/slapd.d
/etc/ldappy
/etc/ssl/ldap
```

* [ ] Add `VOLUME` declarations if desired.
* [ ] Add restart persistence test:

  * [ ] start container
  * [ ] add LDAP entry
  * [ ] restart container
  * [ ] verify entry still exists

### Acceptance criteria

* [ ] Container can start cleanly.
* [ ] Container can restart without data loss.
* [ ] Forced init requires explicit opt-in.
* [ ] Basic LDAP bind/search works after restart.

---

## v0.2.0-alpha — Production-Safe Single Node

**Goal:** Harden the single-node image enough for serious testing.

### Runtime security

* [ ] Ensure `slapd` runs as `openldap`, not root.
* [ ] Ensure API process runs as non-root.
* [ ] Remove broad `pkill slapd`; track PID explicitly during temporary startup.
* [ ] Ensure file permissions are correct:

  * [ ] private keys `0600`
  * [ ] LDAP config owned by `openldap`
  * [ ] data directory owned by `openldap`
* [ ] Avoid recursive `chown -R` on every startup unless explicitly requested.

### TLS

* [ ] Configure generated certs into `cn=config`.
* [ ] Support user-provided certs.
* [ ] Support CA certificate.
* [ ] Support StartTLS.
* [ ] Support LDAPS.
* [ ] Add TLS verification command:

```bash
ldappy verify tls
```

### Healthchecks

* [ ] Replace anonymous `ldapwhoami` healthcheck.
* [ ] Add base DSE healthcheck.
* [ ] Add optional authenticated healthcheck.
* [ ] Ensure healthcheck does not require exposing admin password in Dockerfile.

### Logging

* [ ] Unify log paths between entrypoint and supervisor.
* [ ] Send service logs to stdout/stderr where possible.
* [ ] Keep file logs optional.
* [ ] Add JSON logs option for API and CLI.

### Acceptance criteria

* [ ] Single-node container runs safely as non-root services.
* [ ] TLS works with generated and mounted certificates.
* [ ] Healthcheck reflects actual LDAP readiness.
* [ ] Logs are visible with `docker logs`.

---

## v0.3.0-alpha — CLI Stabilization

**Goal:** Make the CLI reliable, predictable, and automation-friendly.

### CLI command model

* [ ] Define stable command groups:

```text
ldappy install
ldappy init
ldappy configure
ldappy verify
ldappy status
ldappy backup
ldappy restore
ldappy replication
ldappy doctor
```

* [ ] Add `--dry-run` support where applicable.
* [ ] Add `--json` output for automation.
* [ ] Add `--config` support consistently across all commands.
* [ ] Add `--yes` / `--no-interactive` for CI usage.

### State management

* [ ] Separate desired config from observed state.
* [ ] Add state inspection command:

```bash
ldappy status --json
```

* [ ] Add diff command:

```bash
ldappy configure plan
```

* [ ] Make config apply idempotent.

### Backup and restore

* [ ] Add config backup:

```bash
ldappy backup config
```

* [ ] Add data backup:

```bash
ldappy backup data
```

* [ ] Add full backup:

```bash
ldappy backup full
```

* [ ] Add restore command.
* [ ] Add restore safety checks.

### Acceptance criteria

* [ ] CLI can initialize, verify, backup, and restore a single-node instance.
* [ ] CLI commands are idempotent.
* [ ] CLI supports machine-readable output.
* [ ] CLI can be used in CI scripts.

---

## v0.4.0-alpha — API Hardening Preview

**Goal:** Make the API safe enough to expose in controlled environments.

### API defaults

* [ ] API disabled by default.
* [ ] API binds to `127.0.0.1` by default.
* [ ] API requires explicit enablement:

```env
LDAPPY_API_ENABLED=true
```

* [ ] API refuses to start without auth when enabled.

### Authentication

* [ ] Add bearer token auth.
* [ ] Add constant-time token comparison.
* [ ] Add optional mTLS support.
* [ ] Add API token loading from file:

```env
LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token
```

### Authorization

* [ ] Split read-only and admin routes.
* [ ] Add role model:

  * [ ] read
  * [ ] write
  * [ ] admin
* [ ] Protect password reset route.
* [ ] Protect delete route.

### Request safety

* [ ] Enforce HTTP methods.
* [ ] Add request body size limits.
* [ ] Validate JSON content type.
* [ ] Validate DNs with LDAP DN parser.
* [ ] Validate search base is within allowed suffix.
* [ ] Limit search scope.
* [ ] Limit search result count.
* [ ] Limit LDAP filter length.
* [ ] Add request timeout.

### Audit logging

* [ ] Audit every mutation:

  * [ ] add
  * [ ] modify
  * [ ] delete
  * [ ] password reset
* [ ] Include:

  * [ ] timestamp
  * [ ] request ID
  * [ ] actor
  * [ ] operation
  * [ ] target DN
  * [ ] result

### Acceptance criteria

* [ ] API cannot start insecurely by accident.
* [ ] Mutating routes require authentication.
* [ ] DNs and filters are validated.
* [ ] Mutations are auditable.

---

## v0.5.0-beta — Single-Node Production Candidate

**Goal:** Reach production-safe single-node LDAP operation.

### Configuration

* [ ] Finalize config schema.
* [ ] Support env vars.
* [ ] Support TOML config.
* [ ] Support Docker secrets.
* [ ] Avoid plaintext defaults for production passwords.
* [ ] Add config validation:

```bash
ldappy config validate
```

### LDAP schema management

* [ ] Support loading custom schema files.
* [ ] Support loading bootstrap LDIF files.
* [ ] Ensure bootstrap LDIF is applied once.
* [ ] Add schema verification command.

### Password handling

* [ ] Prefer strong OpenLDAP-supported hashes.
* [ ] Avoid SHA1-based SSHA unless compatibility fallback is explicitly selected.
* [ ] Do not log passwords.
* [ ] Support password files:

```env
LDAP_ADMIN_PASSWORD_FILE=/run/secrets/ldap_admin_password
```

### Documentation

* [ ] Add quickstart.
* [ ] Add production single-node guide.
* [ ] Add TLS guide.
* [ ] Add backup/restore guide.
* [ ] Add API security guide.
* [ ] Add migration guide from existing OpenLDAP.

### Acceptance criteria

* [ ] Image can be safely used as a production single-node LDAP server.
* [ ] Admin credentials can be supplied through secrets.
* [ ] Backup and restore are documented and tested.
* [ ] No destructive action happens without explicit opt-in.

---

## v0.6.0-beta — Provider/Consumer Replication

**Goal:** Support read-scaling and standby nodes.

### Replication config

* [ ] Add replication config model:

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

* [ ] Enable `syncprov` overlay.
* [ ] Create replication bind user.
* [ ] Add replication ACLs.
* [ ] Generate provider LDIF.
* [ ] Verify provider config.

### Consumer support

* [ ] Configure `olcSyncRepl`.
* [ ] Assign deterministic replication `rid`.
* [ ] Configure provider URI.
* [ ] Configure search base.
* [ ] Configure bind DN/password.
* [ ] Verify sync status.

### CLI

* [ ] Add:

```bash
ldappy replication plan
ldappy replication apply
ldappy replication verify
ldappy replication status
```

### Tests

* [ ] Start provider.
* [ ] Start consumer.
* [ ] Add user on provider.
* [ ] Verify user appears on consumer.
* [ ] Restart consumer.
* [ ] Verify replication resumes.

### Acceptance criteria

* [ ] Users can deploy one provider and one or more consumers.
* [ ] Consumers survive restart.
* [ ] Replication is documented with Docker Compose examples.

---

## v0.7.0-beta — Mirror Mode / Multi-Master Preview

**Goal:** Support advanced multi-node writable replication.

### Topology

* [ ] Add mirror mode config:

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

* [ ] Require explicit `server_id`.
* [ ] Require stable advertised URI.
* [ ] Refuse startup if server ID is missing.
* [ ] Refuse startup if host list is invalid.

### OpenLDAP config

* [ ] Configure `olcServerID`.
* [ ] Configure `olcSyncRepl` for peer nodes.
* [ ] Configure `olcMirrorMode`.
* [ ] Configure `syncprov`.
* [ ] Configure replication ACLs.
* [ ] Ensure unique `rid` values.

### Safety

* [ ] Document conflict behavior.
* [ ] Document split-brain risk.
* [ ] Recommend external load balancer.
* [ ] Recommend sticky writes or single-writer mode unless user understands mirror mode.

### Tests

* [ ] Two-node mirror convergence test.
* [ ] Restart node A.
* [ ] Restart node B.
* [ ] Write on node A, verify node B.
* [ ] Write on node B, verify node A.
* [ ] Network interruption test if feasible.

### Acceptance criteria

* [ ] Mirror mode works in controlled Docker Compose setup.
* [ ] Limitations are clearly documented.
* [ ] Feature is marked beta/advanced.

---

## v0.8.0-rc1 — Orchestration and Deployment

**Goal:** Make the image usable in real deployment environments.

### Docker Compose

* [ ] Add single-node Compose example.
* [ ] Add provider/consumer Compose example.
* [ ] Add mirror-mode Compose example.
* [ ] Add secrets example.
* [ ] Add TLS cert mount example.

### Kubernetes

* [ ] Add StatefulSet example.
* [ ] Add Headless Service example.
* [ ] Add ConfigMap example.
* [ ] Add Secret example.
* [ ] Add PersistentVolumeClaim example.
* [ ] Add readiness probe.
* [ ] Add liveness probe.
* [ ] Add startup probe.

### Helm

* [ ] Optional: add Helm chart.
* [ ] Support single-node mode.
* [ ] Support provider/consumer mode.
* [ ] Support mirror mode only if stable enough.

### Migration

* [ ] Add import from existing LDIF.
* [ ] Add export to LDIF.
* [ ] Add migration guide from:

  * [ ] osixia/openldap
  * [ ] bitnami/openldap
  * [ ] bare-metal slapd

### Acceptance criteria

* [ ] Users can deploy single-node and replicated LDAP using provided examples.
* [ ] Kubernetes users have a documented StatefulSet path.
* [ ] Migration from existing LDAP is documented.

---

## v0.9.0-rc2 — Security, QA, and Release Engineering

**Goal:** Prepare for final v1 hardening.

### CI

* [ ] Run Go tests.
* [ ] Run shellcheck on scripts.
* [ ] Run Docker build.
* [ ] Run container smoke tests.
* [ ] Run single-node persistence test.
* [ ] Run replication test.
* [ ] Run API auth test.
* [ ] Run backup/restore test.

### Security

* [ ] Add vulnerability scanning.
* [ ] Add SBOM generation.
* [ ] Add image signing.
* [ ] Add provenance attestation.
* [ ] Drop unnecessary Linux capabilities where possible.
* [ ] Document recommended runtime security options.

Example:

```yaml
security_opt:
  - no-new-privileges:true
```

### Compatibility matrix

* [ ] Docker
* [ ] Podman
* [ ] Docker Compose
* [ ] Kubernetes
* [ ] amd64
* [ ] arm64

### Release artifacts

* [ ] Publish image tags:

```text
ldappy/openldap:v0.9.0
ldappy/openldap:v0.9
ldappy/openldap:rc
```

* [ ] Add changelog.
* [ ] Add upgrade notes.
* [ ] Add breaking-change policy.

### Acceptance criteria

* [ ] CI validates all supported modes.
* [ ] Image has SBOM.
* [ ] Image is signed.
* [ ] Release docs are complete.

---

## v1.0.0 — Production Release

**Goal:** Stable production release.

### Supported features

* [ ] Safe single-node OpenLDAP container.
* [ ] CLI management.
* [ ] Optional secured API.
* [ ] Backup and restore.
* [ ] TLS / LDAPS / StartTLS.
* [ ] Provider/consumer replication.
* [ ] Documented mirror-mode support, if stable.
* [ ] Docker Compose examples.
* [ ] Kubernetes examples.
* [ ] Migration docs.

### Stability guarantees

* [ ] No destructive startup behavior.
* [ ] Config schema is stable.
* [ ] CLI command names are stable.
* [ ] API versioning exists.
* [ ] Upgrade path is documented.
* [ ] Data paths are stable.
* [ ] Image tags are stable.

### Final release checklist

* [ ] `v1.0.0` git tag.
* [ ] Signed container image.
* [ ] SBOM attached.
* [ ] Changelog published.
* [ ] Docs published.
* [ ] Migration guide published.
* [ ] Security policy published.
* [ ] Backup/restore procedure verified.
* [ ] Replication procedure verified.
* [ ] Upgrade from `v0.9.0` verified.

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
