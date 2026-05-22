# Backup And Restore

Create backups with:

```bash
ldappy backup data
ldappy backup config
ldappy backup full
```

Restore is destructive and requires explicit confirmation:

```bash
ldappy restore --file /var/backups/ldappy/ldap-data-backup-YYYYMMDD-HHMMSS.ldif --yes
```

Always verify the target backup before restoring and keep a copy outside the container volume.
