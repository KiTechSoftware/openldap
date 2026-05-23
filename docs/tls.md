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

To use a custom issuing CA, mount the CA certificate under `/etc/ssl/ldap` and set one of:

```bash
LDAP_CA_FILE=/etc/ssl/ldap/ca.crt
LDAP_TLS_CA_FILE=/etc/ssl/ldap/ca.crt
```

For direct configuration, pass the CA certificate as the third argument:

```bash
configure-tls.sh /etc/ssl/ldap/server.crt /etc/ssl/ldap/server.key /etc/ssl/ldap/ca.crt
```

When using `up.sh`, place the CA certificate at `ldappy/certs/ca.crt`, or set `LDAP_CA_FILE_HOST` to another host path inside the mounted certs directory.

Verify LDAPS with:

```bash
ldappy verify tls
```
