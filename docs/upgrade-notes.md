# Upgrade Notes

v1 freezes CLI command names, API `/v1` routes, config schema version `v1`, and persistent data paths.

Before upgrading:

1. Run `ldappy backup full`.
2. Save a copy of `/etc/ldappy/config.toml`.
3. Review release notes for schema or image changes.
4. Restart with existing volumes and confirm `ldappy status`.
