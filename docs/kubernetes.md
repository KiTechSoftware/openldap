# Kubernetes Guide

Run ldappy as a StatefulSet with persistent volumes for:

```text
/var/lib/ldap
/etc/ldap/slapd.d
/etc/ldappy
/etc/ssl/ldap
```

Use Kubernetes Secrets mounted as files for LDAP admin password and API token. Configure readiness with a base DSE LDAP search and liveness with process or TCP checks.
