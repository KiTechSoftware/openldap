# Replication

Provider/consumer replication is represented in config and exposed through:

```bash
ldappy replication plan
ldappy replication verify
ldappy replication status
ldappy replication apply --dry-run
```

`apply` currently validates and refuses mutation until the replication LDIF backend is implemented.

Example config:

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

Mirror mode is advanced and not part of the v1 GA guarantee unless promoted after provider/consumer testing.
