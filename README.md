# LDAPPY OpenLDAP Stack

A self-contained **OpenLDAP management stack** that combines:

* A Go-based REST API for programmatic access
* A CLI tool (`ldappy`) for local and remote configuration
* An embedded OpenLDAP server (`slapd`)
* Optional LDAP port exposure or secured API access

This design lets you run a single image that can act as:

* a **local LDAP directory backend** managed via REST,
* or a **fully exposed LDAP service** with CLI and API interfaces.

---

## 📦 **Features**

* Fully containerized OpenLDAP + API + CLI stack
* Marker-based first boot so restarts do not overwrite LDAP data
* CLI management through `ldappy`
* Optional `/v1` API protected by bearer token auth
* Backup and restore commands with explicit destructive confirmation
* File-based secrets, production config validation, and once-only bootstrap LDIF/schema loading
* Systemd-free `slapd` runtime for containers
* LDAP healthcheck using base DSE search
* Minimal `debian:trixie-slim` runtime image

---

## 🏗️ **Architecture Overview**

```sh
+----------------------------------------+
|             ldappy stack               |
|----------------------------------------|
|  CLI (ldappy)      API Server          |
|    │                    │              |
|    │ via shell cmds     │ via REST     |
|    └──────────┬─────────┘              |
|               │                        |
|           slapd (OpenLDAP)             |
|----------------------------------------|
|   Debian (Trixie) Runtime Base         |
+----------------------------------------+
```

### Components

| Component                | Description                                            |
| ------------------------ | ------------------------------------------------------ |
| **src/cmd/api/**         | Go HTTP service exposing REST endpoints to manage LDAP |
| **src/cmd/cli/**         | Go-based command-line utility (`ldappy`)               |
| **slapd**                | Embedded OpenLDAP server                               |
| **entrypoint.sh**        | Starts slapd + API, or executes CLI commands           |
| **Dockerfile**           | Multi-stage build for API + CLI + LDAP runtime         |
| **supervisord.template** | Configuration for multi-process container startup      |

## Production Basics

Persist these paths:

```text
/var/lib/ldap
/etc/ldap/slapd.d
/etc/ldappy
/etc/ssl/ldap
```

The API is disabled unless `LDAPPY_API_ENABLED=true` and requires `LDAPPY_API_TOKEN` or a token file such as `LDAPPY_API_ADMIN_TOKEN_FILE`.

Use `LDAP_ADMIN_PASSWORD_FILE` for admin credentials and `ldappy config validate` before production-like starts.

See `docs/quickstart.md` and `docs/production-single-node.md` for the v1 operational path.
