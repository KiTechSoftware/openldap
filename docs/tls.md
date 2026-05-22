# TLS Guide

ldappy supports generated or mounted TLS files under:

```text
/etc/ssl/ldap
```

The default generated files are:

```text
/etc/ssl/ldap/server.crt
/etc/ssl/ldap/server.key
```

Verify LDAPS with:

```bash
ldappy verify tls
```
