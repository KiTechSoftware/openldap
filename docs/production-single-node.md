# Production Single-Node Guide

Use persistent volumes for LDAP data, slapd config, ldappy config, and TLS material. Do not rely on container-local storage for `/var/lib/ldap` or `/etc/ldap/slapd.d`.

Use file-based secrets for credentials:

```bash
LDAP_ADMIN_PASSWORD_FILE=/run/secrets/ldap_admin_password
LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token
```

Use `examples/config/production-single-node.toml` as the starting config for production-like single-node deployments. It keeps the admin password and API token in files, uses the v1 config schema, and configures strong password hashing:

```toml
[ldap]
admin_password_file = "/run/secrets/ldap_admin_password"
password_hash = "{CRYPT}"
allow_ssha_fallback = false
```

The API binds to `127.0.0.1` by default and only starts when `LDAPPY_API_ENABLED=true`.

Normal restarts preserve LDAP data and config. Use `LDAPPY_FORCE_INIT=true` only for intentional destructive rebuilds.

## Custom Schema And Bootstrap LDIF

v0.5 supports once-only bootstrap inputs:

```bash
LDAPPY_SCHEMA_DIR=/etc/ldappy/schema.d
LDAPPY_BOOTSTRAP_LDIF_DIR=/etc/ldappy/bootstrap.ldif.d
LDAPPY_BOOTSTRAP_MARKER_DIR=/etc/ldappy/bootstrap.d
```

Place OpenLDAP schema LDIF files in `schema.d` and directory data LDIF files in `bootstrap.ldif.d`. Files are applied in sorted order during initialization. A content-addressed marker is written under `bootstrap.d`, so normal restarts do not reapply the same file.

Run validation before starting a new deployment:

```bash
ldappy config validate --config /etc/ldappy/config.toml
```
