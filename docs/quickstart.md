# ldappy Quickstart

ldappy is a container-focused OpenLDAP stack with a Go CLI and an optional secured API.

## Persistent Paths

Mount these paths for production or any restart-sensitive test:

```text
/var/lib/ldap
/etc/ldap/slapd.d
/etc/ldappy
/etc/ssl/ldap
```

Startup is marker-based. The container writes `/var/lib/ldap/.ldappy-initialized` after first initialization and will not reinitialize LDAP data on normal restart. Destructive reinitialization requires `LDAPPY_FORCE_INIT=true`.

## API

The API is disabled by default. To enable it:

```bash
LDAPPY_API_ENABLED=true
LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token
```

Routes are versioned under `/v1` and require `Authorization: Bearer <token>`.

## CLI

Core commands:

```bash
ldappy config validate
ldappy init
ldappy verify
ldappy verify tls
ldappy status --json
ldappy backup full
ldappy restore --file /var/backups/ldappy/ldap-data-backup.ldif --yes
ldappy replication plan
ldappy doctor
```
