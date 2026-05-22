# Production Single-Node Guide

Use persistent volumes for LDAP data, slapd config, ldappy config, and TLS material. Do not rely on container-local storage for `/var/lib/ldap` or `/etc/ldap/slapd.d`.

Use file-based secrets for credentials:

```bash
LDAP_ADMIN_PASSWORD_FILE=/run/secrets/ldap_admin_password
LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token
```

The API binds to `127.0.0.1` by default and only starts when `LDAPPY_API_ENABLED=true`.

Normal restarts preserve LDAP data and config. Use `LDAPPY_FORCE_INIT=true` only for intentional destructive rebuilds.
